import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart' show todoFixtureDay;
import 'todo_fixture_app.dart';
import 'todo_today_fixture.dart';

// Focus chats drawn whole, to look at (make renders): beside the To do
// page and beside Today, the header's states, the Do it chip, the main
// chat's result notices, the slot's two dialogs, a row's Working chip and
// a project item's Do it, dark and light.

const _rosa = 'Send Rosa the sourdough order numbers';
const _oven = 'Book the oven service for next week';
const _coupons = 'Fix the coupon rounding on the bakery site';

/// Draws the window as [scene] leaves it, on To do (or Today with
/// [today]) at each of [widths] and theme, as `<name>_<width>_<theme>.png`.
void _renders(
  String name,
  Future<void> Function(WidgetTester tester, FakeDaemon fake, Daemon d) scene, {
  FakeDaemon Function()? fake,
  bool today = false,
  List<double> widths = const [1700],
}) {
  for (final b in Brightness.values) {
    for (final w in widths) {
      final at = '${w.toInt()}_${b.name}';
      renderTest('$name $at', (tester) async {
        final f = (fake ?? _focusFake)();
        final size = Size(w, 1000);
        final d = today
            ? await openToday(tester, fake: f, size: size, brightness: b)
            : await openTodo(tester, fake: f, size: size, brightness: b);
        await scene(tester, f, d);
        await render(tester, find.byType(NushiApp), '${name}_$at');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

/// The list in every state, Rosa's focus chat holding its Do it and the
/// agent's first answer.
FakeDaemon _focusFake() {
  final f = todoFake();
  f.chatItems['focus1'] = [
    Item(id: 'f-do', kind: ItemKind.ITEM_KIND_USER_MESSAGE, todo: _rosa),
    Item(
      id: 'f-a1',
      kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
      text:
          'The November order sheet says Rosa took 14 sourdough loaves a '
          'week, 6 of them rye. I drafted the mail to her below; it is not '
          'sent.\n\n> Hi Rosa, here are your November numbers: 14 loaves a '
          'week, 6 rye and 8 white. Same again for December?',
    ),
  ];
  return f;
}

/// Presses [label] in the row of [row].
Future<void> _press(WidgetTester tester, String row, String label) async {
  await tester.tap(inTodoRow(row, find.widgetWithText(Button, label)));
  await tester.pumpAndSettle();
}

/// The focus chat beside the assistant's chat says it works.
void _working(Daemon d) {
  final side = d.assistantChat!.side.value!;
  side.apply(
    EventsResponse(
      seq: Int64(1000),
      chatId: side.id,
      status: ChatStatus(busy: true),
    ),
  );
}

void main() {
  setUpAll(loadFonts);

  _renders('page_focus', widths: const [1700, 720], (tester, f, d) async {
    await _press(tester, _rosa, 'Do it');
  });

  _renders('today_focus', today: true, widths: const [1700, 720], (
    tester,
    f,
    d,
  ) async {
    if (inTodayCard(buttonLabeled('Do it')).evaluate().isEmpty) {
      // At 720 the column is tucked away: Do it from the page, then back.
      d.go(todoPlace);
      await tester.pumpAndSettle();
      await _press(tester, _rosa, 'Do it');
      d.go(const AssistantPlace(AssistantPage.today));
    } else {
      await tester.tap(inTodayCard(buttonLabeled('Do it')));
    }
    await tester.pumpAndSettle();
  });

  _renders('header_done', (tester, f, d) async {
    await _press(tester, _rosa, 'Do it');
    f.todoEntries.firstWhere((e) => e.text == _rosa)
      ..done = true
      ..doneOn = todoFixtureDay
      ..group = 'done';
    f.sendTodoChanged();
    await tester.pumpAndSettle();
  });

  _renders('header_removed', widths: const [1700, 720], (tester, f, d) async {
    await _press(tester, _rosa, 'Do it');
    f.todoEntries.removeWhere((e) => e.text == _rosa);
    f.sendTodoChanged();
    await tester.pumpAndSettle();
  });

  _renders(
    'header_picked',
    widths: const [1700, 720],
    fake: () => todoFake()..focusPicked = true,
    (tester, f, d) async {
      await _press(tester, _oven, 'Open');
    },
  );

  _renders(
    'notices',
    today: true,
    widths: const [1700, 720],
    fake: () {
      final f = todoFake();
      const note = 'todo/2026-10-12-renew-the-market-stall.md';
      Item notice(String id, String status, String text) => Item(
        id: id,
        kind: ItemKind.ITEM_KIND_NOTICE,
        status: status,
        text: text,
        options: [Option(id: note, name: 'Open')],
      );
      f.chatItems['assistant'] = [
        Item(
          id: 'u1',
          kind: ItemKind.ITEM_KIND_USER_MESSAGE,
          text: 'Morning. What is on today?',
        ),
        Item(
          id: 'a1',
          kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
          text: 'Three picks today. The permit is the one that is late.',
        ),
        notice(
          'n1',
          'todo_done',
          'Done in its focus chat: Renew the market stall permit\n'
              'Result: Sent the council form with the stall number from '
              "last year's permit.",
        ),
        notice(
          'n2',
          'todo_waiting',
          'Waiting on Ivy: Window box quote from the garden centre',
        ),
        notice(
          'n3',
          'todo_result',
          'Next step: Draft the spring menu card\nStep: list the five '
              'breads that sold best\nResult: Found the sales sheet for '
              'October.',
        ),
      ];
      return f;
    },
    (tester, f, d) async {},
  );

  _renders('sheet_focus', (tester, f, d) async {
    await _press(tester, _rosa, 'Do it');
    _working(d);
    await tester.pump();
    await tester.tap(inTodoRow(_oven, find.widgetWithText(Button, 'Open')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
  });

  _renders('sheet_side', (tester, f, d) async {
    final main = d.assistantChat!;
    await d.openSide(main);
    await tester.pumpAndSettle();
    final side = main.side.value!;
    side
      ..items.add(
        Item(
          id: 's-u1',
          kind: ItemKind.ITEM_KIND_USER_MESSAGE,
          text: 'Which flour did we use in March?',
        ),
      )
      ..apply(
        EventsResponse(
          seq: Int64(1000),
          chatId: side.id,
          status: ChatStatus(busy: true),
        ),
      );
    await tester.pump();
    await tester.tap(inTodoRow(_rosa, find.widgetWithText(Button, 'Do it')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
  });

  _renders('working_chip', (tester, f, d) async {
    await _press(tester, _rosa, 'Do it');
    _working(d);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
  });

  _renders('project_tooltip', (tester, f, d) async {
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text(_coupons)));
    await tester.pumpAndSettle();
    await mouse.moveTo(
      tester.getCenter(
        inTodoRow(_coupons, find.widgetWithText(Button, 'Do it')),
      ),
    );
    await tester.pump(const Duration(seconds: 2));
    await tester.pump(const Duration(milliseconds: 300));
  });

  _renders('project_new_chat', (tester, f, d) async {
    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text(_coupons)));
    await tester.pumpAndSettle();
    await _press(tester, _coupons, 'Do it');
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
  });
}
