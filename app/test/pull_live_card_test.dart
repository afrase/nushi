import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_items.dart';
import 'package:nushi/github/pulls/github_pull.dart';
import 'package:nushi/github/pulls/pull_live_card.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const _repo = 'lumen-dev/lumen';

GitHubLink _link(int n) => GitHubLink(
  host: 'github.com',
  repo: _repo,
  number: n,
  id: 'PR_$n',
  pull: true,
);

GitHubItem _item(
  int n, {
  String state = 'open',
  (int, int, int) checks = (2, 0, 1),
}) => GitHubItem(
  ref: GitHubRef(host: 'github.com', repo: _repo, number: n),
  id: 'PR_$n',
  pull: true,
  title: 'Break cursor ties by post id, so a page never repeats a post',
  url: 'https://github.com/$_repo/pull/$n',
  state: state,
  author: 'mira-k',
  createdMs: Int64(
    fixtureNow.subtract(const Duration(minutes: 2)).millisecondsSinceEpoch,
  ),
  additions: 48,
  deletions: 12,
  changedFiles: 3,
  base: 'main',
  head: 'cursor-ties',
  checkCounts: GitHubCheckCounts(
    passed: checks.$1,
    failed: checks.$2,
    running: checks.$3,
  ),
);

Item _call(
  String id,
  String command,
  String output, {
  int creates = 0,
  String? merge,
}) => Item(
  pullActions: PullCallActions(
    creates: creates,
    merge: merge != null,
    mergeNumber: merge,
  ),
  id: id,
  kind: ItemKind.ITEM_KIND_TOOL_CALL,
  title: command,
  input: jsonEncode({'command': command}),
  status: 'completed',
  text: output,
);

/// The app on chat c (and another, d); GetGitHubItems answers what
/// [item] gives.
Future<(Daemon, FakeDaemon)> _app(
  WidgetTester tester, {
  required GitHubItem Function() item,
  Size size = const Size(1700, 900),
  Brightness brightness = Brightness.dark,
  List<GitHubLink> pulls = const [],
}) async {
  showDetails.value = false;
  final c = chat('c', 'claude', 'Paginate the feed')
    ..pulls.addAll(pulls)
    ..pull = pulls.isEmpty ? GitHubLink() : pulls.first;
  if (pulls.isEmpty) c.clearPull();
  final fake = FakeDaemon([c, chat('d', 'claude', 'Another chat')])
    ..answer = (input) => switch (input) {
      FindChatPullRequest() => FindChatPullResponse(
        host: 'github.com',
        repo: _repo,
        branch: 'cursor-ties',
        pull: pulls.isEmpty ? null : pulls.first,
        pulls: pulls,
      ),
      GetGitHubItemsRequest() => GetGitHubItemsResponse(items: [item()]),
      // Whole, as the chat's linked one is read: its row's.
      GetGitHubPullRequest() => GetGitHubPullResponse(
        pull: GitHubPull(
          item: item(),
          base: 'main',
          head: 'cursor-ties',
          headOid: 'c' * 40,
          commits: 1,
        ),
      ),
      GetGitHubCommitsRequest() => GetGitHubCommitsResponse(
        total: 1,
        commits: [
          GitHubCommit(
            oid: 'c' * 40,
            headline: 'Break cursor ties by post id',
            author: 'mira-k',
            committedMs: item().createdMs,
          ),
        ],
      ),
      _ => null,
    };
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  return (d, fake);
}

/// The tool call [it] completes in chat c; the chat then links what it
/// opened, as the daemon does.
Future<void> _completes(
  WidgetTester tester,
  FakeDaemon fake,
  Item it, {
  List<GitHubLink>? pulls,
}) async {
  fake.emit(
    EventsResponse(
      chatId: 'c',
      seq: Int64(10),
      item: ItemEvent(item: it),
    ),
  );
  if (pulls != null) {
    fake.emit(
      EventsResponse(
        chatId: 'c',
        chat: chat('c', 'claude', 'Paginate the feed')
          ..pull = pulls.first
          ..pulls.addAll(pulls),
      ),
    );
  }
  await tester.pumpAndSettle();
  // The card's ask, gathered.
  await tester.pump(GitHubItems.gather);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  LivePull? livePullOf(Item it, ChatState chat, bool Function(String) knows) =>
      livePullsOf(it, chat, knows).singleOrNull;

  testWidgets('two chained creates show two distinct cards', (tester) async {
    final (d, fake) = await _app(tester, item: () => _item(221));
    final call =
        _call(
            't1',
            "gh pr create --fill && gh pr create --title 'x; gh pr create'",
            'https://github.com/$_repo/pull/221',
            creates: 2,
          )
          ..rawOutput =
              'https://github.com/$_repo/pull/221\n'
              'https://other.example/a/b/pull/3\n'
              'https://github.com/$_repo/pull/222\n'
              'https://github.com/$_repo/pull/223';
    await _completes(tester, fake, call, pulls: [_link(221), _link(222)]);
    final cards = tester.widgetList<LivePullCard>(find.byType(LivePullCard));
    expect(cards.map((card) => card.pull.address.number), [221, 222]);
    await closeView(tester, d);
  }, variant: onMac);

  test('a command title alone cannot create a card', () {
    final it = _call('t', 'gh pr create', 'https://github.com/$_repo/pull/221');
    expect(livePullOf(it, ChatState('c', '/f'), (_) => true), isNull);
  });

  test('what a tool call did to a pull request', () {
    final c = ChatState('c', '/f')
      ..linkPull(_link(221), all: [_link(215), _link(221)]);
    bool known(String h) => h == 'github.com';
    final opened = livePullOf(
      _call(
        't',
        'gh pr create --fill',
        'https://evil.example/a/b/pull/1\nhttps://github.com/$_repo/pull/221',
        creates: 1,
      ),
      c,
      known,
    );
    expect(opened?.address.number, 221);
    expect(opened?.merged, isFalse);
    expect(
      livePullOf(
        _call('t', 'gh pr merge 215 --squash', 'Merged', merge: '215'),
        c,
        known,
      )?.address.number,
      215,
    );
    expect(
      livePullOf(
        _call('t', 'gh pr merge --squash', '', merge: ''),
        c,
        known,
      )?.address.number,
      221,
    );
    final multiline = _call('t', 'set -e …', 'Merged', merge: '215')
      ..input = r'{"command":"set -e\ngh pr merge 215 --squash"}';
    expect(livePullOf(multiline, c, known)?.address.number, 215);
    final search = _call('t', 'rg "gh pr merge|merge_pull_request"', '');
    expect(livePullOf(search, c, known), isNull);
    final mcp = _call('t', 'GitHub', '', merge: '')
      ..mcpTool = 'merge_pull_request';
    expect(livePullOf(mcp, c, known)?.merged, isTrue);
    // Not the chat's: no card.
    expect(
      livePullOf(_call('t', 'gh pr merge 9', '', merge: '9'), c, known),
      isNull,
    );
    expect(
      livePullOf(
        _call('t', 'gh pr view 221', 'https://github.com/$_repo/pull/221'),
        c,
        known,
      ),
      isNull,
    );
    expect(
      livePullOf(
        _call(
          't',
          'gh pr create',
          'https://evil.example/a/b/pull/1',
          creates: 1,
        ),
        c,
        known,
      ),
      isNull,
    );
  });

  for (final (name, brightness) in [
    ('dark', Brightness.dark),
    if (rendering) ('light', Brightness.light),
  ]) {
    for (final width in [1700.0, 720.0]) {
      testWidgets('opened: a card after the call, until the chat is left '
          '(${width.round()}, $name)', (tester) async {
        final (d, fake) = await _app(
          tester,
          item: () => _item(221),
          size: Size(width, 700),
          brightness: brightness,
        );
        await _completes(
          tester,
          fake,
          _call(
            't1',
            'gh pr create --base main --fill',
            'https://github.com/$_repo/pull/221',
            creates: 1,
          ),
          pulls: [_link(221)],
        );
        expect(find.byType(LivePullCard), findsOneWidget);
        // Under the call that opened it.
        expect(
          tester.getTopLeft(find.byType(LivePullCard)).dy,
          greaterThan(
            tester
                .getBottomLeft(
                  find.textContaining('gh pr create', findRichText: true).first,
                )
                .dy,
          ),
        );
        expect(find.text('Open'), findsOneWidget);
        expect(find.text('1 check running'), findsNothing);
        expect(find.text('Checks running'), findsOneWidget);
        expectTextInside(tester, width);
        await render(
          tester,
          find.byType(NushiApp),
          'pull_live_opened_${width.round()}_$name',
        );
        // A click opens the Pull request tab on it.
        await tester.tap(find.byType(LivePullCard));
        await tester.pumpAndSettle();
        expect(find.byType(GitHubPullPane), findsOneWidget);
        // Back on the chat it stays; another chat, and back: gone.
        d.chats['c']!.tab.value = ChatTab.chat;
        await tester.pumpAndSettle();
        expect(find.byType(LivePullCard), findsOneWidget);
        d.select('d');
        await tester.pumpAndSettle();
        d.select('c');
        await tester.pumpAndSettle();
        expect(find.byType(LivePullCard), findsNothing);
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('merged, and before GitHub answers ($name)', (tester) async {
      var answered = false;
      final (d, fake) = await _app(
        tester,
        item: () => answered ? _item(221, state: 'merged') : GitHubItem(),
        brightness: brightness,
        pulls: [_link(221)],
      );
      await _completes(
        tester,
        fake,
        _call(
          't2',
          'gh pr merge 221 --squash',
          '✓ Squashed and merged pull request #221',
          merge: '221',
        ),
      );
      expect(find.byType(LivePullCard), findsOneWidget);
      expect(find.textContaining('lumen-dev/lumen #221'), findsOneWidget);
      await render(tester, find.byType(NushiApp), 'pull_live_asking_$name');
      answered = true;
      await _completes(
        tester,
        fake,
        _call('t3', 'gh pr merge 221 --squash', 'Merged', merge: '221'),
      );
      expect(find.text('Merged'), findsWidgets);
      // The row's cue, alone at the card's foot, takes a capital.
      expect(
        find.descendant(
          of: find.byType(LivePullCard),
          matching: find.text('Merged into main'),
        ),
        findsOneWidget,
      );
      await render(tester, find.byType(NushiApp), 'pull_live_merged_$name');
      // Another chat, and back: gone.
      d.select('d');
      await tester.pumpAndSettle();
      d.select('c');
      await tester.pumpAndSettle();
      expect(find.byType(LivePullCard), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('failing checks say so on the card', (tester) async {
    final (d, fake) = await _app(
      tester,
      item: () => _item(221, checks: (1, 2, 0)),
    );
    await _completes(
      tester,
      fake,
      _call(
        't1',
        'gh pr create',
        'https://github.com/$_repo/pull/221',
        creates: 1,
      ),
      pulls: [_link(221)],
    );
    expect(find.text('2 checks failing'), findsOneWidget);
    await render(tester, find.byType(NushiApp), 'pull_live_failing');
    await closeView(tester, d);
  }, variant: onMac);
}
