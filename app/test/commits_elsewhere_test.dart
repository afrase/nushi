import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_bar.dart';
import 'package:nushi/changes/commits_elsewhere.dart';
import 'package:nushi/changes/review.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'worktree_follow_fixture.dart';

// Changes says where the chat's commits are when its own agent made them in
// a worktree of its own (ADR 0081's amendment of 2026-12-11).

const _title = "No changes in the chat's folder";

/// The app on the Changes tab, or with [details] the chat and its panel.
Future<(FakeDaemon, Daemon)> _open(
  WidgetTester tester, {
  required List<RelatedWorktree> related,
  bool details = false,
  int chatAhead = 0,
  int chatFiles = 0,
  Size size = const Size(1700, 900),
}) async {
  showDetails.value = details;
  final (fake, d) = await openFollow(
    tester,
    related: related,
    chatAhead: chatAhead,
    chatFiles: chatFiles,
    size: size,
  );
  if (!details) {
    d.chats['c']!.tab.value = ChatTab.changes;
    await tester.pumpAndSettle();
  }
  return (fake, d);
}

void main() {
  setUpAll(loadFonts);

  test('the line names the newest, then how many more', () {
    final feed = followFeed;
    final cache = followWorktree('search-cache');
    final docs = followWorktree('docs-refresh');
    expect(
      commitsElsewhereLine([feed]),
      "This chat's commits are in feed-pagination, another worktree.",
    );
    expect(
      commitsElsewhereLine([feed, cache]),
      "This chat's commits are in feed-pagination and 1 other worktree.",
    );
    expect(
      commitsElsewhereLine([feed, cache, docs]),
      "This chat's commits are in feed-pagination and 2 other worktrees.",
    );
  });

  test("only its own agent's present worktrees with commits, unmerged, "
      'but its own folder', () {
    final chat = ChatState('c', followChatFolder);
    chat.related.take([
      followWorktree('by-subagent', call: 'agent1', own: false),
      followWorktree('by-run', own: false, runId: 'wf_1'),
      followWorktree('merged-already', merged: true),
      followWorktree('gone-since', state: 'removed'),
      followWorktree('nothing-yet', head: followBase),
      followWorktree('brisk-otter', branch: 'nushi/paginate-feed'),
      followWorktree('search-cache'),
      followFeed,
    ]);
    expect(
      [for (final w in commitsElsewhere(chat)) w.branch],
      ['feed-pagination', 'search-cache'],
    );
  });

  testWidgets('the view says where they are; Show its changes shows the '
      'newest, read only', (tester) async {
    final (_, d) = await _open(
      tester,
      related: [followWorktree('search-cache'), followFeed],
    );
    expect(find.text(_title), findsOne);
    // Its name doesn't break at a hyphen (U+2011).
    expect(
      find.text(
        "This chat's commits are in feed\u2011pagination and 1 other worktree.",
      ),
      findsOne,
    );
    // The scope tab doesn't change it: its count is against the chat's
    // own base.
    for (final scope in ['Branch', 'Commits', 'Uncommitted']) {
      await tester.tap(
        find.descendant(
          of: find.byType(ChangesBar),
          matching: find.text(scope),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text(_title), findsOne, reason: scope);
    }

    await tester.tap(buttonLabeled('Show its changes'));
    await tester.pumpAndSettle();
    final related = d.chats['c']!.related;
    expect(related.picked?.path, followAgentFolder);
    expect(find.text(_title), findsNothing);
    expect(find.textContaining('page.go'), findsOne);
    expect(
      find.descendant(
        of: find.byType(ChangesBar),
        matching: find.text('feed-pagination'),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a comment on a change since gone stays above it, to read or '
      'take out', (tester) async {
    addTearDown(() => setComments('c', []));
    setComments('c', [
      ReviewComment(
        id: 'r1',
        where: 'uncommitted',
        path: 'web/feed.ts',
        old: false,
        start: 1,
        end: 1,
        quote: 'const pageSize = 20;',
        text: 'Make this a setting?',
      ),
    ]);
    final (_, d) = await _open(tester, related: [followFeed]);
    expect(find.text(_title), findsOne);
    expect(find.text('1 comment not on these files'), findsOne);
    expect(find.text('Make this a setting?'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  final none = <String, List<RelatedWorktree>>{
    'a merged one': [followWorktree('feed-pagination', merged: true)],
    "a subagent's": [
      followWorktree('feed-pagination', own: false, call: 'agent1'),
    ],
    "a run's": [followWorktree('feed-pagination', own: false, runId: 'wf_1')],
    "an older daemon's, which sends no own mark": [
      followWorktree('feed-pagination', own: false),
    ],
    "the chat's own folder": [
      followWorktree('brisk-otter', branch: 'nushi/paginate-feed'),
    ],
    'a removed one': [followWorktree('feed-pagination', state: 'removed')],
    'one with no commits of its own': [
      followWorktree('feed-pagination', head: followBase),
    ],
  };
  for (final MapEntry(key: name, value: related) in none.entries) {
    testWidgets('nothing for $name', (tester) async {
      final (_, d) = await _open(tester, related: related);
      expect(find.text(_title), findsNothing);
      expect(find.text('No changes'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets("nothing while the chat's folder has commits or changes of "
      'its own', (tester) async {
    var (_, d) = await _open(tester, related: [followFeed], chatAhead: 2);
    expect(find.text(_title), findsNothing);
    await closeView(tester, d);
    (_, d) = await _open(tester, related: [followFeed], chatFiles: 1);
    expect(find.text(_title), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the Changes widget says it in a row of its own', (tester) async {
    var (_, d) = await _open(tester, related: [followFeed], details: true);
    expect(find.text('Commits in'), findsOne);
    expect(
      find.ancestor(
        of: find.text('feed-pagination'),
        matching: find.byType(Row),
      ),
      findsWidgets,
    );
    await closeView(tester, d);
    (_, d) = await _open(
      tester,
      related: [followWorktree('feed-pagination', own: false)],
      details: true,
    );
    expect(find.text('Commits in'), findsNothing);
    expect(find.text('Files'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  group('goldens', () {
    for (final b in Brightness.values) {
      for (final width in [640.0, 300.0]) {
        testWidgets('the note, ${width.toInt()} wide, ${b.name}', (
          tester,
        ) async {
          viewport(tester, Size(width, 200), ratio: 2, brightness: b);
          final chat = ChatState('c', followChatFolder)
            ..related.take([followWorktree('search-cache'), followFeed]);
          await tester.pumpWidget(
            themed(
              Center(child: CommitsElsewhereNote(chat, commitsElsewhere(chat))),
              tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
            ),
          );
          await tester.pumpAndSettle();
          expectTextInside(tester, width);
          await expectLater(
            find.byType(Scaffold),
            matchesGoldenFile(
              'goldens/commits_elsewhere_${width.toInt()}_${b.name}.png',
            ),
          );
        });
      }
    }
  });
}
