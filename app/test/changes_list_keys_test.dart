import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/commit_box.dart';
import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/changes/file_tree.dart';
import 'package:nushi/changes/review_cards.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'changes_keys_fixture.dart';
import 'diff_select.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The keys of the Changes tab's file list: it has them as the tab opens,
// ↑ ↓ go through its rows, Home End pick files as a click does (a held
// arrow's diff only where it rests), Space ticks one; the view's text
// boxes keep their own. Its folders' keys: changes_tree_keys_test.dart.

void main() {
  setUpAll(loadFonts);

  group('the keys go to the file list', () {
    testWidgets('as Changes opens by its tab, its key and back from the '
        'chat', (tester) async {
      final (d, _) = await changesApp(tester);
      final chat = d.chats['c']!;
      expect(listHasKeys, isTrue, reason: 'opened as the app started');
      // By its tab in the header.
      chat.tab.value = ChatTab.chat;
      await tester.pumpAndSettle();
      expect(listHasKeys, isFalse);
      await tester.tap(find.text('Changes').first);
      await tester.pumpAndSettle();
      expect(listHasKeys, isTrue, reason: 'by its tab');
      // By its key, from the chat's box.
      chat.tab.value = ChatTab.chat;
      await tester.pumpAndSettle();
      await press(tester, LogicalKeyboardKey.digit2, ctrl: true, cmd: true);
      expect(chat.tab.value, ChatTab.changes);
      expect(listHasKeys, isTrue, reason: 'by its key');
      // Back from the chat, after a click in the diff took them.
      await clickAt(tester, inDiffCode(tester));
      expect(listHasKeys, isFalse);
      await press(tester, LogicalKeyboardKey.digit1, ctrl: true, cmd: true);
      expect(chat.tab.value, ChatTab.chat);
      await press(tester, LogicalKeyboardKey.digit2, ctrl: true, cmd: true);
      expect(listHasKeys, isTrue, reason: 'back from the chat');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('but not from a dialog over it', (tester) async {
      final (d, _) = await changesApp(tester);
      final chat = d.chats['c']!..tab.value = ChatTab.chat;
      await tester.pumpAndSettle();
      final asked = confirm(
        tester.element(find.text('Changes').first),
        'Leave?',
        'A question over the window.',
        'Leave',
      );
      await tester.pumpAndSettle();
      final inDialog = keysAt;
      chat.tab.value = ChatTab.changes;
      await tester.pumpAndSettle();
      expect(keysAt, inDialog, reason: 'the dialog keeps the keys');
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(await asked, isFalse);
      await closeView(tester, d);
    }, variant: onMac);
  });

  group('in the file list', () {
    testWidgets('↑ ↓ go to the row before and after in the order shown, '
        "a folder's leaving the diff, stopping at the ends; Home and End "
        'the first and last file', (tester) async {
      final (d, _) = await changesApp(tester);
      expect(shownFile(tester), treePaths[0]);
      expect(pickedRow(tester), 'raised.go');
      for (final (key, row, path) in [
        (LogicalKeyboardKey.arrowDown, 'sunken.go', treePaths[1]),
        (LogicalKeyboardKey.arrowDown, 'timer.go', treePaths[2]),
        (LogicalKeyboardKey.arrowDown, 'README.md', treePaths[3]),
        (LogicalKeyboardKey.arrowDown, 'README.md', treePaths[3]), // the end
        (LogicalKeyboardKey.arrowUp, 'timer.go', treePaths[2]),
        (LogicalKeyboardKey.home, 'raised.go', treePaths[0]),
        (LogicalKeyboardKey.arrowUp, 'beds', treePaths[0]), // a folder's row
        (LogicalKeyboardKey.arrowUp, 'garden', treePaths[0]),
        (LogicalKeyboardKey.arrowUp, 'garden', treePaths[0]), // the top
        (LogicalKeyboardKey.arrowDown, 'beds', treePaths[0]),
        (LogicalKeyboardKey.arrowDown, 'raised.go', treePaths[0]),
        (LogicalKeyboardKey.end, 'README.md', treePaths[3]),
      ]) {
        await pressKey(tester, key);
        expect(shownFile(tester), path, reason: '$key');
        expect(pickedRow(tester), row, reason: '$key');
        expect(listHasKeys, isTrue, reason: '$key keeps the keys in the list');
      }
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a flat list goes in its own order', (tester) async {
      changesFlat.value = true;
      addTearDown(() => changesFlat.value = false);
      final (d, _) = await changesApp(tester);
      final flat = [...treePaths]..sort();
      expect(shownFile(tester), flat[0]);
      for (final path in flat.skip(1)) {
        await pressKey(tester, LogicalKeyboardKey.arrowDown);
        expect(shownFile(tester), path);
      }
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the picked file stays in view in a long list', (tester) async {
      final files = [
        for (var i = 0; i < 300; i++)
          changedFile('seeds/packet_${'$i'.padLeft(3, '0')}.txt', lines: 4),
      ];
      final (d, _) = await changesApp(
        tester,
        files: files,
        size: const Size(1700, 600),
      );
      final list = tester.getRect(find.byType(FileList));
      Rect row(String name) =>
          tester.getRect(find.textContaining(name, findRichText: true).first);
      await pressKey(tester, LogicalKeyboardKey.end);
      expect(shownFile(tester), files.last.path);
      expect(list.contains(row('packet_299').center), isTrue);
      for (var i = 0; i < 40; i++) {
        await pressKey(tester, LogicalKeyboardKey.arrowUp);
      }
      expect(shownFile(tester), files[259].path);
      expect(list.contains(row('packet_259').center), isTrue);
      await pressKey(tester, LogicalKeyboardKey.home);
      expect(list.contains(row('packet_000').center), isTrue);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('an arrow held across 300 files shows one diff, where it '
        'rests', (tester) async {
      final files = [
        for (var i = 0; i < 300; i++)
          changedFile('seeds/packet_${'$i'.padLeft(3, '0')}.txt', lines: 40),
      ];
      final (d, _) = await changesApp(tester, files: files);
      final shown = <String>{shownFile(tester)};
      final boxes = <State>{tester.state(find.byType(DiffBox))};
      void look() {
        shown.add(shownFile(tester));
        boxes.add(tester.state(find.byType(DiffBox)));
      }

      // The press: its file's diff at once, as a click.
      await tester.sendKeyDownEvent(LogicalKeyboardKey.arrowDown);
      await tester.pump();
      look();
      expect(shownFile(tester), files[1].path);
      // Held: the pick runs on, the diff waits.
      for (var i = 0; i < 298; i++) {
        await tester.sendKeyRepeatEvent(LogicalKeyboardKey.arrowDown);
        await tester.pump(const Duration(milliseconds: 30));
        look();
      }
      await tester.pump(); // the list scrolled to the last pick
      expect(pickedRow(tester), 'packet_299.txt');
      expect(shownFile(tester), files[1].path, reason: 'no diff on the way');
      // Let go: the diff of the file it rests on.
      await tester.sendKeyUpEvent(LogicalKeyboardKey.arrowDown);
      await tester.pumpAndSettle();
      look();
      expect(shownFile(tester), files.last.path);
      expect(shown, {files[0].path, files[1].path, files.last.path});
      expect(boxes, hasLength(3), reason: 'a diff made for each shown only');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a held arrow whose key up never comes shows its diff once '
        'it rests', (tester) async {
      final (d, _) = await changesApp(tester);
      await tester.sendKeyDownEvent(LogicalKeyboardKey.arrowDown);
      await tester.sendKeyRepeatEvent(LogicalKeyboardKey.arrowDown);
      await tester.pump();
      expect(pickedRow(tester), 'timer.go');
      expect(shownFile(tester), treePaths[1]);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle();
      expect(shownFile(tester), treePaths[2]);
      await tester.sendKeyUpEvent(LogicalKeyboardKey.arrowDown);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Space ticks the picked file in Uncommitted; nothing in '
        'Branch', (tester) async {
      final (d, fake) = await changesApp(tester);
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      await pressKey(tester, LogicalKeyboardKey.space);
      final staged = fake.calls.whereType<StageFilesRequest>().single;
      expect(staged.paths, [treePaths[1]]);
      expect(staged.staged, isTrue);
      expect(listHasKeys, isTrue);
      d.chats['c']!.scope = 'branch';
      await tester.pumpAndSettle();
      expect(listHasKeys, isTrue);
      await pressKey(tester, LogicalKeyboardKey.space);
      expect(fake.calls.whereType<StageFilesRequest>(), hasLength(1));
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the picked row is on the accent while the list has the '
        'keys, grey once a click in the diff takes them', (tester) async {
      final (d, _) = await changesApp(tester);
      final t = NushiTheme.of(tester.element(find.byType(FileList))).t;
      expect(pickedFill(tester), t.accentSoft);
      await clickAt(tester, inDiffCode(tester));
      expect(listHasKeys, isFalse);
      expect(pickedFill(tester), isNull, reason: "Tap's grey `selected`");
      await tester.tap(find.textContaining('raised.go', findRichText: true));
      await tester.pumpAndSettle();
      expect(listHasKeys, isTrue, reason: 'a click on a row');
      expect(pickedFill(tester), t.accentSoft);
      await closeView(tester, d);
    }, variant: onMac);
  });

  group('text boxes keep their keys', () {
    testWidgets("the commit box's ↑ ↓ and typing", (tester) async {
      final (d, _) = await changesApp(tester);
      final field = find.descendant(
        of: find.byType(CommitBox),
        matching: find.byType(EditableText),
      );
      await tester.tap(field);
      await tester.pumpAndSettle();
      await tester.enterText(field, 'Water at dusk\n\nThe beds dry less.');
      await pressKey(tester, LogicalKeyboardKey.arrowUp);
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      await pressKey(tester, LogicalKeyboardKey.home);
      expect(shownFile(tester), treePaths[0]);
      expect(listHasKeys, isFalse);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("a review comment's box", (tester) async {
      final (d, _) = await changesApp(tester, scope: 'branch');
      await dragGutter(tester, 2, 2);
      final field = find.descendant(
        of: find.byType(ReviewCommentBox),
        matching: find.byType(EditableText),
      );
      expect(field, findsOne);
      expect(diffHasKeys || listHasKeys, isFalse, reason: 'the box takes them');
      await tester.enterText(field, 'Water the far bed too.');
      final at = diffScrolled(tester);
      for (final key in [
        LogicalKeyboardKey.arrowDown,
        LogicalKeyboardKey.arrowUp,
        LogicalKeyboardKey.pageDown,
        LogicalKeyboardKey.end,
        LogicalKeyboardKey.space,
      ]) {
        await pressKey(tester, key);
      }
      expect(shownFile(tester), treePaths[0]);
      expect(diffScrolled(tester), at);
      expect(diffRinged(tester), isFalse, reason: 'the box has the keys');
      expect(
        keysAt?.context?.findAncestorWidgetOfExactType<ReviewCommentBox>(),
        isNotNull,
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("the find bar's ↑ ↓, and the bar open as Changes opens", (
      tester,
    ) async {
      final (d, _) = await changesApp(tester);
      final chat = d.chats['c']!;
      await press(tester, LogicalKeyboardKey.keyF, cmd: true);
      final field = find.descendant(
        of: find.byType(FindBar),
        matching: find.byType(EditableText),
      );
      expect(
        keysAt?.context?.findAncestorWidgetOfExactType<FindBar>(),
        isNotNull,
      );
      await tester.enterText(field, 'bed');
      await tester.pumpAndSettle();
      await pressKey(tester, LogicalKeyboardKey.arrowDown);
      await pressKey(tester, LogicalKeyboardKey.arrowUp);
      expect(shownFile(tester), treePaths[0]);
      expect(
        keysAt?.context?.findAncestorWidgetOfExactType<FindBar>(),
        isNotNull,
      );
      // Away and back, the find still open: nothing holds the keys as
      // the tab opens, so the list takes them.
      chat.tab.value = ChatTab.chat;
      await tester.pumpAndSettle();
      chat.tab.value = ChatTab.changes;
      await tester.pumpAndSettle();
      expect(find.byType(FindBar), findsOne);
      expect(listHasKeys, isTrue);
      await closeView(tester, d);
    }, variant: onMac);
  });
}
