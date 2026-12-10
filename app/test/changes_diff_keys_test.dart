import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_view.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/file_tree.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/theme/theme.dart';

import 'changes_keys_fixture.dart';
import 'diff_select.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The keys of the Changes tab's diff: Tab takes them from the file list,
// ↑ ↓ scroll a line, Page Up, Page Down and Space a page, Home and End to
// the ends, Esc and ⇧Tab go back; a click in the code gives them too.

void main() {
  setUpAll(loadFonts);

  group('in the diff', () {
    testWidgets('Tab goes from the list to the diff, then on to the commit '
        'box; ⇧Tab from the list to the bar', (tester) async {
      final (d, _) = await changesApp(tester);
      await pressKey(tester, LogicalKeyboardKey.tab);
      expect(diffHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.tab);
      expect(
        keysAt?.context?.findAncestorWidgetOfExactType<CommitBox>(),
        isNotNull,
        reason: "the diff's panes are no stops of their own",
      );
      // Back: out of the commit box (its checkbox), the diff, the list,
      // then the bar's controls.
      while (keysAt?.context?.findAncestorWidgetOfExactType<CommitBox>() !=
          null) {
        await pressKey(tester, LogicalKeyboardKey.tab, shift: true);
      }
      expect(diffHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.tab, shift: true);
      expect(listHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.tab, shift: true);
      expect(
        keysAt?.context?.findAncestorWidgetOfExactType<FileList>(),
        isNull,
      );
      expect(
        tester.getRect(find.byType(FileList)).top,
        greaterThan(tester.getRect(find.byWidget(keysAt!.context!.widget)).top),
        reason: 'the bar, over the list',
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the picked row is on the accent while the list has the '
        'keys, grey while the diff has them', (tester) async {
      final (d, _) = await changesApp(tester);
      final t = NushiTheme.of(tester.element(find.byType(FileList))).t;
      expect(pickedFill(tester), t.accentSoft);
      expect(diffRinged(tester), isFalse);
      await pressKey(tester, LogicalKeyboardKey.tab);
      expect(pickedFill(tester), isNull, reason: "Tap's grey `selected`");
      expect(diffRinged(tester), isTrue);
      await pressKey(tester, LogicalKeyboardKey.escape);
      expect(listHasKeys, isTrue);
      expect(pickedFill(tester), t.accentSoft);
      expect(diffRinged(tester), isFalse);
      await closeView(tester, d);
    }, variant: onMac);
    testWidgets('↑ ↓ scroll a line, Page Up, Page Down and Space a page, '
        'Home and End to the ends; Esc and ⇧Tab go back', (tester) async {
      final (d, _) = await changesApp(tester);
      await pressKey(tester, LogicalKeyboardKey.tab);
      expect(diffHasKeys, isTrue);
      expect(diffScrolled(tester), 0);
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      final line = diffScrolled(tester);
      expect(line, greaterThan(10));
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      expect(diffScrolled(tester), closeTo(2 * line, 0.01));
      await pressKey(tester, LogicalKeyboardKey.arrowUp);
      expect(diffScrolled(tester), closeTo(line, 0.01));
      await pressKey(tester, LogicalKeyboardKey.pageDown);
      final page = diffScrolled(tester) - line;
      expect(page, greaterThan(10 * line));
      await pressKey(tester, LogicalKeyboardKey.pageUp);
      expect(diffScrolled(tester), closeTo(line, 0.01));
      await pressKey(tester, LogicalKeyboardKey.space);
      expect(diffScrolled(tester), closeTo(line + page, 0.01));
      await pressKey(tester, LogicalKeyboardKey.space, shift: true);
      expect(diffScrolled(tester), closeTo(line, 0.01));
      await pressKey(tester, LogicalKeyboardKey.end);
      final end = diffScrolled(tester);
      expect(end, greaterThan(line + page));
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      expect(diffScrolled(tester), end, reason: 'it stops at the end');
      await pressKey(tester, LogicalKeyboardKey.home);
      expect(diffScrolled(tester), 0);
      // The file stays through all of it.
      expect(shownFile(tester), treePaths[0]);
      expect(diffHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.escape);
      expect(listHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.tab);
      await pressKey(tester, LogicalKeyboardKey.tab, shift: true);
      expect(listHasKeys, isTrue);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('after a click in the code: the same keys, and its own: a '
        'drag selects, ⌘C copies, ⇧↓ is left alone, Esc clears first', (
      tester,
    ) async {
      final copied = clipboardCopies(tester);
      final (d, _) = await changesApp(tester, scope: 'branch');
      await clickAt(tester, inDiffCode(tester));
      expect(keysAt?.debugLabel, isNot('diff'), reason: "a pane's own");
      expect(diffRinged(tester), isTrue);
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      expect(diffScrolled(tester), greaterThan(0));
      await pressKey(tester, LogicalKeyboardKey.home);
      expect(diffScrolled(tester), 0);
      // Text dragged over in the code: "dusk" of the first line.
      await dragCode(tester, from: (0, 15), to: (0, 19));
      await pressKey(tester, LogicalKeyboardKey.arrowDown, shift: true);
      expect(diffScrolled(tester), 0, reason: "⇧↓ is the pane's");
      await press(tester, LogicalKeyboardKey.keyC, cmd: true);
      expect(copied, isNotEmpty);
      expect(copied.last, 'dusk');
      expect(shownFile(tester), treePaths[0]);
      // Esc clears the selection, then goes back to the list.
      await pressKey(tester, LogicalKeyboardKey.escape);
      expect(listHasKeys, isFalse);
      expect(diffRinged(tester), isTrue);
      await pressKey(tester, LogicalKeyboardKey.escape);
      expect(listHasKeys, isTrue);
      await closeView(tester, d);
    }, variant: onMac);
  });

  testWidgets("a related worktree's read-only Changes takes the same keys", (
    tester,
  ) async {
    final base = 'b' * 40;
    final worktree = RelatedWorktree(
      path: '/greenhouse/.claude/worktrees/frost',
      branch: 'frost',
      baseCommit: base,
      lastHead: 'c' * 40,
      callId: 'a',
      state: 'present',
    );
    final fake = FakeDaemon([])
      ..answer = (input) => switch (input) {
        GetRelatedWorktreesRequest() => GetRelatedWorktreesResponse(
          worktrees: [worktree],
        ),
        GetRelatedWorktreeStatsRequest(:final paths) =>
          GetRelatedWorktreeStatsResponse(
            stats: [
              for (final p in paths)
                RelatedWorktreeStats(path: p, files: 4, added: 9),
            ],
          ),
        GetFolderStatusRequest() => GetFolderStatusResponse(
          git: true,
          branch: 'main',
          defaultBase: 'main',
        ),
        ListCommitsRequest() => ListCommitsResponse(
          commits: [Commit(hash: 'c' * 40, short: 'ccccccc', subject: 'Frost')],
        ),
        GetDiffRequest(:final folder) => GetDiffResponse(
          files: [
            if (folder.endsWith('frost'))
              for (final p in [...treePaths]..sort()) changedFile(p)
            else
              changedFile('greenhouse.md'),
          ],
        ),
        _ => null,
      };
    final daemon = await fake.connect(tester);
    final chat = ChatState('c', '/greenhouse')..scope = 'uncommitted';
    chat.related
      ..client = daemon.client
      ..take([worktree]);
    addTearDown(() => chat.scope = null);
    Widget view() => themed(ChangesView(chat: chat, daemon: daemon));
    await tester.pumpWidget(view());
    await tester.pumpAndSettle();
    expect(listHasKeys, isTrue);
    // The worktree, read on a click.
    await tester.tap(find.byType(MenuField));
    await tester.pumpAndSettle();
    await tester.tap(find.text('frost').last);
    await tester.pumpAndSettle();
    expect(find.byType(CommitBox), findsNothing, reason: 'read only');
    // The tab shown again: the list has the keys, and they work as in the
    // chat's own folder.
    await tester.pumpWidget(const SizedBox());
    await tester.pumpWidget(view());
    await tester.pumpAndSettle();
    expect(listHasKeys, isTrue);
    expect(shownFile(tester), treePaths[0]);
    await pressKey(tester, LogicalKeyboardKey.arrowDown);
    await pressKey(tester, LogicalKeyboardKey.arrowDown);
    expect(shownFile(tester), treePaths[2]);
    await pressKey(tester, LogicalKeyboardKey.end);
    expect(shownFile(tester), treePaths[3]);
    await pressKey(tester, LogicalKeyboardKey.space);
    expect(fake.calls.whereType<StageFilesRequest>(), isEmpty);
    await pressKey(tester, LogicalKeyboardKey.tab);
    expect(diffHasKeys, isTrue);
    await pressKey(tester, LogicalKeyboardKey.pageDown);
    expect(diffScrolled(tester), greaterThan(0));
    await pressKey(tester, LogicalKeyboardKey.tab, shift: true);
    expect(listHasKeys, isTrue);
    await tester.pumpWidget(const SizedBox());
    daemon.dispose();
  });

  for (final width in [1700.0, 720.0]) {
    renderTest('the list, then the diff, with the keys, ${width.toInt()} '
        'wide', (tester) async {
      for (final brightness in renderThemes) {
        final (d, _) = await changesApp(
          tester,
          size: Size(width, 760),
          brightness: brightness,
        );
        final theme = brightness.name;
        await pressKey(tester, LogicalKeyboardKey.arrowDown);
        expect(listHasKeys, isTrue);
        await render(
          tester,
          find.byType(NushiApp),
          'changes_keys_list_${width.toInt()}_$theme',
        );
        await pressKey(tester, LogicalKeyboardKey.tab);
        await pressKey(tester, LogicalKeyboardKey.pageDown);
        expect(diffHasKeys, isTrue);
        await render(
          tester,
          find.byType(NushiApp),
          'changes_keys_diff_${width.toInt()}_$theme',
        );
        await closeView(tester, d);
      }
    }, variant: onMac);
  }
}
