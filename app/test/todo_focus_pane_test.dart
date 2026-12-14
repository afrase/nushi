import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/focus_head.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/todo_items.dart';

import 'harness.dart';
import 'todo_fixture_app.dart';
import 'todo_today_fixture.dart';

// A focus chat's pane says what it is and how its item stands, its Do it
// is Nushi's chip, and what it did comes back to the main chat as a
// notice with Open (API 173).

const _rosa = 'Send Rosa the sourdough order numbers';

/// Presses [label] in the row of [row] and lets it settle.
Future<void> _press(WidgetTester tester, String row, String label) async {
  await tester.tap(inTodoRow(row, find.widgetWithText(Button, label)));
  await tester.pumpAndSettle();
}

/// [f] in the focus chat's top row.
Finder _inRow(Finder f) =>
    find.descendant(of: find.byType(FocusRow), matching: f);

void main() {
  testWidgets('its header names the item and says what it is; its Do it '
      'shows as Nushi’s chip', (tester) async {
    final d = await openTodo(tester);
    await _press(tester, _rosa, 'Do it');
    expect(_inRow(find.text(_rosa)), findsOne);
    expect(find.textContaining(focusChatWords), findsOne);
    expect(find.textContaining(focusPickedWords), findsNothing);
    expect(find.text('Do it: $_rosa'), findsOne);
    expect(find.byType(TodoDoItLabel), findsOne);
    expect(find.text('Ask about this item'), findsOne);
    expect(find.byType(SideChat), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fresh one after an archived one says it picked up from '
      'the notes', (tester) async {
    final fake = todoFake()..focusPicked = true;
    final d = await openTodo(tester, fake: fake);
    await _press(tester, 'Book the oven service for next week', 'Open');
    expect(find.textContaining(focusPickedWords), findsOne);
    expect(find.byType(TodoDoItLabel), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the header says Done once the item is ticked, and when it '
      'is gone from the list', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await _press(tester, _rosa, 'Open');
    final rosa = fake.todoEntries.firstWhere((e) => e.text == _rosa)
      ..done = true
      ..group = 'done';
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(_inRow(find.text('Done')), findsOne);
    fake.todoEntries.remove(rosa);
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byType(FocusBand),
        matching: find.text('Not on your list'),
      ),
      findsOne,
    );
    expect(
      find.descendant(of: find.byType(FocusRow), matching: find.text(_rosa)),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a result’s notice in the main chat: its line, Result, and '
      'Open, which opens the item’s focus chat by its note', (tester) async {
    final fake = todoFake();
    const note = 'todo/2026-10-12-renew-the-market-stall.md';
    fake.chatItems['assistant'] = [
      Item(id: 'u1', kind: ItemKind.ITEM_KIND_USER_MESSAGE, text: 'morning'),
      Item(
        id: 'n1',
        kind: ItemKind.ITEM_KIND_NOTICE,
        status: 'todo_done',
        text:
            'Done in its focus chat: Renew the market stall permit\n'
            'Result: Sent the form with the stall number.',
        options: [Option(id: note, name: 'Open')],
      ),
    ];
    final d = await openToday(tester, fake: fake);
    expect(
      find.text('Done in its focus chat: Renew the market stall permit'),
      findsOne,
    );
    expect(
      find.text(
        'Result Sent the form with the stall number.',
        findRichText: true,
      ),
      findsOne,
    );
    await tester.tap(find.widgetWithText(PillButton, 'Open'));
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks.single.note, note);
    expect(find.byType(SideChat), findsOne);
    await closeView(tester, d);
  }, variant: onMac);
}
