import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;

import 'fake_daemon.dart';
import 'harness.dart';
import 'shown_source.dart' show menuItem, menuItemOn;
import 'todo_fixture_app.dart';

// The To do page's rows: a tick, Someday and a removal stay in place
// with an Undo until the page is left; a refusal shows the list
// again; another's change waits for the pointer to leave the rows. And
// the words each date and origin takes.

/// The texts of the rows shown, top to bottom.
List<String> _rowTexts(WidgetTester tester) => [
  for (final e in find.byType(TodoRowView).hitTestable().evaluate())
    (e.widget as TodoRowView).row.entry.text,
];

/// Picks [path] from the ⋯ of the row of [text]: "Due date…", then
/// "Tomorrow".
Future<void> _menu(WidgetTester tester, String text, List<String> path) async {
  await tester.tap(inTodoRow(text, find.byType(IconTap)));
  await tester.pumpAndSettle();
  for (final p in path) {
    // A menu row, not the fold of the same name.
    final item = menuItem(p);
    await tester.tap(item.evaluate().isEmpty ? find.text(p).last : item.last);
    await tester.pumpAndSettle();
  }
}

/// The Undo in the row of [text], where it shows (its slot is kept
/// while it's hidden).
Finder _undo(String text) =>
    inTodoRow(text, find.widgetWithText(Button, 'Undo')).hitTestable();

/// A list of [entries] on [day], as the daemon answers it.
TodoList _list(List<pb.TodoEntry> entries, {String day = '2026-10-29'}) =>
    TodoList(pb.ListTodoResponse(version: 'v', day: day, entries: entries));

pb.TodoEntry _e(int index, String text, String group, {bool done = false}) =>
    pb.TodoEntry(
      index: index,
      text: text,
      group: group,
      done: done,
      line: '- [${done ? 'x' : ' '}] $text',
    );

void main() {
  setUpAll(loadFonts);

  testWidgets('a tick checks at once and stays in place, struck, with its '
      'time and Undo; leaving the page puts it in Done', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const rosa = 'Send Rosa the sourdough order numbers';
    final at = _rowTexts(tester).indexOf(rosa);
    await tester.tap(todoTick(rosa));
    await tester.pump();
    expect(inTodoRow(rosa, find.byIcon(Icons.check)), findsOne);
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect(_rowTexts(tester).indexOf(rosa), at);
    expect(inTodoRow(rosa, find.text('Done 12:00')), findsOne);
    expect(_undo(rosa), findsOne);
    expect(find.text('Done: $rosa'), findsNothing); // the row's Undo only
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    d.go(todoPlace);
    await tester.pumpAndSettle();
    expect(find.text(rosa), findsNothing);
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    expect(find.text(rosa), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Undo puts the item back as it was', (tester) async {
    final fake = todoFake();
    final before = [for (final e in fake.todoEntries) e.deepCopy()];
    final d = await openTodo(tester, fake: fake);
    const rye = 'Order 20 kg of rye flour';
    await _menu(tester, rye, ['Someday']);
    expect(fake.todoChanges.last.op, 'someday');
    expect(inTodoRow(rye, find.text('Moved to Someday')), findsOne);
    await tester.tap(_undo(rye));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(fake.todoEntries, before);
    expect(_undo(rye), findsNothing);
    expect(inTodoRow(rye, find.text('Due Sat')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Someday and Remove stay in place, saying so', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await _menu(tester, 'Pay the flour invoice', ['Remove']);
    await _menu(tester, 'Sort the old recipe binders', ['Someday']);
    expect(_rowTexts(tester), contains('Pay the flour invoice'));
    expect(inTodoRow('Pay the flour invoice', find.text('Removed')), findsOne);
    expect(
      inTodoRow('Sort the old recipe binders', find.text('Moved to Someday')),
      findsOne,
    );
    expect(
      fake.todoEntries.where((e) => e.text == 'Pay the flour invoice'),
      isEmpty,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Space ticks nothing on a row removed or moved to Someday '
      'here; its Undo stays', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const invoice = 'Pay the flour invoice';
    const binders = 'Sort the old recipe binders';
    await tester.tap(inTodoRow(invoice, find.text('2 days late')));
    await tester.pumpAndSettle();
    await press(tester, LogicalKeyboardKey.delete);
    expect(fake.todoChanges.last.op, 'remove');
    await press(tester, LogicalKeyboardKey.space);
    expect(fake.todoChanges.last.op, 'remove');
    expect(inTodoRow(invoice, find.text('Removed')), findsOne);
    await _menu(tester, binders, ['Someday']);
    await tester.tap(inTodoRow(binders, find.text(binders)));
    await tester.pumpAndSettle();
    final asked = fake.todoChanges.length;
    await press(tester, LogicalKeyboardKey.space);
    expect(fake.todoChanges, hasLength(asked));
    expect(inTodoRow(binders, find.text('Moved to Someday')), findsOne);
    expect(_undo(binders), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a refusal because the list changed shows it again', (
    tester,
  ) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    // Someone else rewrote the line; the app hasn't heard yet.
    fake.todoEntries.firstWhere((e) => e.text == 'Pay the flour invoice').line =
        '- [ ] Pay the flour invoice (due 2026-10-28)';
    await tester.tap(todoTick('Pay the flour invoice'));
    await tester.pumpAndSettle();
    expect(find.text(todoChangedWords), findsOne);
    // Back as it was: no check, no Undo.
    expect(_undo('Pay the flour invoice'), findsNothing);
    expect(
      inTodoRow('Pay the flour invoice', find.byIcon(Icons.check)),
      findsNothing,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('another’s change waits while the pointer is on the rows, '
      'and the rows changed here keep their state through it', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await tester.tap(todoTick('Send Rosa the sourdough order numbers'));
    await tester.pumpAndSettle();
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text('Order 20 kg of rye flour')));
    await tester.pumpAndSettle();
    // The agent adds an item.
    fake.todoEntries.insert(
      4,
      pb.TodoEntry(
        index: 40,
        text: 'Ring Theo about the oven',
        group: 'next',
        line: '- [ ] Ring Theo about the oven',
      ),
    );
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(find.text('Ring Theo about the oven'), findsNothing);
    await mouse.moveTo(const Offset(5, 990));
    await tester.pumpAndSettle();
    expect(find.text('Ring Theo about the oven'), findsOne);
    expect(
      inTodoRow(
        'Send Rosa the sourdough order numbers',
        find.text('Done 12:00'),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('⋯ in its order: Edit title, Due date, Waiting on, '
      'Someday, Chat about this, Remove; no Later, no Open notes', (
    tester,
  ) async {
    final d = await openTodo(tester);
    await tester.tap(inTodoRow('Pay the flour invoice', find.byType(IconTap)));
    await tester.pumpAndSettle();
    for (final gone in ['Later', 'Open notes', 'Do today', 'Not today']) {
      expect(find.text(gone), findsNothing);
    }
    // A menu's row, a submenu's too, not the fold of the same name.
    double top(String label) => tester
        .getTopLeft(
          find.ancestor(
            of: find.text(label),
            matching: find.byWidgetPredicate(
              (w) => w is MenuItemButton || w is SubmenuButton,
            ),
          ),
        )
        .dy;
    final order = [
      'Edit title',
      'Due date…',
      'Waiting on…',
      'Someday',
      'Chat about this',
      'Remove',
    ];
    for (var i = 1; i < order.length; i++) {
      expect(top(order[i - 1]), lessThan(top(order[i])), reason: order[i]);
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row changed here: Chat about this disabled, saying why; '
      'its Undo gives it back', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const pay = 'Pay the flour invoice';
    await tester.tap(todoTick(pay));
    await tester.pumpAndSettle();
    await tester.tap(inTodoRow(pay, find.byType(IconTap)));
    await tester.pumpAndSettle();
    expect(menuItemOn(tester, 'Chat about this'), isFalse);
    expect(find.byTooltip('Changed here. Undo it first.'), findsOne);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await tester.tap(_undo(pay));
    await tester.pumpAndSettle();
    await tester.tap(inTodoRow(pay, find.byType(IconTap)));
    await tester.pumpAndSettle();
    expect(menuItemOn(tester, 'Chat about this'), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Someday’s ⋯ says Back to the list', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await tester.tap(find.text('Someday'));
    await tester.pumpAndSettle();
    await _menu(tester, 'Try a rye starter', ['Back to the list']);
    expect(fake.todoChanges.last.op, 'unsomeday');
    await closeView(tester, d);
  }, variant: onMac);

  test('rows: a marked row keeps its place; Just added keeps its own', () {
    final rows = TodoRows()
      ..take(
        _list([
          _e(1, 'Pay the flour invoice', 'next'),
          _e(2, 'Order rye', 'next'),
          _e(3, 'Sort the binders', 'next'),
        ]),
      );
    final rye = rows.sections[TodoSection.next]![1]..mark = TodoMark.ticked;
    rows.take(
      _list([
        _e(1, 'Pay the flour invoice', 'next'),
        _e(3, 'Sort the binders', 'next'),
        _e(4, 'Ask Ivy', 'next'),
        _e(9, 'Order rye', 'done', done: true),
      ]),
      added: 4,
    );
    expect(
      [for (final r in rows.sections[TodoSection.next]!) r.entry.text],
      ['Pay the flour invoice', 'Order rye', 'Sort the binders'],
    );
    expect(rows.sections[TodoSection.next]![1], same(rye));
    expect(rye.entry.done, isTrue);
    expect(rows.sections[TodoSection.done], isEmpty);
    expect(
      [for (final r in rows.sections[TodoSection.added]!) r.entry.text],
      ['Ask Ivy'],
    );
    // Gone from the list, a removal still shows; unmarked, it goes.
    final pay = rows.sections[TodoSection.next]!.first..mark = TodoMark.removed;
    rows.take(
      _list([
        _e(3, 'Sort the binders', 'next'),
        _e(4, 'Ask Ivy', 'next'),
        _e(9, 'Order rye', 'done', done: true),
      ]),
    );
    expect(rows.sections[TodoSection.next]!.first, same(pay));
    pay.mark = null;
    rye.mark = null;
    rows.take(rows.list!);
    expect(
      [for (final r in rows.sections[TodoSection.next]!) r.entry.text],
      ['Sort the binders'],
    );
    expect(rows.sections[TodoSection.done]!.single, same(rye));
  });

  test('rows: an edited row is found by its new text', () {
    final rows = TodoRows()..take(_list([_e(1, 'Order rye', 'next')]));
    final r = rows.all.single..edited = 'Order 20 kg of rye';
    rows.take(_list([_e(1, 'Order 20 kg of rye', 'next')]));
    expect(rows.all.single, same(r));
  });

  test('rows: a refused edit’s row is found by its old text where the item '
      'is now, a new one at its line', () {
    final rows = TodoRows()..take(_list([_e(1, 'Order rye', 'next')]));
    final r = rows.all.single..edited = 'Order 20 kg of rye';
    rows.take(
      _list([
        _e(1, 'Water the seed trays', 'next'),
        _e(2, 'Order rye', 'next'),
      ]),
    );
    expect(rows.all.last, same(r));
    expect(r.entry.text, 'Order rye');
  });

  test('a row’s due date says Due', () {
    const day = '2026-10-29';
    expect(dueLabel('2026-10-29', day), 'Due today');
    expect(dueLabel('2026-10-30', day), 'Due tomorrow');
    expect(dueLabel('2026-11-02', day), 'Due Mon');
    expect(dueLabel('2026-10-26', day), '3 days late');
    expect(dueLabel('', day), '');
  });

  test('date words on Thursday 29 Oct', () {
    const day = '2026-10-29';
    expect(dueWords('2026-10-29', day), 'Today');
    expect(dueWords('2026-10-30', day), 'Tomorrow');
    expect(dueWords('2026-11-04', day), 'Wed');
    expect(dueWords('2026-11-05', day), 'Thu 5 Nov');
    expect(dueWords('2026-10-28', day), '1 day late');
    expect(dueWords('2026-10-26', day), '3 days late');
    expect(doneWords('2026-10-28'), 'Done Wed 28 Oct');
    expect(doneWords('', at: DateTime(2026, 10, 29, 9, 31)), 'Done 09:31');
    final due = dueDays(day);
    expect(due.tomorrow, '2026-10-30');
    expect(due.monday, '2026-11-02');
    // A Monday's Monday is the next one.
    expect(dueDays('2026-11-02').monday, '2026-11-09');
    // Across the clocks' change in Europe (25 Oct).
    expect(dueWords('2026-10-26', '2026-10-24'), 'Mon');
  });

  test('where an item came from', () {
    TodoEntry from(String f, {String chat = ''}) =>
        TodoEntry(pb.TodoEntry(from: f, fromChat: chat));
    expect(fromWords(from('me 2026-10-12')), 'From you, Mon 12 Oct');
    expect(
      fromWords(from('chat 2026-10-26')),
      'From the main chat, Mon 26 Oct',
    );
    expect(fromWords(from('assistant')), 'From the assistant');
    expect(
      fromWords(from('schedule Morning prep 2026-10-27')),
      'From the schedule Morning prep, Tue 27 Oct',
    );
    expect(
      fromWords(from('chat "Checkout coupons" 2026-10-27', chat: 'c')),
      'From the chat',
    );
    expect(fromWords(from('')), '');
  });
}
