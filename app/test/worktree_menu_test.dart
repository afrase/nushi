import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_bar.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';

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

/// The app on the Changes tab.
Future<(FakeDaemon, Daemon)> _open(
  WidgetTester tester,
  List<RelatedWorktree> related,
) async {
  showDetails.value = false;
  final (fake, d) = await openFollow(tester, related: related);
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
}
