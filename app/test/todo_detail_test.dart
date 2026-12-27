import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:markdown_view/markdown_view.dart' show FileLink;
import 'package:nushi/assistant/todo_page_parts.dart' show TodoFoldHeading;
import 'package:nushi/assistant/todo_words.dart' show validNote;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/comment_box.dart' show commentDraft;

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart';
import 'todo_fixture_app.dart';

// A To do item opened in place: its summary on the row; its detail with
// the due date, a chat's quote, its notes and their links, Chat about
// this; its notes edited and saved, a save refused because they changed
// meanwhile, the item gone while its box is open; and why Edit or Chat
// about this can't act.

const _stall = 'Renew the market stall permit';
const _coupons = 'Fix the coupon rounding on the bakery site';
const _rye = 'Order 20 kg of rye flour';

/// The fake with [stallFile] in the assistant's home and nothing else.
FakeDaemon _fake() => todoFake()
  ..on(
    (input) => switch (input) {
      FindChatFilesRequest(:final paths) => FindChatFilesResponse(
        found: paths.where((p) => p == stallFile),
      ),
      _ => null,
    },
  );

/// Opens the detail of the row of [text].
Future<void> _open(WidgetTester tester, String text) async {
  await tester.tap(onTodoPage(find.text(text)));
  await tester.pumpAndSettle();
}

/// The button [label] in the row of [text].
Button _button(WidgetTester tester, String text, String label) =>
    tester.widget<Button>(inTodoRow(text, find.widgetWithText(Button, label)));

Future<void> _edit(WidgetTester tester, String text) async {
  await tester.tap(inTodoRow(text, find.widgetWithText(Button, 'Edit')));
  await tester.pumpAndSettle();
}

Finder _box(String text) => inTodoRow(text, find.byType(TextField));

/// The decorations [piece] is drawn with in the row of [text]'s rich
/// texts, each span's style merged over its parents'.
Set<TextDecoration?> _decorations(
  WidgetTester tester,
  String text,
  String piece,
) {
  final found = <TextDecoration?>{};
  void walk(InlineSpan span, TextStyle inherited) {
    final style = inherited.merge(span.style);
    if (span is TextSpan) {
      if (span.text?.contains(piece) ?? false) found.add(style.decoration);
      for (final child in span.children ?? const <InlineSpan>[]) {
        walk(child, style);
      }
    }
  }

  for (final r in tester.widgetList<RichText>(
    inTodoRow(text, find.byType(RichText)),
  )) {
    walk(r.text, const TextStyle());
  }
  return found;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a row shows its summary; its detail: the due date, the '
      'notes with a link to a file in the home, Chat about this', (
    tester,
  ) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    expect(inTodoRow(_stall, find.text(stallSummary)), findsOne);
    // No summary, no second line.
    expect(
      inTodoRow(_rye, find.textContaining('rye')).evaluate(),
      hasLength(1),
    );
    await _open(tester, _stall);
    expect(inTodoRow(_stall, find.text('Due Mon 26 Oct')), findsOne);
    expect(inTodoRow(_stall, find.text('Notes')), findsOne);
    expect(inTodoRow(_stall, find.textContaining('rang the office')), findsOne);
    // The file there links; the one not there, and nothing outside the
    // home, is asked or linked.
    final asks = fake.calls.whereType<FindChatFilesRequest>().toList();
    expect(asks.last.chatId, assistantChatId);
    expect(asks.last.paths.toSet(), {stallFile, 'notes/permit-2025.md'});
    expect(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'stall-permit.md')),
      findsOne,
    );
    expect(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'permit-2025.md')),
      findsNothing,
    );
    await tester.tap(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'stall-permit.md')),
    );
    await tester.pumpAndSettle();
    expect(d.assistantChat!.files.shown.value?.path, stallFile);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('in the notes, the path of the file in the home is '
      'underlined at rest and the path of none is plain', (tester) async {
    final d = await openTodo(tester, fake: _fake());
    await _open(tester, _stall);
    expect(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'stall-permit.md')),
      findsOne,
    );
    expect(_decorations(tester, _stall, 'stall-permit.md'), {
      TextDecoration.underline,
    });
    final missing = _decorations(tester, _stall, 'permit-2025.md');
    expect(missing, isNotEmpty);
    expect(missing, isNot(contains(TextDecoration.underline)));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a chat-added item shows its quote under From the chat, '
      'read only, and no notes yet; Chat about this opens its focus chat', (
    tester,
  ) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _coupons);
    expect(inTodoRow(_coupons, find.text('From the chat')), findsWidgets);
    expect(inTodoRow(_coupons, find.text(couponsQuote)), findsWidgets);
    expect(inTodoRow(_coupons, find.text('No notes yet.')), findsOne);
    expect(inTodoRow(_coupons, find.text('bakery-site')), findsOne);
    await tester.tap(
      inTodoRow(_coupons, find.widgetWithText(Button, 'Chat about this')),
    );
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Edit opens the notes in a box, Edit staying put and off; '
      'Save sends them with the version listed; Cancel and an emptied '
      'Save', (tester) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _stall);
    final at = tester.getTopLeft(
      inTodoRow(_stall, find.widgetWithText(Button, 'Edit')),
    );
    await _edit(tester, _stall);
    expect(_button(tester, _stall, 'Edit').onPressed, isNull);
    expect(_button(tester, _stall, 'Edit').tooltip, 'Editing below.');
    expect(
      tester.getTopLeft(inTodoRow(_stall, find.widgetWithText(Button, 'Edit'))),
      at,
    );
    expect(find.widgetWithText(TextField, stallBody), findsOne);
    // Typing in the box never reaches the rows' keys.
    await tester.enterText(_box(_stall), 'Bring the receipt.');
    await tester.sendKeyEvent(LogicalKeyboardKey.space);
    await tester.pump();
    expect(fake.todoChanges, isEmpty);
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
    final save = fake.todoChanges.single;
    expect(
      (save.op, save.value, save.bodyVersion),
      (
        'body',
        'Bring the receipt.',
        'sha256:todo/2026-10-12-renew-the-market-stall.md',
      ),
    );
    expect(_box(_stall), findsNothing);
    expect(inTodoRow(_stall, find.text('Bring the receipt.')), findsWidgets);

    // Cancel keeps the notes as they are.
    await _edit(tester, _stall);
    await tester.enterText(_box(_stall), 'Not this.');
    await tester.tap(find.widgetWithText(Button, 'Cancel'));
    await tester.pumpAndSettle();
    expect(_box(_stall), findsNothing);
    expect(fake.todoChanges, hasLength(1));

    // Emptied, it saves as no notes.
    await _edit(tester, _stall);
    await tester.enterText(_box(_stall), '');
    await tester.pump();
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.value, '');
    expect(inTodoRow(_stall, find.text('No notes yet.')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a conflict flags the overwrite and keeps both versions', (
    tester,
  ) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _stall);
    await _edit(tester, _stall);
    await tester.enterText(_box(_stall), 'Mine.');
    // The agent writes the notes while the box is open.
    final e = fake.todoEntries.firstWhere((e) => e.text == _stall);
    fake.setTodoBody(e, 'Theirs, from the agent.');
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, 'Mine.'), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, 'Mine.'), findsOne);
    expect(inTodoRow(_stall, find.text('Changed meanwhile')), findsOne);
    expect(
      inTodoRow(_stall, find.text('Theirs, from the agent.')),
      findsWidgets,
    );
    final warning = inTodoRow(_stall, find.textContaining('Notes changed.'));
    expect(
      tester.getBottomLeft(warning).dy,
      lessThan(tester.getTopLeft(_box(_stall)).dy),
    );
    expect(inTodoRow(_stall, find.text('Save')), findsNothing);
    final overwrite = _button(tester, _stall, 'Overwrite notes');
    expect(overwrite.kind, ButtonKind.destructive);
    final first = fake.todoChanges.single.bodyVersion;
    await tester.tap(find.widgetWithText(Button, 'Overwrite notes'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges, hasLength(2));
    expect(first, 'sha256:todo/2026-10-12-renew-the-market-stall.md');
    expect(
      fake.todoChanges.last.bodyVersion,
      'sha256:todo/2026-10-12-renew-the-market-stall.md-1',
    );
    expect(_box(_stall), findsNothing);
    expect(e.body, 'Mine.');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the draft outlives another row’s click and the page left; '
      'Esc in the box cancels it', (tester) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _rye);
    expect(inTodoRow(_rye, find.text('No notes yet.')), findsOne);
    await _edit(tester, _rye);
    await tester.enterText(_box(_rye), 'Two sacks from the mill.');
    await _open(tester, _stall);
    expect(_box(_rye), findsNothing);
    await _open(tester, _rye);
    expect(
      find.widgetWithText(TextField, 'Two sacks from the mill.'),
      findsOne,
    );
    // The page left and back: the box opens again with it.
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    d.go(todoPlace);
    await tester.pumpAndSettle();
    await _open(tester, _rye);
    expect(
      find.widgetWithText(TextField, 'Two sacks from the mill.'),
      findsOne,
    );
    await tester.showKeyboard(_box(_rye));
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(_box(_rye), findsNothing);
    expect(commentDraft('todo-body:$_rye'), isEmpty);
    expect(fake.todoChanges, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  /// Leaves the To do page for Today and comes back.
  Future<void> leaveAndBack(WidgetTester tester, Daemon d) async {
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    d.go(todoPlace);
    await tester.pumpAndSettle();
  }

  testWidgets('the draft of an item with no notes outlives a due date in its '
      'line, its title edited, and a note made for it', (tester) async {
    const flour = 'Order 25 kg of rye flour';
    const draft = 'Two sacks from the mill.';
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _rye);
    await _edit(tester, _rye);
    await tester.enterText(_box(_rye), draft);
    // The daemon writes a due date into the line.
    final e = fake.todoEntries.firstWhere((e) => e.text == _rye)
      ..line = '- [ ] $_rye (due 2026-11-03)';
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    await leaveAndBack(tester, d);
    await _open(tester, _rye);
    expect(find.widgetWithText(TextField, draft), findsOne);

    // Its title edited while its box is open, the daemon tidying it.
    await tester.tap(inTodoRow(_rye, find.byType(IconTap)));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Edit title'));
    await tester.pumpAndSettle();
    await tester.enterText(
      inTodoRow(_rye, find.byType(EditableText)).first,
      flour.replaceFirst('kg ', 'kg  '),
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, draft), findsOne);
    await tester.enterText(_box(flour), '$draft Ask Theo.');
    await leaveAndBack(tester, d);
    await _open(tester, flour);
    expect(find.widgetWithText(TextField, '$draft Ask Theo.'), findsOne);
    expect(commentDraft('todo-body:$_rye'), isEmpty);

    // Chat about this makes its note.
    await tester.tap(
      inTodoRow(flour, find.widgetWithText(Button, 'Chat about this')),
    );
    await tester.pumpAndSettle();
    expect(e.note, isNotEmpty);
    await leaveAndBack(tester, d);
    await _open(tester, flour);
    expect(find.widgetWithText(TextField, '$draft Ask Theo.'), findsOne);

    // Saved over notes written since only once they're shown, by Edit too.
    fake.setTodoBody(e, 'Theirs, from the agent.');
    await leaveAndBack(tester, d);
    await tester.tap(todoTick(flour));
    await tester.pumpAndSettle();
    await _open(tester, flour);
    expect(_box(flour), findsNothing);
    await tester.tap(inTodoRow(flour, find.widgetWithText(Button, 'Undo')));
    await tester.pumpAndSettle();
    await _edit(tester, flour);
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
    expect(inTodoRow(flour, find.text('Changed meanwhile')), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Overwrite notes'));
    await tester.pumpAndSettle();
    expect(_box(flour), findsNothing);
    expect(
      fake.todoEntries.firstWhere((e) => e.text == flour).body,
      '$draft Ask Theo.',
    );
    expect(commentDraft('todo-body:$flour'), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a draft opened again after the page was left saves against '
      'the notes it was written on: changed since, it is refused', (
    tester,
  ) async {
    const note = 'todo/2026-10-12-renew-the-market-stall.md';
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _stall);
    await _edit(tester, _stall);
    await tester.enterText(_box(_stall), 'Mine.');
    expect(commentDraft('version:todo-body:$note'), 'sha256:$note');
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    // The focus chat writes the notes while the page is away.
    final e = fake.todoEntries.firstWhere((e) => e.text == _stall);
    fake.setTodoBody(e, 'Result 2026-10-12: renewed online.');
    d.go(todoPlace);
    await tester.pumpAndSettle();
    await _open(tester, _stall);
    expect(find.widgetWithText(TextField, 'Mine.'), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.bodyVersion, 'sha256:$note');
    expect(e.body, 'Result 2026-10-12: renewed online.');
    expect(inTodoRow(_stall, find.text('Changed meanwhile')), findsOne);
    // Leaving a conflict mustn't turn the next plain Save into an overwrite.
    await leaveAndBack(tester, d);
    await _open(tester, _stall);
    expect(inTodoRow(_stall, find.text('Save')), findsOne);
    await tester.showKeyboard(_box(_stall));
    await press(tester, LogicalKeyboardKey.enter, cmd: true);
    expect(fake.todoChanges.last.bodyVersion, 'sha256:$note');
    expect(e.body, 'Result 2026-10-12: renewed online.');
    expect(inTodoRow(_stall, find.text('Overwrite notes')), findsOne);
    await tester.showKeyboard(_box(_stall));
    await press(tester, LogicalKeyboardKey.enter, cmd: true);
    expect(fake.todoChanges.last.bodyVersion, 'sha256:$note-1');
    expect(e.body, 'Mine.');
    expect(commentDraft('version:todo-body:$note'), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an item gone while its box is open stays, says so, and '
      'keeps the text with Save off', (tester) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _rye);
    await _edit(tester, _rye);
    await tester.enterText(_box(_rye), 'Two sacks.');
    fake.todoEntries.removeWhere((e) => e.text == _rye);
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(inTodoRow(_rye, find.text('No longer on the list.')), findsOne);
    expect(find.widgetWithText(TextField, 'Two sacks.'), findsOne);
    final save = _button(tester, _rye, 'Save');
    expect(save.onPressed, isNull);
    expect(save.tooltip, todoGone);
    // Cancelled, the row goes.
    await tester.tap(find.widgetWithText(Button, 'Cancel'));
    await tester.pumpAndSettle();
    expect(find.text(_rye), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('why Edit and Chat about this are off: changed here, done, '
      'too long, notes outside todo/', (tester) async {
    final fake = _fake();
    final long = fake.todoEntries.firstWhere((e) => e.text == _rye)
      ..note = 'todo/2026-10-20-rye.md'
      ..bodyVersion = 'sha256:rye'
      ..bodyLong = true;
    fake.todoEntries
            .firstWhere((e) => e.text == 'Draft the spring menu card')
            .note =
        'todo/plans/spring-menu.md';
    final d = await openTodo(tester, fake: fake);
    expect(long.bodyLong, isTrue);

    await _open(tester, _rye);
    expect(inTodoRow(_rye, find.text('Too long to show here.')), findsOne);
    expect(
      _button(tester, _rye, 'Edit').tooltip,
      'Too long to edit here. Open it in Files.',
    );

    const menu = 'Draft the spring menu card';
    await _open(tester, menu);
    expect(inTodoRow(menu, find.text('todo/plans/spring-menu.md')), findsOne);
    for (final b in ['Edit', 'Chat about this']) {
      expect(_button(tester, menu, b).onPressed, isNull);
      expect(_button(tester, menu, b).tooltip, notesOutside);
    }

    // Ticked here: its Undo first.
    await _open(tester, _stall);
    await tester.tap(todoTick(_stall));
    await tester.pumpAndSettle();
    for (final b in ['Edit', 'Chat about this']) {
      expect(
        _button(tester, _stall, b).tooltip,
        'Changed here. Undo it first.',
      );
    }

    // Done: its notes are in Files.
    await tester.tap(
      find.descendant(
        of: find.byType(TodoFoldHeading),
        matching: find.text('Done'),
      ),
    );
    await tester.pumpAndSettle();
    const egg = 'Change the egg supplier';
    await _open(tester, egg);
    expect(
      _button(tester, egg, 'Edit').tooltip,
      'Done. Untick it to edit its notes.',
    );
    await closeView(tester, d);
  }, variant: onMac);

  test('the note names read are the daemon’s: one .md file directly in '
      'todo/, no dot file', () {
    const names = {
      'todo/a.md': true,
      'todo/2026-12-15-rake.md': true,
      'todo/.a.md': false,
      'todo/a/b.md': false,
      'notes/a.md': false,
      'todo/a.txt': false,
      'todo/': false,
      r'todo/a\b.md': false,
      'to self': false,
    };
    for (final MapEntry(key: name, value: want) in names.entries) {
      expect(validNote(name), want, reason: name);
    }
  });
}

const todoGone = 'This item is gone from the list. Copy your notes first.';
const notesOutside =
    "These notes aren't a .md file directly in todo/. Open them in Files.";
