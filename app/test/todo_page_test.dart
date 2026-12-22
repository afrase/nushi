import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_page_parts.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart' show todoToShow;
import 'package:nushi/assistant/todo_words.dart' show todoChangedWords;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/toast.dart' show failureFor;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show AddTodoRequest, ChangeTodoRequest, ChangeTodoResponse, ListTodoRequest;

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

  testWidgets('one plain list in the daemon’s order, no heading over the '
      'open items, the rest folded, and no count anywhere', (tester) async {
    final d = await openTodo(tester);
    expect(_rowTexts(tester), [
      'Renew the market stall permit',
      'Pay the flour invoice',
      'Send Rosa the sourdough order numbers',
      'Fix the coupon rounding on the bakery site',
      'Order 20 kg of rye flour',
      'Draft the spring menu card',
      'Sort the old recipe binders',
      'Book the oven service for next week',
    ]);
    for (final gone in ['Today', 'Next', 'Later and Someday']) {
      expect(onTodoPage(find.text(gone)), findsNothing);
    }
    for (final fold in ['Waiting', 'Someday', 'Done']) {
      expect(onTodoPage(find.text(fold)), findsOne);
    }
    expect(find.text('Window box quote from the garden centre'), findsNothing);
    // The late marked, a date, one chip; no first step.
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
    expect(find.textContaining('First step'), findsNothing);
    expect(find.textContaining('Pick three'), findsNothing);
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

  testWidgets('no row has Open or Do it; a tick shows Undo in its own '
      'slot, nothing moving; Undo takes it away', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    expect(find.widgetWithText(Button, 'Open'), findsNothing);
    expect(find.text('Do it'), findsNothing);
    const oven = 'Book the oven service for next week';
    final undo = inTodoRow(oven, find.widgetWithText(Button, 'Undo'));
    Rect more() => tester.getRect(inTodoRow(oven, find.byType(IconTap)));
    final (undoAt, moreAt) = (tester.getRect(undo), more());
    expect(undoAt.right, lessThan(moreAt.left));
    expect(undo.hitTestable(), findsNothing);
    await tester.tap(inTodoRow(oven, find.byType(TodoTickBox)));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect((tester.getRect(undo), more()), (undoAt, moreAt));
    expect(undo.hitTestable(), findsOne);
    await tester.tap(undo);
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(undo.hitTestable(), findsNothing);
    expect(more(), moreAt);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a title is one line, cut, the whole in a tooltip', (
    tester,
  ) async {
    const long =
        'Book the oven service for next week, after the Saturday market '
        'and before the bread delivery on Tuesday, and ask about the '
        'proofing cabinet too';
    final fake = todoFake();
    fake.todoEntries
            .firstWhere((e) => e.text == 'Book the oven service for next week')
            .text =
        long;
    final d = await openTodo(tester, fake: fake, size: const Size(720, 1000));
    final text = inTodoRow(long, find.text(long));
    expect(tester.widget<Text>(text).maxLines, 1);
    expect(find.ancestor(of: text, matching: find.byTooltip(long)), findsOne);
    expect(tester.takeException(), isNull);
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

  testWidgets('a click on a row, its title too, opens its detail under '
      'it; again, it closes; nothing edits', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const row = 'Renew the market stall permit';
    await tester.tap(inTodoRow(row, find.text('3 days late')));
    await tester.pumpAndSettle();
    expect(find.text('From you, Mon 12 Oct.'), findsOne);
    expect(find.text('Due Mon 26 Oct'), findsOne);
    expect(find.textContaining('First step'), findsNothing);
    expect(find.textContaining('Last result'), findsNothing);
    await tester.tap(inTodoRow(row, find.text('3 days late')));
    await tester.pumpAndSettle();
    expect(find.text('From you, Mon 12 Oct.'), findsNothing);
    await tester.tap(find.text(row));
    await tester.pumpAndSettle();
    TodoRowView view() => tester.widget<TodoRowView>(todoRow(row));
    expect(view().detail, isTrue);
    expect(view().editing, isFalse);
    await tester.tap(find.text(row));
    await tester.pumpAndSettle();
    expect(view().detail, isFalse);
    expect(fake.todoChanges, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('⋯ Edit title edits the title in place', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    const rye = 'Order 20 kg of rye flour';
    await tester.tap(inTodoRow(rye, find.byType(IconTap)));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Edit title'));
    await tester.pumpAndSettle();
    expect(tester.widget<TodoRowView>(todoRow(rye)).editing, isTrue);
    await tester.enterText(
      find.descendant(of: todoRow(rye), matching: find.byType(EditableText)),
      'Order 25 kg of rye flour',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'edit');
    expect(fake.todoChanges.last.value, 'Order 25 kg of rye flour');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a title edit refused, or not answered, is what the next Edit '
      'title starts from; Esc drops it', (tester) async {
    const rye = 'Order 20 kg of rye flour';
    const typed = 'Order 25 kg of rye flour';
    const running = 'The consolidation is running. Try again when it ends.';
    final fake = todoFake();
    Object? Function(ChangeTodoRequest)? refuses;
    fake.on(
      (input) => input is ChangeTodoRequest ? refuses?.call(input) : null,
    );
    final d = await openTodo(tester, fake: fake);
    final field = find.descendant(
      of: todoRow(rye),
      matching: find.byType(EditableText),
    );
    Future<void> edit() async {
      await tester.tap(inTodoRow(rye, find.byType(IconTap)));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Edit title'));
      await tester.pumpAndSettle();
    }

    String shown() => tester.widget<EditableText>(field).controller.text;
    Future<void> enter() async {
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      expect(find.text(rye), findsOne);
    }

    refuses = (_) =>
        ChangeTodoResponse(list: fake.todoList(), refused: running);
    await edit();
    await tester.enterText(field, typed);
    await enter();
    expect(find.text(running), findsOne);

    refuses = (_) => throw ConnectException(Code.unavailable, 'away');
    await edit();
    expect(shown(), typed);
    await enter();
    expect(find.text('away'), findsOne);
    await tester.pump(failureFor);

    // Esc drops what was kept.
    await edit();
    expect(shown(), typed);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await edit();
    expect(shown(), rye);

    // The agent dates its line while the pointer holds the listing back:
    // the edit names the list its row came from.
    refuses = null;
    final version = fake.todoList().version;
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(todoRow(rye)));
    await tester.pumpAndSettle();
    final e = fake.todoEntries.firstWhere((e) => e.text == rye)
      ..line = '- [ ] $rye (due 2026-11-03)';
    fake.setTodoBody(e, '');
    await tester.pumpAndSettle();
    await tester.enterText(field, typed);
    await enter();
    expect(fake.todoChanges.single.version, version);
    expect(find.text(todoChangedWords), findsOne);
    await edit();
    expect(shown(), typed);
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(find.text(typed), findsOne);
    expect(find.text(rye), findsNothing);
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
    expect(
      _top(tester, 'Just added'),
      lessThan(_top(tester, 'Renew the market stall permit')),
    );
    expect(_rowTexts(tester).first, 'Ask Ivy about Saturday cover');
    expect(tester.widget<TextField>(box).focusNode!.hasFocus, isTrue);
    // Enter on nothing does nothing.
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(fake.todoAdds, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an add that wrote nothing keeps its text and says it '
      'wasn’t added', (tester) async {
    final fake = todoFake();
    // The list's file changed under each try: no Undo, no duplicate.
    fake.answer = (input) => input is AddTodoRequest
        ? pb.AddTodoResponse(list: fake.todoList())
        : null;
    final d = await openTodo(tester, fake: fake);
    final rows = _rowTexts(tester);
    final box = find.byKey(const ValueKey('todo-capture'));
    await tester.enterText(box, 'Call the mill about rye');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(box).controller!.text, isNotEmpty);
    expect(
      find.text(
        "The list changed meanwhile, so it wasn't added. "
        'Enter tries again.',
      ),
      findsOne,
    );
    expect(find.text('Just added'), findsNothing);
    expect(_rowTexts(tester), rows);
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

  testWidgets('the keys: ↓ selects, Enter opens and closes the detail, '
      'Space ticks, E edits, Esc closes the detail, then lets go', (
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
    const rosa = 'Send Rosa the sourdough order numbers';
    expect(row(rosa).selected, isTrue);
    expect(row('Pay the flour invoice').selected, isFalse);
    // A move closes the detail the click opened.
    expect(row('Pay the flour invoice').detail, isFalse);
    await press(tester, LogicalKeyboardKey.space);
    expect(fake.todoChanges.last.op, 'tick');
    expect(fake.todoChanges.last.line, '- [ ] $rosa');
    expect(inTodoRow(rosa, find.text('Done 12:00')), findsOne);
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
    const coupons = 'Fix the coupon rounding at checkout';
    await press(tester, LogicalKeyboardKey.enter);
    expect(row(coupons).detail, isTrue);
    expect(fake.todoFocusAsks, isEmpty);
    await press(tester, LogicalKeyboardKey.enter);
    expect(row(coupons).detail, isFalse);
    await press(tester, LogicalKeyboardKey.enter);
    // Esc closes the detail first, the row still selected.
    await press(tester, LogicalKeyboardKey.escape);
    expect(row(coupons).detail, isFalse);
    expect(row(coupons).selected, isTrue);
    // L does nothing now.
    final asked = fake.todoChanges.length;
    await press(tester, LogicalKeyboardKey.keyL);
    expect(fake.todoChanges, hasLength(asked));
    await press(tester, LogicalKeyboardKey.escape);
    expect([
      for (final r in tester.widgetList<TodoRowView>(find.byType(TodoRowView)))
        r.selected,
    ], everyElement(isFalse));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an item Today’s card asked to show, gone before the page '
      'lists, is let go', (tester) async {
    todoToShow.value = TodoEntry(
      pb.TodoEntry(index: 99, text: 'Gone', line: '- [ ] Gone'),
    );
    final d = await openTodo(tester);
    expect(todoToShow.value, isNull);
    expect([
      for (final r in tester.widgetList<TodoRowView>(find.byType(TodoRowView)))
        r.selected || r.detail,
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
          .widget<TodoRowView>(todoRow('Renew the market stall permit'))
          .selected,
      isTrue,
    );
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
    final d = await openTodo(tester, fake: todoFake()..todoEntries = []);
    expect(find.text(todoEmpty), findsOne);
    expect(find.byKey(const ValueKey('todo-capture')), findsOne);
    expect(onTodoPage(find.text('Today')), findsNothing);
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
