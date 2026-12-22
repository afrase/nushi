// The Changes bar's worktree menu, looked at full size (ADR 0081's
// amendments of 2026-12-11): open, in a chat with four related worktrees
// there, the repository's three others, and removed records that must not
// show; one of the others picked, read only, a review comment on it, listed
// from the chat's folder and sent to the chat, the menu open on it, gone
// while shown, and its Move off while the agent works. Invented: the repository
// atlas and its worktrees.

import 'package:diff_view/diff_view.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_bar.dart';
import 'package:nushi/changes/move_chat_here.dart';
import 'package:nushi/changes/review.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/worktrees/related_worktrees.dart';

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

      Future<(FakeDaemon, ChatState)> open(
        WidgetTester tester, {
        ChatStatus? status,
      }) async {
        showDetails.value = false;
        sidebarHidden.value = width == 1700;
        final (fake, d) = await openFollow(
          tester,
          related: _related,
          worktrees: _worktrees,
          size: Size(width, 900),
          brightness: b,
          status: status,
        );
        fake.on(
          (input) => input is GetDiffRequest && input.folder == _searchCache
              ? _cacheDiff
              : null,
        );
        addTearDown(() => closeView(tester, d));
        final c = d.chats['c']!..tab.value = ChatTab.changes;
        await tester.pumpAndSettle();
        return (fake, c);
      }

      /// Picks search-cache from the menu, its diff read and coloured.
      Future<void> pickCache(WidgetTester tester) async {
        await tester.tap(find.text("Chat's folder"));
        await tester.pumpAndSettle();
        await tester.tap(find.text('search-cache').last);
        await tester.pumpAndSettle();
        await _coloured(tester);
      }

      /// The bar's label, to open the menu from.
      Finder label(String name) => find.descendant(
        of: find.byType(ChangesBar),
        matching: find.text(name),
      );

      renderTest('the menu open, $w wide, ${b.name}', (tester) async {
        await open(tester);
        await tester.tap(find.text("Chat's folder"));
        await tester.pumpAndSettle();
        await shot(tester, 'menu_open');
      }, variant: onMac);

      renderTest('another worktree picked, $w wide, ${b.name}', (tester) async {
        await open(tester);
        await pickCache(tester);
        await shot(tester, 'other_picked');
      }, variant: onMac);

      renderTest('a comment on another worktree, sent and listed, $w wide, '
          '${b.name}', (tester) async {
        final (_, c) = await open(tester);
        await pickCache(tester);
        ReviewComment on(
          String id,
          GitWorktree w, {
          required String path,
          required int line,
          required String quote,
          required String text,
        }) => ReviewComment(
          id: id,
          where: whereIn('branch', worktree: otherKey(w, _worktrees)),
          path: path,
          old: false,
          start: line,
          end: line,
          quote: quote,
          text: text,
        );
        setComments('c', [
          on(
            '1',
            _worktrees[2],
            path: 'internal/search/cache.go',
            line: 5,
            quote: '\tif hits, ok := cache.Get(q); ok {',
            text: 'Lower-case the query first, or Rye and rye miss.',
          ),
          on(
            '2',
            _worktrees.first,
            path: 'web/feed.ts',
            line: 1,
            quote: 'loadMore(cursor)',
            text: 'Stop when there is no cursor.',
          ),
        ]);
        await tester.pumpAndSettle();
        await shot(tester, 'other_comment');
        await tester.tap(label('search-cache'));
        await tester.pumpAndSettle();
        await tester.tap(find.textContaining("Chat's folder").last);
        await tester.pumpAndSettle();
        await shot(tester, 'other_comments_elsewhere');
        reviewToBox(c);
        await tester.pumpAndSettle();
        await shot(tester, 'other_comments_sent');
        c.draft.replies.value = const [];
        await tester.pump(const Duration(seconds: 3));
      }, variant: onMac);

      renderTest('the menu open on another worktree, $w wide, ${b.name}', (
        tester,
      ) async {
        await open(tester);
        await pickCache(tester);
        await tester.tap(label('search-cache'));
        await tester.pumpAndSettle();
        await shot(tester, 'menu_other_checked');
      }, variant: onMac);

      renderTest('another worktree gone while shown, $w wide, ${b.name}', (
        tester,
      ) async {
        final (fake, _) = await open(tester);
        await pickCache(tester);
        // Removed: its folder is gone, and git no longer lists it.
        fake.on(
          (input) => switch (input) {
            GetFolderStatusRequest(folder: _searchCache) =>
              GetFolderStatusResponse(gone: true),
            ListBranchesRequest() => ListBranchesResponse(
              worktrees: [
                for (final w in _worktrees)
                  if (w.path != _searchCache)
                    w.deepCopy()..current = w.path == followChatFolder,
              ],
            ),
            _ => null,
          },
        );
        await tester.tap(find.byTooltip('Reload'));
        await tester.pumpAndSettle();
        expect(find.text('The folder is gone.'), findsOne);
        await shot(tester, 'other_gone');
        await tester.tap(label('search-cache'));
        await tester.pumpAndSettle();
        await shot(tester, 'other_gone_menu');
      }, variant: onMac);

      renderTest('Move chat here off while the agent works, $w wide, '
          '${b.name}', (tester) async {
        await open(tester, status: ChatStatus(busy: true));
        await pickCache(tester);
        final mouse = await tester.createGesture(kind: PointerDeviceKind.mouse);
        await mouse.addPointer(location: Offset.zero);
        await mouse.moveTo(tester.getCenter(find.byType(MoveChatHere)));
        await tester.pump(const Duration(seconds: 1));
        await tester.pump(const Duration(milliseconds: 300));
        expect(find.textContaining('Once the agent is done'), findsOne);
        await shot(tester, 'move_off_working');
        await mouse.moveTo(Offset.zero);
        await tester.pumpAndSettle();
        await mouse.removePointer();
      }, variant: onMac);
    }
  }
}
