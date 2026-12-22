import 'package:diff_view/diff_view.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_view.dart';
import 'package:nushi/changes/chat_changes.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/changes/review.dart';
import 'package:nushi/changes/review_cards.dart';
import 'package:nushi/changes/review_elsewhere.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/send_where.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/worktrees/related_worktrees.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Review comments in another of the repository's worktrees, not related to
// the chat (ADR 0081's amendment of 2026-12-22): made, kept and sent as a
// related one's, by the folder and the branch it was on. Invented: a
// bakery's repository, the chat in one worktree, others beside it.

const _repo = '/bakery';
const _own = '/bakery/.worktrees/crust';
const _rye = '/bakery/.worktrees/rye';

final _main = GitWorktree(path: _repo, branch: 'main', main: true);

/// The key of the worktree at [_rye] on [branch].
String _key([String branch = 'rye']) =>
    otherKey(GitWorktree(path: _rye, branch: branch), [_main]);

/// The view of that worktree's uncommitted changes.
String _inRye([String branch = 'rye']) =>
    whereIn('uncommitted', worktree: _key(branch));

ReviewComment _comment(
  String id,
  String where, {
  String quote = 'rye flour',
  String text = 'Rye needs longer.',
  bool sent = false,
}) => ReviewComment(
  id: id,
  where: where,
  path: 'oven.go',
  old: false,
  start: 1,
  end: 1,
  quote: quote,
  text: text,
  sent: sent,
);

String _lead(String rest) =>
    'My review comments on the changes in the worktree $rest, its paths '
    'relative to that folder:';

Finder _inDiff(String text) =>
    find.descendant(of: find.byType(DiffBox), matching: find.text(text));

Finder get _field => find.descendant(
  of: find.byType(ReviewCommentBox),
  matching: find.byType(EditableText),
);

void main() {
  setUpAll(loadFonts);

  late FakeDaemon fake;
  late Daemon daemon;
  late ChatState chatState;

  // The repository's worktrees as git lists them, and each folder's
  // oven.go as it is now.
  late List<GitWorktree> listed;
  late Map<String, String> ovens;

  setUp(() {
    listed = [
      _main,
      GitWorktree(path: _own, branch: 'crust'),
      GitWorktree(path: _rye, branch: 'rye'),
    ];
    ovens = {
      _repo: 'plain flour\n',
      _own: 'wheat flour\n',
      _rye: 'rye flour\n',
    };
  });

  Object? answers(Object input) => switch (input) {
    ListBranchesRequest(:final folder) => ListBranchesResponse(
      worktrees: [
        for (final w in listed) w.deepCopy()..current = w.path == folder,
      ],
    ),
    GetRelatedWorktreesRequest() => GetRelatedWorktreesResponse(
      worktrees: chatState.related.list,
    ),
    GetRelatedWorktreeStatsRequest(:final paths) =>
      GetRelatedWorktreeStatsResponse(
        stats: [for (final p in paths) RelatedWorktreeStats(path: p)],
      ),
    GetFolderStatusRequest(:final folder) => GetFolderStatusResponse(
      git: true,
      // On no branch it names the commit, as the daemon does.
      branch: switch (listed.where((w) => w.path == folder).firstOrNull) {
        GitWorktree(branch: '') => 'abc1234',
        final w => w?.branch,
      },
      defaultBase: 'main',
    ),
    GetDiffRequest(:final folder) => GetDiffResponse(
      files: [
        if (ovens[folder] case final text?)
          FileChange(
            path: 'oven.go',
            oldText: 'flour\n',
            newText: text,
            added: 1,
            removed: 1,
          ),
      ],
    ),
    _ => null,
  };

  /// Chat c's Changes, its own folder shown, with [comments].
  Future<void> open(
    WidgetTester tester, [
    List<ReviewComment> comments = const [],
  ]) async {
    viewport(tester, const Size(1100, 640));
    diffUnified.value = true;
    fake = FakeDaemon([chat('c', 'claude', 'Better crust')])..answer = answers;
    daemon = await fake.connect(tester);
    setComments('c', comments);
    chatState = ChatState('c', _own)..scope = 'uncommitted';
    chatState.related
      ..client = daemon.client
      ..scope = 'uncommitted';
    addTearDown(() => chatState.scope = null);
    await tester.pumpWidget(
      themed(ChangesView(chat: chatState, daemon: daemon)),
    );
    await tester.pumpAndSettle();
  }

  /// Picks [entry], its row's start, from the worktree menu.
  Future<void> pick(WidgetTester tester, String entry) async {
    await tester.tap(find.byType(MenuField));
    await tester.pumpAndSettle();
    await tester.tap(
      find
          .descendant(
            of: find.byType(MenuItemButton),
            matching: find.textContaining(entry),
          )
          .last,
    );
    await tester.pumpAndSettle();
  }

  /// A click on the first line's number, which opens a comment's box.
  Future<void> clickLine(WidgetTester tester) async {
    final diff = find.byType(UnifiedDiff);
    final c = tester.widget<UnifiedDiff>(diff).controller;
    final row = c.unifiedRows.rowOf(PaneSide.neu, 0);
    final at = Offset(
      c.resources.unifiedGutter.numberRight - 4,
      c.unifiedGeometry.topOfRow(row) + c.resources.lineHeight / 2,
    );
    final click = await tester.startGesture(
      tester.getTopLeft(diff) + at,
      kind: PointerDeviceKind.mouse,
    );
    await tester.pump();
    await click.up();
    await click.removePointer();
    await tester.pumpAndSettle();
  }

  /// The view the diff's comments are made in.
  String? where(WidgetTester tester) =>
      tester.widget<DiffBox>(find.byType(DiffBox)).review?.where;

  testWidgets('comments are made, edited and kept there, apart from the '
      "chat's on a file of the same path", (tester) async {
    await open(tester, [
      _comment('1', 'uncommitted', quote: 'wheat flour', text: "The chat's"),
    ]);
    await pick(tester, 'rye');
    expect(where(tester), _inRye());
    expect(find.byType(CommitBox), findsNothing);
    expect(find.byType(Checkbox), findsNothing);
    expect(_inDiff("The chat's"), findsNothing);
    expect(find.text('Uncommitted, oven.go, Line 1'), findsOne);

    await clickLine(tester);
    await tester.enterText(_field, 'Half');
    // Half written, it waits for its own view.
    await pick(tester, "Chat's folder");
    expect(_field, findsNothing);
    await pick(tester, 'rye');
    expect(tester.widget<EditableText>(_field).controller.text, 'Half');
    await tester.enterText(_field, 'Rye needs longer.');
    await tester.tap(find.text('Comment'));
    await tester.pumpAndSettle();
    final made = commentsOf('c').last;
    expect(
      (made.where, made.path, made.quote),
      (_inRye(), 'oven.go', 'rye flour'),
    );
    expect(_inDiff('Rye needs longer.'), findsOne);

    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(_inDiff('Rye needs longer.')));
    await tester.pumpAndSettle();
    await tester.tap(
      find.descendant(
        of: find.byType(DiffBox),
        matching: find.byTooltip('Edit'),
      ),
    );
    await tester.pumpAndSettle();
    await tester.enterText(_field, 'Rye needs an hour.');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(find.text('Send to agent (2)'), findsOne);

    // Kept across a relaunch, and listed from the chat's folder with the
    // worktree named.
    rereadReviews();
    await pick(tester, "Chat's folder");
    expect(_inDiff('Rye needs an hour.'), findsNothing);
    expect(find.text('Rye needs an hour.'), findsOne);
    expect(find.text('rye, Uncommitted, oven.go, Line 1'), findsOne);
    await pick(tester, 'rye');
    expect(_inDiff('Rye needs an hour.'), findsOne);
    await closeView(tester, daemon);
  });

  testWidgets("the main folder's go to the chat's agent, from any view, its "
      'folder and branch named', (tester) async {
    await open(tester);
    await pick(tester, 'main');
    final inMain = whereIn('uncommitted', worktree: otherKey(_main, [_main]));
    expect(where(tester), inMain);
    setComments('c', [
      _comment('1', inMain, quote: 'plain flour', text: 'Sift it.'),
      _comment('2', _inRye()),
    ]);
    await pick(tester, "Chat's folder");
    await tester.tap(find.text('Send to agent (2)'));
    await tester.pumpAndSettle();
    expect(chatState.tab.value, ChatTab.chat);
    expect(chatState.draft.replies.value.map((r) => (r.text, r.from)), [
      ('Sift it.', _lead('`$_repo` on branch `main`')),
      ('Rye needs longer.', _lead('`$_rye` on branch `rye`')),
    ]);
    // One taken out of the box is removed, as the chat's own is.
    chatState.draft.replies.value = [chatState.draft.replies.value.first];
    await tester.pump(const Duration(seconds: 3));
    expect(commentsOf('c').map((c) => c.id), ['1']);
    chatState.draft.replies.value = const [];
    await tester.pump(const Duration(seconds: 3));
    await closeView(tester, daemon);
  });

  test("sent after a relaunch, to the side chat's box, the lead still names "
      'the folder and branch', () {
    setComments('w', [
      _comment('1', _inRye()),
      _comment('2', _inRye(''), text: 'On no branch.'),
    ]);
    rereadReviews();
    final chat = ChatState('w', _own); // nothing listed yet
    final side = chat.side.value = ChatState('ws', _own);
    expect(reviewToBox(chat, into: sendTarget(chat, .side)), 2);
    expect(side.draft.replies.value.map((r) => r.from), [
      _lead('`$_rye` on branch `rye`'),
      _lead('`$_rye`'),
    ]);
    expect(chat.draft.replies.value, isEmpty);
  });

  testWidgets('gone since, the list and the agent are told', (tester) async {
    await open(tester, [_comment('1', _inRye())]);
    expect(find.text('rye, Uncommitted, oven.go, Line 1'), findsOne);
    listed.removeLast();
    await ChatChanges.of(daemon, chatState).listBranches();
    await tester.pumpAndSettle();
    expect(find.text('rye (removed), Uncommitted, oven.go, Line 1'), findsOne);
    await tester.tap(find.text('Send to agent (1)'));
    await tester.pumpAndSettle();
    expect(
      chatState.draft.replies.value.single.from,
      _lead('`$_rye` on branch `rye` (removed since)'),
    );
    chatState.draft.replies.value = const [];
    await tester.pump(const Duration(seconds: 3));
    await closeView(tester, daemon);
  });

  testWidgets('its folder on another branch since, made again or switched, '
      "shares none of the old branch's comments", (tester) async {
    await open(tester, [
      _comment('1', _inRye(), quote: 'flour', text: 'On rye'),
      _comment('2', _inRye(), text: 'Sent on rye', sent: true),
    ]);
    // The menu was listed before: the read finds the branch it is on now.
    listed.last.branch = 'spelt';
    ovens[_rye] = 'flour\n';
    await pick(tester, 'rye');
    expect(where(tester), _inRye('spelt'));
    expect(
      find.descendant(of: find.byType(MenuField), matching: find.text('spelt')),
      findsOne,
    );
    expect(_inDiff('On rye'), findsNothing);
    expect(find.text('rye, Uncommitted, oven.go, Line 1'), findsOne);
    // The sent one's turn ended, and no view reads its branch: it's done.
    expect(commentsOf('c').map((c) => c.id), ['1']);
    await tester.tap(find.text('Send to agent (1)'));
    await tester.pumpAndSettle();
    expect(
      chatState.draft.replies.value.single.from,
      _lead('`$_rye` on branch `rye` (now on branch `spelt`)'),
    );
    chatState.draft.replies.value = const [];
    await tester.pump(const Duration(seconds: 3));
    await closeView(tester, daemon);
  });

  testWidgets('a sent one goes with its worktree, whatever the view shows', (
    tester,
  ) async {
    Future<void> reload() async {
      for (var i = 0; i < 2; i++) {
        // The chat's folder is read beside the listing: the next has it.
        await tester.tap(find.byTooltip('Reload'));
        await tester.pumpAndSettle();
      }
    }

    await open(tester, [
      _comment('1', _inRye(), sent: true),
      _comment('2', _inRye(), text: 'Not sent'),
    ]);
    await reload();
    expect(commentsOf('c'), hasLength(2), reason: 'a view still reads both');
    final rye = listed.removeLast();
    chatState.busy = true;
    await reload();
    expect(commentsOf('c'), hasLength(2), reason: 'its turn goes on');
    chatState.busy = false;
    await reload();
    expect(commentsOf('c').map((c) => c.id), ['2']);

    // On another branch, and the agent's own from there on.
    setComments('c', [_comment('1', _inRye(), sent: true)]);
    listed.add(rye..branch = 'spelt');
    chatState.related.take([
      RelatedWorktree(path: _rye, branch: 'spelt', state: 'present'),
    ]);
    await reload();
    expect(commentsOf('c'), isEmpty);
    await closeView(tester, daemon);
  });

  testWidgets("the chat in another repository, whose listing hasn't it, says "
      'nothing of it being removed', (tester) async {
    await open(tester, [
      _comment('1', _inRye()),
      _comment('2', _inRye(), sent: true),
    ]);
    listed = [GitWorktree(path: '/garden', branch: 'main', main: true)];
    chatState.moved('/garden');
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Reload'));
    await tester.pumpAndSettle();
    expect(find.text('rye, Uncommitted, oven.go, Line 1'), findsNWidgets(2));
    await tester.tap(find.text('Send to agent (1)'));
    await tester.pumpAndSettle();
    expect(
      chatState.draft.replies.value.single.from,
      _lead('`$_rye` on branch `rye`'),
    );
    chatState.draft.replies.value = const [];
    await tester.pump(const Duration(seconds: 3));
    await closeView(tester, daemon);
  });

  testWidgets('a sent one goes once its turn ended and its lines changed', (
    tester,
  ) async {
    await open(tester);
    await pick(tester, 'rye');
    setComments('c', [_comment('1', _inRye(), sent: true)]);
    await tester.pumpAndSettle();
    ovens[_rye] = 'rye flour, sifted\n';
    chatState.busy = true;
    await tester.tap(find.byTooltip('Reload'));
    await tester.pumpAndSettle();
    expect(commentsOf('c').single.outdated, isTrue);
    chatState.busy = false;
    await tester.tap(find.byTooltip('Reload'));
    await tester.pumpAndSettle();
    expect(commentsOf('c'), isEmpty);
    await closeView(tester, daemon);
  });

  testWidgets('claimed by the agent since, its comments and the one half '
      "written are the related worktree's", (tester) async {
    await open(tester);
    await pick(tester, 'rye');
    setComments('c', [_comment('1', _inRye())]);
    await tester.pumpAndSettle();
    await clickLine(tester);
    await tester.enterText(_field, 'Half');
    // A record removed before at its path: the new one's is its second.
    RelatedWorktree record(String branch, String state) => RelatedWorktree(
      path: _rye,
      branch: branch,
      baseCommit: 'b' * 40,
      lastHead: 'c' * 40,
      callId: branch,
      state: state,
    );
    chatState.related.take([
      record('stollen', 'removed'),
      record('rye', 'present'),
    ]);
    await tester.pumpAndSettle();
    expect(where(tester), _inRye(), reason: 'as it was, until picked');
    await pick(tester, 'rye');
    final claimed = whereIn('uncommitted', worktree: relatedKey(_rye, 1));
    expect(where(tester), claimed);
    expect(commentsOf('c').single.where, claimed);
    expect(_inDiff('Rye needs longer.'), findsOne);
    expect(tester.widget<EditableText>(_field).controller.text, 'Half');
    await tester.tap(find.text('Comment'));
    await tester.pumpAndSettle();
    expect(commentsOf('c').map((c) => c.where), [claimed, claimed]);
    await closeView(tester, daemon);
  });

  for (final branch in ['rye', '']) {
    testWidgets(
      'the chat moved there since, its comments and the one half '
      "written are the chat's own, on ${branch.isEmpty ? 'no' : 'a'} branch",
      (tester) async {
        listed.last.branch = branch;
        await open(tester, [_comment('1', _inRye(branch))]);
        await pick(tester, 'rye');
        expect(_inDiff('Rye needs longer.'), findsOne);
        await clickLine(tester);
        await tester.enterText(_field, 'Half');
        chatState.moved(_rye);
        await tester.pumpAndSettle();
        chatState.scope = 'uncommitted'; // a move forgets the scope picked
        await tester.pumpAndSettle();
        expect(commentsOf('c').single.where, 'uncommitted');
        expect(_inDiff('Rye needs longer.'), findsOne);
        expect(tester.widget<EditableText>(_field).controller.text, 'Half');
        await closeView(tester, daemon);
      },
    );
  }

  testWidgets('one half written stays in sight as the folder goes to another '
      'branch', (tester) async {
    await open(tester);
    await pick(tester, 'rye');
    await clickLine(tester);
    await tester.enterText(_field, 'Half');
    listed.last.branch = 'spelt';
    ovens[_rye] = 'yeast\nrye flour\n';
    await tester.tap(find.byTooltip('Reload'));
    await tester.pumpAndSettle();
    expect(where(tester), _inRye('spelt'));
    expect(tester.widget<EditableText>(_field).controller.text, 'Half');
    // Another folder's file of the path has no part in it.
    await pick(tester, 'main');
    expect(_field, findsNothing);
    listed.last.branch = '';
    await pick(tester, 'spelt');
    expect(tester.widget<EditableText>(_field).controller.text, 'Half');
    await tester.tap(find.text('Comment'));
    await tester.pumpAndSettle();
    final made = commentsOf('c').single;
    expect((made.where, made.start), (_inRye(''), 2));
    await closeView(tester, daemon);
  });

  testWidgets('a saved one being changed as the folder goes to another branch '
      'stays with its own, what was typed a new one', (tester) async {
    await open(tester, [_comment('1', _inRye())]);
    await pick(tester, 'rye');
    final mouse = await addMouse(tester);
    Future<void> edit() async {
      await mouse.moveTo(tester.getCenter(_inDiff('Rye needs longer.')));
      await tester.pumpAndSettle();
      await tester.tap(
        find.descendant(
          of: find.byType(DiffBox),
          matching: find.byTooltip('Edit'),
        ),
      );
      await tester.pumpAndSettle();
    }

    Future<void> to(String branch) async {
      listed.last.branch = branch;
      await tester.tap(find.byTooltip('Reload'));
      await tester.pumpAndSettle();
    }

    await edit();
    await to('spelt');
    expect(_field, findsNothing, reason: 'nothing typed, nothing to keep');
    await to('rye');
    await tester.enterText(_field, 'Rye needs an hour.');
    await to('spelt');
    expect(
      tester.widget<EditableText>(_field).controller.text,
      'Rye needs an hour.',
    );
    expect(commentsOf('c').single.where, _inRye());
    await tester.tap(find.text('Comment'));
    await tester.pumpAndSettle();
    expect(commentsOf('c').map((c) => (c.where, c.text)), [
      (_inRye(), 'Rye needs longer.'),
      (_inRye('spelt'), 'Rye needs an hour.'),
    ]);
    await closeView(tester, daemon);
  });

  test("after a restart, a card waits only for its own branch's comment", () {
    final chat = ChatState('c', _own);
    setComments('c', [_comment('1', _inRye()), _comment('2', _inRye('spelt'))]);
    reviewToBox(chat);
    final cards = chat.draft.replies.value;
    expect(cards, hasLength(2));
    // A restart forgets which card each comment went as; spelt's is then
    // taken out of the box, and both files are read gone.
    final kept = commentsOf('c');
    forgetReviews();
    setComments('c', kept);
    chat.draft.replies.value = [cards.first];
    filesRead(chat, _inRye('spelt'), const [], idle: true);
    filesRead(chat, _inRye(), const [], idle: true);
    expect(commentsOf('c').map((c) => c.id), ['1']);
  });

  test('its key names its folder and branch, and no related record', () {
    expect(relatedPath(_key()), _rye); // all an older app reads of it
    final w = otherOf(_key('feat/rye'))!;
    expect((w.path, w.branch, w.state), (_rye, 'feat/rye', 'present'));
    expect(otherOf(relatedKey(_rye, 0)), isNull);
    expect(otherOf(relatedKey(_rye, 1)), isNull);
    expect(whereLabel(_inRye('')), 'rye, Uncommitted'); // its folder's name
  });
}
