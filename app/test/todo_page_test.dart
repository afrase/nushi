import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_page_parts.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show AddTodoRequest, ListTodoRequest;

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart';

// The assistant's To do page (API 173): its sections and folds, the box
// that adds to it, its keys, and its loading, failed, held and empty
// states; the tab only where the list is.

/// The texts of the rows shown, top to bottom.
List<String> _rowTexts(WidgetTester tester) => [
  for (final e in find.byType(TodoRowView).hitTestable().evaluate())
    (e.widget as TodoRowView).row.entry.text,
];

/// The top of [text] on the page.
double _top(WidgetTester tester, String text) =>
    tester.getTopLeft(onTodoPage(find.text(text)).first).dy;

void main() {
  setUpAll(loadFonts);

  testWidgets('one calm list: Today, the question, Next with the late '
      'first, the rest folded, and no count anywhere', (tester) async {
    final d = await openTodo(tester);
    expect(_rowTexts(tester), [
      'Send Rosa the sourdough order numbers',
      'Book the oven service for next week',
      'Draft the spring menu card',
      'Pay the flour invoice',
      'Renew the market stall permit',
      'Fix the coupon rounding on the bakery site',
      'Order 20 kg of rye flour',
      'Sort the old recipe binders',
    ]);
    expect(
      _top(tester, 'Today'),
      lessThan(_top(tester, 'Send Rosa the sourdough order numbers')),
    );
    expect(
      tester.getTopLeft(find.byKey(const ValueKey('todo-question'))).dy,
      lessThan(_top(tester, 'Next')),
    );
    for (final fold in ['Waiting', 'Later and Someday', 'Done']) {
      expect(onTodoPage(find.text(fold)), findsOne);
    }
    expect(find.text('Window box quote from the garden centre'), findsNothing);
    // Today's step, the late marked, a date, one chip.
    expect(find.text('First step: open the November order sheet'), findsOne);
    expect(
      inTodoRow('Pay the flour invoice', find.text('2 days late')),
      findsOne,
    );
    expect(
      inTodoRow('Pay the flour invoice', find.byIcon(Icons.error_outline)),
      findsOne,
    );
    expect(
      inTodoRow('Draft the spring menu card', find.text('Due Mon')),
      findsOne,
    );
    expect(
      inTodoRow(
        'Fix the coupon rounding on the bakery site',
        find.byType(NotePill),
      ),
      findsOne,
    );
    expect(find.text(todoFooter), findsOne);
    // No count on the tab, a heading or a fold.
    expect(onTodoPage(find.textContaining(RegExp(r'^\d+$'))), findsNothing);
    final tabs = tester.widget<PlainTabs<AssistantPage>>(
      find.byType(PlainTabs<AssistantPage>),
    );
    expect(
      [for (final (_, n) in tabs.tabs) n],
      ['Today', 'To do', 'Schedules', 'Memory'],
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Open: on Today’s rows always, elsewhere its room kept, '
      'shown under the pointer; no row has Do it', (tester) async {
    final d = await openTodo(tester);
    bool shows(String row, String label) => inTodoRow(
      row,
      find.widgetWithText(Button, label),
    ).hitTestable().evaluate().isNotEmpty;
    expect(find.widgetWithText(Button, 'Do it'), findsNothing);
    expect(find.text('Do it'), findsNothing);
    expect(shows('Book the oven service for next week', 'Open'), isTrue);
    expect(shows('Order 20 kg of rye flour', 'Open'), isFalse);
    final menuAt = tester.getTopLeft(
      inTodoRow('Order 20 kg of rye flour', find.byType(IconTap)),
    );
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text('Order 20 kg of rye flour')));
    await tester.pumpAndSettle();
    expect(shows('Order 20 kg of rye flour', 'Open'), isTrue);
    expect(
      tester.getTopLeft(
        inTodoRow('Order 20 kg of rye flour', find.byType(IconTap)),
      ),
      menuAt,
    );
    final open = tester.widget<Button>(
      inTodoRow(
        'Order 20 kg of rye flour',
        find.widgetWithText(Button, 'Open'),
      ),
    );
    expect(open.onPressed, isNotNull);
    expect(open.tooltip, startsWith('Talk about it in its focus chat'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a tick keeps Open in place, disabled, with Undo in its own '
      'slot, and its first step; Undo gives Open back', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const oven = 'Book the oven service for next week';
    Finder button(String label) =>
        inTodoRow(oven, find.widgetWithText(Button, label));
    Rect at(String label) => tester.getRect(button(label));
    Button open() => tester.widget<Button>(button('Open'));
    // The row under it, which moves if the ticked one shrinks.
    Rect below() => tester.getRect(
      inTodoRow(
        'Draft the spring menu card',
        find.widgetWithText(Button, 'Open'),
      ),
    );
    final (openAt, undoAt, belowAt) = (at('Open'), at('Undo'), below());
    expect(undoAt.right, lessThan(openAt.left));
    expect(button('Undo').hitTestable(), findsNothing);
    await tester.tap(inTodoRow(oven, find.byType(TodoTickBox)));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect((at('Open'), at('Undo'), below()), (openAt, undoAt, belowAt));
    expect(
      find.text("First step: find Theo's number in last spring's mail"),
      findsOne,
    );
    expect(button('Undo').hitTestable(), findsOne);
    expect(button('Open').hitTestable(), findsOne);
    expect(open().onPressed, isNull);
    expect(open().tooltip, isNotEmpty);
    await tester.tap(button('Undo'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(at('Open'), openAt);
    expect(button('Undo').hitTestable(), findsNothing);
    expect(open().onPressed, isNotNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fold opens with its rows and stays open while the app '
      'runs', (tester) async {
    final d = await openTodo(tester);
    await tester.tap(find.text('Waiting'));
    await tester.pumpAndSettle();
    expect(find.text('Window box quote from the garden centre'), findsOne);
    expect(find.text('Waiting on Ivy'), findsOne);
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    d.go(todoPlace);
    await tester.pumpAndSettle();
    expect(find.text('Window box quote from the garden centre'), findsOne);
    expect(find.text('Try a rye starter'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a click on a row opens its detail under it; again, it '
      'closes', (tester) async {
    final d = await openTodo(tester);
    const row = 'Renew the market stall permit';
    await tester.tap(inTodoRow(row, find.text('3 days late')));
    await tester.pumpAndSettle();
    expect(find.text('From you, Mon 12 Oct.'), findsOne);
    expect(find.text('Due Mon 26 Oct.'), findsOne);
    expect(
      find.textContaining('Last result, Tue 27 Oct', findRichText: true),
      findsOne,
    );
    await tester.tap(inTodoRow(row, find.text('3 days late')));
    await tester.pumpAndSettle();
    expect(find.text('From you, Mon 12 Oct.'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Enter adds: a spinner while it runs, then the box empties '
      'and the item shows under Just added', (tester) async {
    final fake = todoFake();
    final gate = Completer<void>();
    fake.answer = (input) => input is AddTodoRequest
        ? gate.future.then((_) => fake.answerTodo(input))
        : null;
    final d = await openTodo(tester, fake: fake);
    final box = find.byKey(const ValueKey('todo-capture'));
    await tester.enterText(box, 'Ask Ivy about Saturday cover');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    expect(find.byType(BusySpinner), findsOne);
    expect(find.text('Ask Ivy about Saturday cover'), findsOne);
    gate.complete();
    await tester.pumpAndSettle();
    expect(fake.todoAdds.single.text, 'Ask Ivy about Saturday cover');
    expect(tester.widget<TextField>(box).controller!.text, isEmpty);
    expect(find.byType(BusySpinner), findsNothing);
    expect(_top(tester, 'Just added'), lessThan(_top(tester, 'Today')));
    expect(_rowTexts(tester).first, 'Ask Ivy about Saturday cover');
    expect(tester.widget<TextField>(box).focusNode!.hasFocus, isTrue);
    // Enter on nothing does nothing.
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(fake.todoAdds, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('text already on the list stays in the box; Show selects '
      'its row', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    final box = find.byKey(const ValueKey('todo-capture'));
    await tester.enterText(box, 'pay the  flour invoice');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(find.text('Already on your list.'), findsOne);
    expect(tester.widget<TextField>(box).controller!.text, isNotEmpty);
    await tester.tap(find.text('Show'));
    await tester.pumpAndSettle();
    expect(
      tester.widget<TodoRowView>(todoRow('Pay the flour invoice')).selected,
      isTrue,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the keys: ↓ selects, Space ticks, E edits, Esc lets go', (
    tester,
  ) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await tester.tap(
      inTodoRow('Pay the flour invoice', find.text('2 days late')),
    );
    await tester.pumpAndSettle();
    await press(tester, LogicalKeyboardKey.arrowDown);
    TodoRowView row(String text) => tester.widget<TodoRowView>(todoRow(text));
    expect(row('Renew the market stall permit').selected, isTrue);
    expect(row('Pay the flour invoice').selected, isFalse);
    // A move closes the detail the click opened.
    expect(row('Pay the flour invoice').detail, isFalse);
    await press(tester, LogicalKeyboardKey.space);
    expect(fake.todoChanges.last.op, 'tick');
    expect(fake.todoChanges.last.line, '- [ ] Renew the market stall permit');
    expect(
      inTodoRow('Renew the market stall permit', find.text('Done 12:00')),
      findsOne,
    );
    await press(tester, LogicalKeyboardKey.arrowDown);
    await press(tester, LogicalKeyboardKey.keyE);
    expect(row('Fix the coupon rounding on the bakery site').editing, isTrue);
    await tester.enterText(
      find.descendant(
        of: todoRow('Fix the coupon rounding on the bakery site'),
        matching: find.byType(EditableText),
      ),
      'Fix the coupon rounding at checkout',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'edit');
    expect(fake.todoChanges.last.value, 'Fix the coupon rounding at checkout');
    expect(find.text('Fix the coupon rounding at checkout'), findsOne);
    await press(tester, LogicalKeyboardKey.escape);
    expect([
      for (final r in tester.widgetList<TodoRowView>(find.byType(TodoRowView)))
        r.selected,
    ], everyElement(isFalse));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Tab from the box selects the first row', (tester) async {
    final d = await openTodo(tester);
    await tester.tap(find.byKey(const ValueKey('todo-capture')));
    await tester.pumpAndSettle();
    await press(tester, LogicalKeyboardKey.tab);
    expect(
      tester
          .widget<TodoRowView>(todoRow('Send Rosa the sourdough order numbers'))
          .selected,
      isTrue,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('T toggles Today; past three it says why', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await tester.tap(
      inTodoRow('Pay the flour invoice', find.text('2 days late')),
    );
    await tester.pumpAndSettle();
    await press(tester, LogicalKeyboardKey.keyT);
    expect(fake.todoChanges.last.op, 'today');
    expect(find.text('Today holds three. Take one off first.'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('loading: skeleton rows, no spinner; then the list', (
    tester,
  ) async {
    final fake = todoFake();
    final gate = Completer<void>();
    fake.answer = (input) => input is ListTodoRequest
        ? gate.future.then((_) => fake.answerTodo(input))
        : null;
    final d = await openTodo(tester, fake: fake, settle: false);
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.byKey(const ValueKey('todo-skeleton')), findsOne);
    expect(find.byType(Skeleton), findsWidgets);
    expect(onTodoPage(find.byType(BusySpinner)), findsNothing);
    gate.complete();
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('todo-skeleton')), findsNothing);
    expect(find.text('Pay the flour invoice'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a failed listing says why; Try again lists again', (
    tester,
  ) async {
    final fake = todoFake()
      ..todoFails = ConnectException(Code.unavailable, 'No answer');
    final d = await openTodo(tester, fake: fake);
    expect(find.text(failedWords('No answer')), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Try again'));
    await tester.pumpAndSettle();
    expect(find.text('Pay the flour invoice'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a moving home: one line, and nothing else', (tester) async {
    final d = await openTodo(tester, fake: todoFake()..todoProblem = 'moving');
    expect(find.text(todoHeld), findsOne);
    expect(find.byKey(const ValueKey('todo-capture')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an empty list says so under the box', (tester) async {
    final d = await openTodo(
      tester,
      fake: todoFake()
        ..todoEntries = []
        ..todoQuestion = null,
    );
    expect(find.text(todoEmpty), findsOne);
    expect(find.byKey(const ValueKey('todo-capture')), findsOne);
    expect(onTodoPage(find.text('Today')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('nothing picked: Pick three picks by the rule', (tester) async {
    final fake = todoFake(question: false);
    for (final e in fake.todoEntries.where((e) => e.group == 'today')) {
      e
        ..group = 'next'
        ..today = '';
    }
    final d = await openTodo(tester, fake: fake);
    expect(find.text('Nothing picked for today.'), findsOne);
    await tester.tap(find.widgetWithText(Button, 'Pick three'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'pick');
    expect(fake.todoChanges.last.value, '3');
    expect(find.text('Nothing picked for today.'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('two picks open: a free slot says how to fill it', (
    tester,
  ) async {
    final fake = todoFake(question: false);
    fake.todoEntries.first
      ..group = 'next'
      ..today = '';
    final d = await openTodo(tester, fake: fake);
    expect(
      find.text("Free slot. Press Do today in any item's menu."),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('below API 173 and where the list isn’t: no tab, and To do '
      'lands on Today', (tester) async {
    final fake = todoFake()..api = todoApi - 1;
    final d = await openTodo(tester, fake: fake);
    expect(find.byType(TodoPage), findsNothing);
    expect(d.place, const AssistantPlace(AssistantPage.today));
    final tabs = tester.widget<PlainTabs<AssistantPage>>(
      find.byType(PlainTabs<AssistantPage>),
    );
    expect([
      for (final (p, _) in tabs.tabs) p,
    ], isNot(contains(AssistantPage.todo)));
    expect(fake.todoLists, 0);
    expect(assistantPageName(AssistantPage.todo), 'To do');
    await closeView(tester, d);
  }, variant: onMac);
}
