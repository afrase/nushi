// The Changes bar's worktree menu, looked at full size (ADR 0081's
// amendments of 2026-12-11): open, in a chat with four related worktrees
// there, the repository's three others, and removed records that must not
// show; and one of the others picked, read only. Invented: the repository
// atlas and its worktrees.

import 'package:diff_view/diff_view.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'worktree_follow_fixture.dart';

const _searchCache = '$followRepo/.worktrees/search-cache';

RelatedWorktree _sub(
  String name, {
  String state = 'present',
  bool merged = false,
  String branch = '',
  String head = 'd',
}) => followWorktree(
  name,
  branch: branch.isEmpty && state == 'present' ? name : branch,
  dir: '.claude/worktrees',
  state: state,
  own: false,
  merged: merged,
  head: head * 40,
  call: 'sub-$name',
);

/// Found oldest first: removed ones among four there.
final List<RelatedWorktree> _related = [
  _sub('agent-a71c', state: 'removed'),
  _sub('api-retry'),
  _sub('login-copy', branch: 'login-copy', state: 'removed'),
  _sub('image-resize', branch: 'image-resize', state: 'removed', merged: true),
  _sub('docs-refresh'),
  _sub('agent-0b7d', state: 'removed', head: 'b'),
  _sub('search-index', merged: true),
  _sub('rate-limit', branch: 'rate-limit', state: 'removed'),
  followFeed,
];

final List<GitWorktree> _worktrees = [
  GitWorktree(path: followRepo, branch: 'main', main: true),
  GitWorktree(path: followChatFolder, branch: 'nushi/paginate-feed'),
  GitWorktree(path: _searchCache, branch: 'search-cache'),
  GitWorktree(
    path: '$followRepo/.worktrees/billing-export',
    branch: 'billing-export',
    locked: true,
  ),
  for (final w in _related)
    if (w.state == 'present') GitWorktree(path: w.path, branch: w.branch),
];

final GetDiffResponse _cacheDiff = GetDiffResponse(
  files: [
    FileChange(
      path: 'internal/search/cache.go',
      oldText:
          'package search\n\nfunc Find(q string) []Hit { return run(q) }\n',
      newText:
          'package search\n\n// Find answers from the cache while it is '
          'fresh.\nfunc Find(q string) []Hit {\n'
          '\tif hits, ok := cache.Get(q); ok {\n\t\treturn hits\n\t}\n'
          '\treturn run(q)\n}\n',
      added: 5,
      removed: 1,
      status: 'modified',
    ),
    FileChange(
      path: 'internal/search/cache_test.go',
      newText: 'package search\n',
      added: 1,
      status: 'added',
    ),
  ],
);

/// Waits for the diff's code colours, which come from an isolate.
Future<void> _coloured(WidgetTester tester) async {
  DiffLineSource lines() {
    final split = find.byType(SideBySideDiff);
    return split.evaluate().isNotEmpty
        ? tester.widget<SideBySideDiff>(split).controller.lines
        : tester.widget<UnifiedDiff>(find.byType(UnifiedDiff)).controller.lines;
  }

  await untilReal(
    tester,
    () => lines().lineAt(PaneSide.neu, 0)!.syntax.isNotEmpty,
  );
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final b in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      final w = width.round();
      Future<void> shot(WidgetTester tester, String name) =>
          render(tester, find.byType(NushiApp), '${name}_${w}_${b.name}');

      Future<ChatState> open(WidgetTester tester) async {
        showDetails.value = false;
        sidebarHidden.value = width == 1700;
        final (fake, d) = await openFollow(
          tester,
          related: _related,
          worktrees: _worktrees,
          size: Size(width, 900),
          brightness: b,
        );
        fake.on(
          (input) => input is GetDiffRequest && input.folder == _searchCache
              ? _cacheDiff
              : null,
        );
        addTearDown(() => closeView(tester, d));
        final c = d.chats['c']!..tab.value = ChatTab.changes;
        await tester.pumpAndSettle();
        return c;
      }

      renderTest('the menu open, $w wide, ${b.name}', (tester) async {
        await open(tester);
        await tester.tap(find.text("Chat's folder"));
        await tester.pumpAndSettle();
        await shot(tester, 'menu_open');
      }, variant: onMac);

      renderTest('another worktree picked, $w wide, ${b.name}', (tester) async {
        await open(tester);
        await tester.tap(find.text("Chat's folder"));
        await tester.pumpAndSettle();
        await tester.tap(find.text('search-cache').last);
        await tester.pumpAndSettle();
        await _coloured(tester);
        await shot(tester, 'other_picked');
      }, variant: onMac);
    }
  }
}
