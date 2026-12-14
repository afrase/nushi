import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_entry.dart' as app;
import 'package:nushi/assistant/todo_focus.dart' show projectDraft;
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/chats/side_slot.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/todo_items.dart' show todoNoticeParts;

import 'harness.dart';
import 'todo_fixture.dart';
import 'todo_fixture_app.dart';
import 'todo_today_fixture.dart';

// Do it and Open give a To do item its focus chat beside the assistant's
// chat (OpenTodoFocus, API 173); a project item's Do it fills a new
// project chat's box instead; the slot asks before it changes hands.

const _rosa = 'Send Rosa the sourdough order numbers';
const _coupons = 'Fix the coupon rounding on the bakery site';

/// Presses [label] in the row of [row] and lets it settle.
Future<void> _press(WidgetTester tester, String row, String label) async {
  await tester.tap(inTodoRow(row, find.widgetWithText(Button, label)));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('Do it opens the item its focus chat, started on it; a '
      'second press shows it and asks nothing more', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await _press(tester, _rosa, 'Do it');
    final ask = fake.todoFocusAsks.single;
    expect((ask.line, ask.do_5, ask.note), ('- [ ] $_rosa', true, ''));
    expect(find.byType(SideChat), findsOne);
    final side = d.assistantChat!.side.value!;
    expect(
      (side.id, side.todo, side.title),
      ('focus1', 'todo/$todoFixtureDay-item-1.md', 'To do: $_rosa'),
    );
    await _press(tester, _rosa, 'Do it');
    expect(fake.todoFocusAsks, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Open opens it without starting it; a fresh one after an '
      'archived one is marked picked up', (tester) async {
    final fake = todoFake()..focusPicked = true;
    final d = await openTodo(tester, fake: fake);
    await _press(tester, 'Book the oven service for next week', 'Open');
    expect(fake.todoFocusAsks.single.do_5, isFalse);
    expect(fake.chatItems['focus1'], isNull);
    expect(d.assistantChat!.side.value!.picked, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a project item’s Do it is a new chat there, its tooltip '
      'says so; one whose project is unknown says why', (tester) async {
    final fake = todoFake();
    fake.todoEntries
            .firstWhere((e) => e.text == 'Order 20 kg of rye flour')
            .projectWhy =
        'No project named orchard in Nushi.';
    fake.todoEntries.firstWhere((e) => e.text == 'Order 20 kg of rye flour')
      ..project = 'orchard'
      ..projectFolder = '';
    final d = await openTodo(tester, fake: fake);
    Button doIt(String row) => tester.widget<Button>(
      inTodoRow(row, find.widgetWithText(Button, 'Do it')),
    );
    expect(doIt(_coupons).tooltip, startsWith('New chat in bakery-site'));
    expect(doIt(_coupons).icon, Icons.create_new_folder_outlined);
    expect(doIt(_rosa).icon, isNull);
    expect(doIt('Order 20 kg of rye flour').onPressed, isNull);
    expect(
      doIt('Order 20 kg of rye flour').tooltip,
      startsWith('No project named orchard in Nushi.'),
    );
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text(_coupons)));
    await tester.pumpAndSettle();
    await _press(tester, _coupons, 'Do it');
    expect(fake.todoFocusAsks, isEmpty);
    expect(find.text('New chat'), findsWidgets);
    // An agent picked: the chat starts in the project, the item in its
    // box, and nothing is sent.
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    final started = fake.started.single;
    expect(started.folder, '/Users/me/code/bakery-site');
    final coupons = fake.todoEntries.firstWhere((e) => e.text == _coupons);
    expect(
      d.chats[fake.chats.first.id]!.draft.text.text,
      projectDraft(app.TodoEntry(coupons)),
    );
    expect(fake.calls.whereType<SendPromptRequest>(), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a scratch chat’s item: Do it opens its chat without '
      'starting it, and its tooltip says why', (tester) async {
    final fake = todoFake();
    fake.todoEntries.firstWhere((e) => e.text == _rosa)
      ..from = 'chat "Quick question" $todoFixtureDay'
      ..fromChat = 'chat-s1';
    final d = await openTodo(tester, fake: fake);
    final doIt = tester.widget<Button>(
      inTodoRow(_rosa, find.widgetWithText(Button, 'Do it')),
    );
    expect(doIt.tooltip, startsWith('Another chat added this'));
    await _press(tester, _rosa, 'Do it');
    expect(fake.todoFocusAsks.single.do_5, isFalse);
    expect(find.byType(SideChat), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  test('a notice’s step and result come apart from its first line', () {
    final parts = todoNoticeParts(
      Item(
        text:
            'Next step: Draft the spring menu card\nStep: list the five '
            'breads: rye first\nResult: Found the sales sheet.',
      ),
    );
    expect(parts, (
      first: 'Next step: Draft the spring menu card',
      step: 'list the five breads: rye first',
      result: 'Found the sales sheet.',
    ));
    expect(todoNoticeParts(Item(text: 'Waiting on Ivy: Window box')), (
      first: 'Waiting on Ivy: Window box',
      step: '',
      result: '',
    ));
  });

  test('a project item’s new chat box: its text, first step and result', () {
    final e = todoInEveryState().firstWhere(
      (e) => e.text == 'Renew the market stall permit',
    );
    expect(
      projectDraft(app.TodoEntry(e)),
      'Renew the market stall permit\n\n'
      "First step: find last year's permit number in mail\n"
      'Last result: ${e.result}',
    );
  });

  testWidgets('another item’s focus chat in the slot is closed first, '
      'asked; Cancel keeps it', (tester) async {
    final fake = todoFake();
    fake.answer = (input) => switch (input) {
      ArchiveSideChatRequest(:final chatId) => () {
        fake.sides.remove(chatId);
        return ArchiveSideChatResponse(chatId: 'archived-1');
      }(),
      _ => null,
    };
    final d = await openTodo(tester, fake: fake);
    await _press(tester, _rosa, 'Open');
    await _press(tester, 'Book the oven service for next week', 'Open');
    expect(find.text('Close the focus chat on “$_rosa”?'), findsOne);
    expect(
      find.text(
        'It has nothing in it yet, so nothing is kept. Then the focus chat '
        'on “Book the oven service for next week” opens.',
      ),
      findsOne,
    );
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks, hasLength(1));
    await _press(tester, 'Book the oven service for next week', 'Open');
    await tester.tap(buttonLabeled('Close and open'));
    await tester.pumpAndSettle();
    expect(
      fake.calls.whereType<ArchiveSideChatRequest>().single.chatId,
      'focus1',
    );
    expect(fake.todoFocusAsks, hasLength(2));
    expect(
      d.assistantChat!.side.value!.title,
      'To do: Book the oven service for next week',
    );
    await closeView(tester, d);
  }, variant: onMac);

  test('the sheet says what it keeps, and when closing stops work', () {
    ChatState side({String todo = '', bool said = false, bool busy = false}) {
      final s = ChatState('s', '/home')
        ..todo = todo
        ..busy = busy;
      if (said) {
        s.items.add(Item(id: 'u', kind: ItemKind.ITEM_KIND_USER_MESSAGE));
      }
      return s;
    }

    expect(
      closeSideWords(side(said: true), '', opening: _rosa).body,
      'It stays in Archived. Then the focus chat on “$_rosa” opens.',
    );
    expect(closeSideWords(side(todo: 'todo/a.md', said: true), _rosa), (
      title: 'Close the focus chat on “$_rosa”?',
      body:
          'It stays in Archived and comes back when you open that item. '
          'Then a side chat opens.',
    ));
    expect(
      closeSideWords(side(), '', opening: _rosa).body,
      'It has nothing in it yet, so nothing is kept. Then the focus chat '
      'on “$_rosa” opens.',
    );
    expect(
      closeSideWords(side(said: true, busy: true), '', opening: _rosa).body,
      "It stays in Archived. It's still working. Closing stops it. Then the "
      'focus chat on “$_rosa” opens.',
    );
  });

  testWidgets('a row shows Working while its focus chat works', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await _press(tester, _rosa, 'Open');
    expect(inTodoRow(_rosa, find.text('Working')), findsNothing);
    final side = d.assistantChat!.side.value!;
    var seq = 1000;
    void status(ChatStatus s) => side.apply(
      EventsResponse(seq: Int64(seq++), chatId: side.id, status: s),
    );
    status(ChatStatus(busy: true));
    await tester.pump();
    expect(inTodoRow(_rosa, find.byType(TodoWorking)), findsOne);
    expect(inTodoRow(_rosa, find.text('Working')), findsOne);
    status(ChatStatus());
    await tester.pump();
    expect(inTodoRow(_rosa, find.text('Working')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Do it and Open on Today’s card open the lit pick’s focus '
      'chat', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    await tester.tap(inTodayCard(buttonLabeled('Do it')));
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks.single.do_5, isTrue);
    expect(find.byType(SideChat), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Side chat while a focus chat is open asks to close it '
      'first', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await _press(tester, _rosa, 'Open');
    final main = d.assistantChat!;
    final context = tester.element(find.byType(SideChat));
    final asked = askAside(context, d, main, 'the November sheet');
    await tester.pumpAndSettle();
    expect(find.text('Close the focus chat on “$_rosa”?'), findsOne);
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    await asked;
    expect(main.side.value?.todo, isNotEmpty);
    expect(fake.calls.whereType<ForkChatRequest>(), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);
}
