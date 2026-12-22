import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_bar.dart';
import 'package:nushi/changes/chat_changes.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/changes/move_chat_here.dart';
import 'package:nushi/changes/push_button.dart';
import 'package:nushi/changes/review.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/worktrees/related_worktrees.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'worktree_follow_fixture.dart';

// The Changes bar's worktree menu (ADR 0081's amendment of 2026-12-11): in
// sections, never filtered, a removed worktree left out but for the one
// shown. Invented: the repository atlas and its worktrees.

/// A subagent's worktree, present unless said, with its own head.
RelatedWorktree _sub(
  String name, {
  String state = 'present',
  String? branch,
  bool merged = false,
  String head = 'd',
}) => followWorktree(
  name,
  branch: branch,
  dir: '.claude/worktrees',
  state: state,
  own: false,
  merged: merged,
  head: head * 40,
  call: 'sub-$name',
);

/// Twelve present worktrees, found oldest first, and removed ones among
/// them: two with commits, one merged, one with nothing to show.
final List<RelatedWorktree> _long = [
  for (var i = 1; i <= 12; i++) ...[
    _sub('task-$i'),
    if (i == 3) _sub('gone-work', state: 'removed'),
    if (i == 5) _sub('gone-merged', state: 'removed', merged: true),
    if (i == 7) _sub('gone-empty', state: 'removed', head: 'b'),
    if (i == 9) _sub('agent-a71c', branch: '', state: 'removed'),
  ],
];

const _searchCache = '$followRepo/.worktrees/search-cache';

/// The repository's worktrees as git lists them: the main folder, the
/// chat's, the agent's, and two more, one locked.
final List<GitWorktree> _repoWorktrees = [
  GitWorktree(
    path: '$followRepo/.worktrees/billing-export',
    branch: 'billing-export',
    locked: true,
  ),
  GitWorktree(path: _searchCache, branch: 'search-cache'),
  GitWorktree(path: followRepo, branch: 'main', main: true),
  GitWorktree(path: followChatFolder, branch: 'nushi/paginate-feed'),
  GitWorktree(path: followAgentFolder, branch: 'feed-pagination'),
];

/// The app on the Changes tab.
Future<(FakeDaemon, Daemon)> _open(
  WidgetTester tester,
  List<RelatedWorktree> related, {
  List<GitWorktree> worktrees = const [],
}) async {
  showDetails.value = false;
  final (fake, d) = await openFollow(
    tester,
    related: related,
    worktrees: worktrees,
  );
  d.chats['c']!.tab.value = ChatTab.changes;
  await tester.pumpAndSettle();
  return (fake, d);
}

/// Opens the menu from its label, [label].
Future<void> _openMenu(WidgetTester tester, String label) async {
  await tester.tap(
    find.descendant(of: find.byType(ChangesBar), matching: find.text(label)),
  );
  await tester.pumpAndSettle();
}

/// The menu's row of [label]: its last, past the bar's label. A row's
/// detail follows its label in the row's one text.
Finder _row(String label, [String detail = '']) =>
    find.text(detail.isEmpty ? label : '$label   $detail').last;

/// The chat's folder's row, which names its branch.
const _own = "Chat's folder   nushi/paginate-feed";

/// The open menu's panel as a picture (as branch_menu_test's): the
/// window's layer cut to it.
Future<ui.Image> _menuImage(WidgetTester tester) {
  final panel = tester.getRect(
    find
        .ancestor(
          of: find.byType(MenuItemButton).first,
          matching: find.byType(Material),
        )
        .first,
  );
  var boundary = tester.renderObject(find.byType(MaterialApp));
  while (!boundary.isRepaintBoundary) {
    boundary = boundary.parent!;
  }
  final layer = boundary.debugLayer! as OffsetLayer;
  final ratio = tester.view.devicePixelRatio;
  // The window's own layer is in physical pixels; a box's, in points.
  return boundary is RenderBox
      ? layer.toImage(
          boundary.globalToLocal(panel.topLeft) & panel.size,
          pixelRatio: ratio,
        )
      : layer.toImage(
          Rect.fromLTRB(
            panel.left * ratio,
            panel.top * ratio,
            panel.right * ratio,
            panel.bottom * ratio,
          ),
        );
}

void main() {
  setUpAll(loadFonts);

  testWidgets('past ten rows the headings stay, with no filter field; the '
      'removed are left out, the rest newest first', (tester) async {
    final (_, d) = await _open(tester, _long);
    final boxes = find.byType(EditableText).evaluate().length;
    await _openMenu(tester, "Chat's folder");
    expect(find.byType(EditableText).evaluate().length, boxes);
    expect(find.text('Related worktrees'), findsOne);
    for (final gone in ['gone-work', 'gone-merged', 'gone-empty']) {
      expect(find.textContaining(gone), findsNothing);
    }
    expect(find.textContaining('agent-a71c'), findsNothing);
    final tops = [
      for (final n in [_own, 'task-12', 'task-11', 'task-1'])
        tester.getTopLeft(_row(n)).dy,
    ];
    expect(tops, orderedEquals([...tops]..sort()));
    expect(
      tester.getTopLeft(find.text('Related worktrees')).dy,
      inExclusiveRange(tops[0], tops[1]),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a removed worktree shown stays a row until another is '
      'picked', (tester) async {
    final (_, d) = await _open(tester, [_sub('task-1'), _sub('gone-work')]);
    final c = d.chats['c']!;
    c.related.pick(c.related.keyOf(c.related.list.last));
    await tester.pumpAndSettle();
    // The agent removes it while it shows.
    c.related.take([_sub('task-1'), _sub('gone-work', state: 'removed')]);
    await tester.pumpAndSettle();
    expect(c.related.picked?.branch, 'gone-work');
    await _openMenu(tester, 'gone-work');
    expect(_row('gone-work', 'Removed'), findsOne);
    await tester.tap(_row('task-1'));
    await tester.pumpAndSettle();
    await _openMenu(tester, 'task-1');
    expect(find.textContaining('gone-work'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a merged worktree there says so; a detached one goes by its '
      "folder's name", (tester) async {
    final (_, d) = await _open(tester, [
      _sub('search-index', merged: true),
      _sub('agent-b204', branch: ''),
    ]);
    await _openMenu(tester, "Chat's folder");
    expect(_row('search-index', 'Merged'), findsOne);
    expect(_row('agent-b204', 'detached'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the chat's own folder isn't a related row, nor its heading "
      'with nothing else', (tester) async {
    final own = followWorktree('brisk-otter', branch: 'nushi/paginate-feed');
    final (_, d) = await _open(tester, [own]);
    await _openMenu(tester, "Chat's folder");
    expect(find.text('Related worktrees'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  group('other worktrees', () {
    testWidgets("the repository's others, main first then by name: not the "
        "chat's, nor one a related row shows", (tester) async {
      final (_, d) = await _open(tester, [
        followFeed,
      ], worktrees: _repoWorktrees);
      await _openMenu(tester, "Chat's folder");
      expect(find.text('Other worktrees'), findsOne);
      final tops = [
        for (final r in [
          _row('feed-pagination'),
          _row('main', 'Main folder'),
          _row('billing-export', 'locked'),
          _row('search-cache'),
        ])
          tester.getTopLeft(r).dy,
      ];
      expect(tops, orderedEquals([...tops]..sort()));
      expect(
        tester.getTopLeft(find.text('Other worktrees')).dy,
        inExclusiveRange(tops[0], tops[1]),
      );
      // Its related row only; the chat's folder isn't a row of its own.
      expect(find.textContaining('feed-pagination'), findsOne);
      expect(find.textContaining('nushi/paginate-feed'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("a removed record's path doesn't keep out a worktree made "
        'there again', (tester) async {
      final gone = followWorktree('search-cache', state: 'removed', own: false);
      final (_, d) = await _open(tester, [gone], worktrees: _repoWorktrees);
      await _openMenu(tester, "Chat's folder");
      expect(find.text('Related worktrees'), findsNothing);
      expect(_row('search-cache'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('only a click reads one; it shows read only, but for '
        'comments, Move chat here in the bar; a new related list keeps it', (
      tester,
    ) async {
      final (fake, d) = await _open(
        tester,
        const [],
        worktrees: _repoWorktrees,
      );
      final c = d.chats['c']!;
      expect(
        fake.calls.whereType<GetDiffRequest>().where(
          (r) => r.folder == _searchCache,
        ),
        isEmpty,
      );
      await _openMenu(tester, "Chat's folder");
      await tester.tap(_row('search-cache'));
      await tester.pumpAndSettle();
      final diff = fake.calls.whereType<GetDiffRequest>().last;
      expect((diff.folder, diff.base), (_searchCache, 'origin/main'));
      expect(c.related.other?.path, _searchCache);
      expect(
        find.descendant(
          of: find.byType(ChangesBar),
          matching: find.text('search-cache'),
        ),
        findsOne,
      );
      expect(find.byType(CommitBox), findsNothing);
      expect(find.byType(PushButton), findsNothing);
      // Its review comments go to the chat's agent.
      expect(
        tester.widget<DiffBox>(find.byType(DiffBox)).review?.where,
        whereIn(
          'branch',
          worktree: otherKey(_repoWorktrees[1], _repoWorktrees),
        ),
      );
      final move = find.descendant(
        of: find.byType(ChangesBar),
        matching: find.byType(MoveChatHere),
      );
      expect(move, findsOne);
      // A look's new list doesn't reset it, nor read it again.
      final reads = fake.calls.whereType<GetDiffRequest>().length;
      c.related.take([followFeed]);
      await tester.pumpAndSettle();
      expect(c.related.other?.path, _searchCache);
      expect(fake.calls.whereType<GetDiffRequest>().length, reads);
      // Moved there, as from any row.
      await tester.tap(move);
      await tester.pumpAndSettle();
      expect(find.text('Move to the worktree of search-cache?'), findsOne);
      await tester.tap(find.widgetWithText(Button, 'Move'));
      await tester.pumpAndSettle();
      final moved = fake.calls.whereType<MoveChatRequest>().single;
      expect((moved.folder, moved.worktree), (_searchCache, false));
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("picking the chat's folder or a related row ends it", (
      tester,
    ) async {
      final (_, d) = await _open(tester, [
        followFeed,
      ], worktrees: _repoWorktrees);
      final c = d.chats['c']!;
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      await _openMenu(tester, 'search-cache');
      await tester.tap(_row(_own));
      await tester.pumpAndSettle();
      expect((c.related.other, c.related.showing), (null, null));
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      await _openMenu(tester, 'search-cache');
      await tester.tap(_row('feed-pagination'));
      await tester.pumpAndSettle();
      expect(c.related.other, isNull);
      expect(c.related.picked?.path, followAgentFolder);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('one removed while shown stays on screen, Move off, until '
        'another is picked', (tester) async {
      final (fake, d) = await _open(
        tester,
        const [],
        worktrees: _repoWorktrees,
      );
      final c = d.chats['c']!;
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      expect(find.textContaining('page.go'), findsOne);
      fake.on(
        (input) => input is ListBranchesRequest
            ? ListBranchesResponse(
                worktrees: [
                  for (final w in _repoWorktrees)
                    if (w.path != _searchCache)
                      w.deepCopy()..current = w.path == followChatFolder,
                ],
              )
            : null,
      );
      await ChatChanges.of(d, c).listBranches();
      await tester.pumpAndSettle();
      expect(find.textContaining('page.go'), findsOne);
      final bar = find.descendant(
        of: find.byType(ChangesBar),
        matching: find.text('search-cache'),
      );
      expect(bar, findsOne);
      final button = tester.widget<Button>(
        find.descendant(
          of: find.byType(MoveChatHere),
          matching: find.byType(Button),
        ),
      );
      expect(button.onPressed, isNull);
      expect(button.tooltip, 'The worktree was removed');
      await tester.tap(bar);
      await tester.pumpAndSettle();
      expect(find.textContaining('search-cache'), findsOne); // the label
      await tester.tap(_row(_own));
      await tester.pumpAndSettle();
      expect(bar, findsNothing);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('its tooltip points to Move chat here only where the bar '
        'has it', (tester) async {
      final (_, d) = await _open(tester, const [], worktrees: _repoWorktrees);
      final c = d.chats['c']!;
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      String tip() => tester.widget<MenuField>(find.byType(MenuField)).tooltip;
      expect(find.byType(MoveChatHere), findsOne);
      const tells =
          "Nushi doesn't stage or commit here; comments go to the chat's agent";
      expect(tip(), "$tells. Move chat here makes it the chat's folder");
      // Archived, picked again: the bar has no move.
      c.related.pick(null);
      await tester.pumpAndSettle();
      c.archived = true;
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      expect(find.byType(MoveChatHere), findsNothing);
      expect(tip(), tells);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a Reload that finds its folder gone turns Move off and '
        'lists the worktrees again', (tester) async {
      final (fake, d) = await _open(
        tester,
        const [],
        worktrees: _repoWorktrees,
      );
      final c = d.chats['c']!;
      c.related.pickOther(_repoWorktrees[1], _repoWorktrees);
      await tester.pumpAndSettle();
      Button move() => tester.widget<Button>(
        find.descendant(
          of: find.byType(MoveChatHere),
          matching: find.byType(Button),
        ),
      );
      expect(move().onPressed, isNotNull);
      // Removed: its folder is gone, and git no longer lists it.
      fake.on(
        (input) => switch (input) {
          GetFolderStatusRequest(folder: _searchCache) =>
            GetFolderStatusResponse(gone: true),
          ListBranchesRequest() => ListBranchesResponse(
            worktrees: [
              for (final w in _repoWorktrees)
                if (w.path != _searchCache)
                  w.deepCopy()..current = w.path == followChatFolder,
            ],
          ),
          _ => null,
        },
      );
      final listings = fake.calls.whereType<ListBranchesRequest>().length;
      await tester.tap(find.byTooltip('Reload'));
      await tester.pumpAndSettle();
      expect(find.text('The folder is gone.'), findsOne);
      expect(move().onPressed, isNull);
      expect(move().tooltip, 'The worktree was removed');
      expect(
        fake.calls.whereType<ListBranchesRequest>().length,
        greaterThan(listings),
      );
      // Shown still, by name; the menu no longer lists it.
      await _openMenu(tester, 'search-cache');
      expect(find.textContaining('search-cache'), findsOne); // the label
      await closeView(tester, d);
    }, variant: onMac);
  });

  // The open menu: related worktrees there, the repository's others, and
  // removed records left out. Its panel is the same at any window width
  // past its own, so one size.
  for (final b in Brightness.values) {
    testWidgets('golden: the menu open, ${b.name}', (tester) async {
      showDetails.value = false;
      final (_, d) = await openFollow(
        tester,
        related: [
          _sub('agent-a71c', branch: '', state: 'removed'),
          _sub('api-retry'),
          _sub('docs-refresh'),
          _sub('login-copy', state: 'removed'),
          _sub('search-index', merged: true),
          _sub('agent-b204', branch: ''),
          followFeed,
        ],
        worktrees: _repoWorktrees,
        brightness: b,
      );
      d.chats['c']!.tab.value = ChatTab.changes;
      await tester.pumpAndSettle();
      await _openMenu(tester, "Chat's folder");
      await expectLater(
        _menuImage(tester),
        matchesGoldenFile('goldens/changes_worktree_menu_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
