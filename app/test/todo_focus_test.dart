import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_entry.dart' as app;
import 'package:nushi/assistant/todo_focus.dart' show projectDraft;
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/chats/side_slot.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/todo_items.dart' show todoNoticeParts;

import 'harness.dart';
import 'shown_source.dart' show menuItem, menuItemOn;
import 'todo_fixture.dart';
import 'todo_fixture_app.dart';

// Chat about this gives a To do item its focus chat beside the
// assistant's chat (OpenTodoFocus, API 173), nothing sent; a project
// item's menu also fills a new project chat's box; the slot asks before
// it changes hands.

const _rosa = 'Send Rosa the sourdough order numbers';
const _coupons = 'Fix the coupon rounding on the bakery site';

/// Closes the menu open with a click beside it, on the page's margin.
Future<void> _closeMenu(WidgetTester tester) async {
  await tester.tapAt(
    tester.getTopLeft(find.byType(TodoPage)) + const Offset(4, 4),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('Chat about this opens the item its focus chat, nothing sent; a '
      'second press shows it and asks nothing more', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await todoChatAbout(tester, _rosa);
    final ask = fake.todoFocusAsks.single;
    expect((ask.line, ask.note), ('- [ ] $_rosa', ''));
    expect(find.byType(SideChat), findsOne);
    final side = d.assistantChat!.side.value!;
    expect(
      (side.id, side.todo, side.title),
      ('focus1', 'todo/$todoFixtureDay-item-3.md', 'To do: $_rosa'),
    );
    expect(fake.chatItems['focus1'], isNull);
    expect(fake.calls.whereType<SendPromptRequest>(), isEmpty);
    await todoChatAbout(tester, _rosa);
    expect(fake.todoFocusAsks, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fresh one after an archived one is marked picked up', (
    tester,
  ) async {
    final fake = todoFake()..focusPicked = true;
    final d = await openTodo(tester, fake: fake);
    await todoChatAbout(tester, 'Book the oven service for next week');
    expect(fake.chatItems['focus1'], isNull);
    expect(d.assistantChat!.side.value!.picked, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a project item: Chat about this is its focus chat, New '
      'chat in its project fills the box, unsent; an unknown project says '
      'why', (tester) async {
    final fake = todoFake();
    fake.todoEntries.firstWhere((e) => e.text == 'Order 20 kg of rye flour')
      ..project = 'orchard'
      ..projectFolder = ''
      ..projectWhy = 'No project named orchard in Nushi.';
    final d = await openTodo(tester, fake: fake);
    expect(find.widgetWithText(Button, 'Do it'), findsNothing);
    // Its Chat about this is its focus chat, as any item's.
    await todoChatAbout(tester, _coupons);
    expect(fake.todoFocusAsks.single.line, '- [ ] $_coupons');
    // The unknown project's entry is there, disabled, saying why.
    await tester.tap(
      inTodoRow('Order 20 kg of rye flour', find.byType(IconTap)),
    );
    await tester.pumpAndSettle();
    expect(menuItem('New chat in orchard'), findsOne);
    expect(menuItemOn(tester, 'New chat in orchard'), isFalse);
    expect(find.byTooltip('No project named orchard in Nushi.'), findsOne);
    await _closeMenu(tester);
    // An item with no project has no such entry.
    await tester.tap(inTodoRow(_rosa, find.byType(IconTap)));
    await tester.pumpAndSettle();
    expect(find.textContaining('New chat in'), findsNothing);
    await _closeMenu(tester);
    await tester.tap(inTodoRow(_coupons, find.byType(IconTap)));
    await tester.pumpAndSettle();
    expect(menuItemOn(tester, 'New chat in bakery-site'), isTrue);
    await tester.tap(menuItem('New chat in bakery-site'));
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks, hasLength(1));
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

  testWidgets('an item starting with "!" is a message in its project’s '
      'new chat, not a command', (tester) async {
    final fake = todoFake();
    fake.todoEntries.firstWhere((e) => e.text == _coupons).text =
        '!Fix the coupon rounding';
    final d = await openTodo(tester, fake: fake);
    await tester.tap(
      inTodoRow('!Fix the coupon rounding', find.byType(IconTap)),
    );
    await tester.pumpAndSettle();
    await tester.tap(menuItem('New chat in bakery-site'));
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    final box = d.chats[fake.chats.first.id]!.draft.text;
    expect(box.text, startsWith(' !Fix the coupon rounding'));
    expect(box.commandMode, isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  test('a notice’s result comes apart from its first line; an old '
      'Step line is left out', () {
    final parts = todoNoticeParts(
      Item(
        text:
            'Next step: Draft the spring menu card\nStep: list the five '
            'breads: rye first\nResult: Found the sales sheet.',
      ),
    );
    expect(parts, (
      first: 'Next step: Draft the spring menu card',
      result: 'Found the sales sheet.',
    ));
    expect(todoNoticeParts(Item(text: 'Waiting on Ivy: Window box')), (
      first: 'Waiting on Ivy: Window box',
      result: '',
    ));
  });

  test('a project item’s new chat box: its title, then its summary', () {
    final all = todoInEveryState();
    final stall = all.firstWhere(
      (e) => e.text == 'Renew the market stall permit',
    );
    expect(
      projectDraft(app.TodoEntry(stall)),
      'Renew the market stall permit\n\n$stallSummary',
    );
    final rye = all.firstWhere((e) => e.text == 'Order 20 kg of rye flour');
    expect(projectDraft(app.TodoEntry(rye)), 'Order 20 kg of rye flour');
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
    await todoChatAbout(tester, _rosa);
    await todoChatAbout(tester, 'Book the oven service for next week');
    expect(find.text('Close the focus chat on “$_rosa”?'), findsOne);
    expect(
      find.text(
        'You haven’t sent a message, so this chat won’t be saved. Then the '
        'focus chat on “Book the oven service for next week” opens.',
      ),
      findsOne,
    );
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks, hasLength(1));
    await todoChatAbout(tester, 'Book the oven service for next week');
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

  testWidgets('one that can’t be archived is asked about, saying why, never '
      'deleted unasked', (tester) async {
    final fake = todoFake();
    fake.on(
      (input) => switch (input) {
        ArchiveSideChatRequest() => throw ConnectException(
          Code.internal,
          "couldn't keep the side chat: an image can't be read",
        ),
        // Until it answers, another side chat is refused.
        CloseSideChatRequest(:final chatId) => Future(() {
          fake.sides.remove(chatId);
          return CloseSideChatResponse();
        }),
        _ => null,
      },
    );
    final d = await openTodo(tester, fake: fake);
    await todoChatAbout(tester, _rosa);
    final main = d.assistantChat!;
    final side = main.side.value!;
    side.items.add(Item(id: 'u', kind: ItemKind.ITEM_KIND_USER_MESSAGE));
    await todoChatAbout(tester, 'Book the oven service for next week');
    expect(find.textContaining('It stays in Archived'), findsOne);
    await tester.tap(buttonLabeled('Close and open'));
    await tester.pumpAndSettle();
    expect(find.text('End the side chat?'), findsOne);
    expect(
      find.textContaining("It can't be archived: couldn't keep the side chat"),
      findsOne,
    );
    // Cancel goes back to the sheet, the focus chat as it was.
    await tester.tap(buttonLabeled('Cancel').last);
    await tester.pumpAndSettle();
    expect(find.text('Close the focus chat on “$_rosa”?'), findsOne);
    expect(main.side.value, side);
    expect(fake.calls.whereType<CloseSideChatRequest>(), isEmpty);
    expect(fake.todoFocusAsks, hasLength(1));

    await tester.tap(buttonLabeled('Close and open'));
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('End'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<CloseSideChatRequest>().single.chatId, side.id);
    expect(
      main.side.value!.title,
      'To do: Book the oven service for next week',
    );
    expect(find.text('Close the focus chat on “$_rosa”?'), findsNothing);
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
      'You haven’t sent a message, so this chat won’t be saved. Then the '
      'focus chat on “$_rosa” opens.',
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
    await todoChatAbout(tester, _rosa);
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

  testWidgets('Side chat while a focus chat is open asks to close it '
      'first', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    await todoChatAbout(tester, _rosa);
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
