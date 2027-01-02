import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/desktop_drafts.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Agent;
import 'package:nushi/motion/motion.dart';

import 'draft_composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('from one draft to another, to another view and back within '
      'the save’s wait, each keeps its words and selection', (tester) async {
    final data = tempDir('dc');
    final drafts = DesktopDrafts(data.path);
    addTearDown(drafts.close);
    final a = drafts.create();
    final b = drafts.create();
    final pane = await draftPane(tester);

    await pane.show(a);
    await tester.enterText(draftField, 'Proof the rye overnight');
    const picked = TextSelection(baseOffset: 13, extentOffset: 10);
    a.draft.text.selection = picked;
    await tester.pump(Waits.save ~/ 5);

    await pane.show(b);
    expect(draftEditable(tester).widget.controller, same(b.draft.text));
    expect(b.draft.text.text, isEmpty);
    expect(draftFocused(tester), isTrue);
    await tester.enterText(draftField, 'Order more flour');
    await tester.pump(Waits.save ~/ 5);

    await pane.leave();
    expect(draftField, findsNothing);
    await tester.pump(Waits.save ~/ 5);

    await pane.show(a);
    expect(data.listSync(), isEmpty); // Neither draft has autosaved yet.
    expect(draftEditable(tester).widget.controller, same(a.draft.text));
    expect(a.draft.text.text, 'Proof the rye overnight');
    expect(a.draft.text.selection, picked);
    expect(draftFocused(tester), isTrue);

    await tester.pump(Waits.save);
    expect(drafts.failed.value, isEmpty);
    expect(
      {
        for (final d in LocalDrafts(data.path).load().drafts)
          d.id: d.draft.text.text,
      },
      {a.id: 'Proof the rye overnight', b.id: 'Order more flour'},
    );
    expect(a.draft.text.selection, picked);
  }, variant: macAndLinux);

  testWidgets('shown with nothing focused, a draft is ready to type in, '
      'and so is the next one and the first again', (tester) async {
    final create = unsavedDrafts();
    final a = create();
    final b = create();
    final pane = await draftPane(tester);
    for (final local in [a, b, a]) {
      await pane.show(local, ask: false);
      expect(draftFocused(tester), isTrue);
      expect(tester.testTextInput.hasAnyClients, isTrue);
    }
    await pane.leave();
    await pane.show(a, ask: false);
    expect(draftFocused(tester), isTrue);
  }, variant: macAndLinux);

  testWidgets('it takes the focus as it’s opened, never later', (tester) async {
    final create = unsavedDrafts();
    final a = create();
    final b = create();
    final pane = await draftPane(tester);
    await tester.tap(find.byKey(besideField));
    await pane.show(a);
    expect(draftFocused(tester), isTrue);

    // Draft updates and resizing must leave focus in the other field.
    await tester.tap(find.byKey(besideField));
    await tester.pump();
    expect(besideFocused(tester), isTrue);
    a
      ..agent.value = 'codex'
      ..folder.value = '/projects/bakery'
      ..worktree.value = true
      ..draft.text.text = 'Proof the rye'
      ..draft.files.value = [
        const AttachedFile(name: 'rye.pdf', size: 4096, path: '/b/rye.pdf'),
      ];
    agentList.value = {'codex': Agent(name: 'codex', title: 'Codex')};
    viewport(tester, const Size(500, 700));
    await tester.pump(Waits.save);
    await tester.pumpAndSettle();
    expect(besideFocused(tester), isTrue);

    a.draft.askFocus(); // Reopen the visible draft.
    await tester.pump();
    expect(draftFocused(tester), isTrue);

    // A hidden draft must wait until it opens to take focus.
    await pane.leave();
    expect(a.draft.focusBox, isNull);
    expect(a.draft.text.rowAbove, isNull);
    await tester.tap(find.byKey(besideField));
    b.draft.askFocus();
    await tester.pump(Waits.save);
    await tester.pumpAndSettle();
    expect(besideFocused(tester), isTrue);
    await pane.show(b);
    expect(draftFocused(tester), isTrue);
  }, variant: onMac);

  testWidgets('every Enter starts a line, in a code box too, and ! is '
      'plain text', (tester) async {
    final a = unsavedDrafts()();
    final text = a.draft.text;
    final pane = await draftPane(tester);
    await pane.show(a);
    Future<void> enter(String typed, {bool cmd = false}) async {
      text.value = TextEditingValue(
        text: typed,
        selection: TextSelection.collapsed(offset: typed.length),
      );
      await tester.pump();
      await press(tester, LogicalKeyboardKey.enter, cmd: cmd, settle: false);
    }

    await enter('Proof the rye');
    expect(text.text, 'Proof the rye\n');
    await enter('Proof the rye', cmd: true);
    expect(text.text, 'Proof the rye\n');
    await enter('1. Flour');
    expect(text.text, '1. Flour\n2. ');
    await enter('!ls');
    expect(text.text, '!ls\n');
    expect(text.commandMode, isFalse);

    await enter('```py');
    expect(text.text, '```py\n\n```');
    expect(text.boxes, hasLength(1));
    text.value = const TextEditingValue(
      text: '```py\n  knead()\n```',
      selection: TextSelection.collapsed(offset: 15),
    );
    await tester.pump();
    await press(tester, LogicalKeyboardKey.enter, settle: false);
    expect(text.text, '```py\n  knead()\n  \n```');
  }, variant: macAndLinux);

  testWidgets('Enter is the input method’s while it composes', (tester) async {
    final a = unsavedDrafts()();
    final pane = await draftPane(tester);
    await pane.show(a);
    const composing = TextEditingValue(
      text: 'にほん',
      selection: TextSelection.collapsed(offset: 3),
      composing: TextRange(start: 0, end: 3),
    );
    a.draft.text.value = composing;
    await tester.pump();
    final handled =
        await KeyEventSimulator.simulateKeyDownEvent(LogicalKeyboardKey.enter) |
        await KeyEventSimulator.simulateKeyUpEvent(LogicalKeyboardKey.enter);
    await tester.pump();
    expect(handled, isFalse);
    expect(a.draft.text.value, composing);
    a.draft.text.clearComposing();
  }, variant: macAndLinux);
}
