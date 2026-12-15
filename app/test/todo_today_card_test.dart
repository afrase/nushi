import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_row.dart' show TodoRowView, TodoTickBox;
import 'package:nushi/assistant/todo_today_card.dart';
import 'package:nushi/assistant/todo_today_parts.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ListTodoRequest;
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart' show todoFixtureDay;
import 'todo_fixture_app.dart' show todoRow;
import 'todo_today_fixture.dart';

// Today's To do card: the list's first five open items in its order, a
// line each with its date; a click shows one on the To do page; each of
// its states.

/// The list's first five open items' texts, as [fake] holds it.
List<String> _firstFive(FakeDaemon fake) => [
  for (final e in fake.todoEntries)
    if (!e.done && e.group != 'waiting' && e.group != 'later') e.text,
].take(5).toList();

/// The card's items' texts, in order.
List<String> _lines(WidgetTester tester) => [
  for (final l in tester.widgetList<TodoCardItem>(
    inTodayCard(find.byType(TodoCardItem)),
  ))
    l.entry.text,
];

/// The card's line of [text].
Finder _line(String text) => find
    .ancestor(
      of: inTodayCard(find.text(text)),
      matching: find.byType(TodoCardItem),
    )
    .first;

/// The tick box beside [text] in the card.
Finder _tick(String text) =>
    find.descendant(of: _line(text), matching: find.byType(TodoTickBox));

/// The Undo beside [text] in the card.
Finder _undo(String text) =>
    find.descendant(of: _line(text), matching: find.text('Undo'));

Future<void> _go(WidgetTester tester, Daemon d, AssistantPage page) async {
  d.go(AssistantPlace(page));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the first card, before an order saved without it; See all '
      'goes to the To do page', (tester) async {
    widgetOrder.value = ['Coming up', 'Notes'];
    final d = await openToday(tester);
    final cards = tester
        .widget<PanelWidgets>(
          find.descendant(
            of: find.byType(TodayColumn),
            matching: find.byType(PanelWidgets),
          ),
        )
        .widgets;
    expect(cards.first.title, todoCardTitle);
    expect(todoCardTitle, 'To do');
    expect(
      tester.getTopLeft(todayCard).dy,
      lessThan(tester.getTopLeft(find.text('Coming up')).dy),
    );
    await tester.tap(inTodayCard(find.text('See all')));
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.todo));
    expect(find.byType(TodoPage), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the first five open items in the list’s order, each with '
      'its date; no Open, no step, no count', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    expect(_lines(tester), _firstFive(fake));
    expect(_lines(tester), hasLength(todoCardItems));
    expect(
      find.descendant(
        of: _line('Send Rosa the sourdough order numbers'),
        matching: find.text('Due today'),
      ),
      findsOne,
    );
    final late = tester.widget<Text>(
      find.descendant(
        of: _line('Pay the flour invoice'),
        matching: find.text('2 days late'),
      ),
    );
    expect(late.style?.fontWeight, FontWeight.w600);
    expect(inTodayCard(buttonLabeled('Open')), findsNothing);
    expect(inTodayCard(find.textContaining('First step')), findsNothing);
    expect(inTodayCard(find.textContaining(RegExp(r'^\d+$'))), findsNothing);
    // Waiting, Someday and Done stay off it.
    for (final e in fake.todoEntries.where(
      (e) => e.done || e.group == 'waiting' || e.group == 'later',
    )) {
      expect(inTodayCard(find.text(e.text)), findsNothing);
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a click on an item shows it on the To do page, selected '
      'with its detail open', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    final text = _firstFive(fake).last;
    await tester.tap(inTodayCard(find.text(text)));
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.todo));
    final row = tester.widget<TodoRowView>(todoRow(text));
    expect(row.selected, isTrue);
    expect(row.detail, isTrue);
    // Once: back on To do from the tab, nothing is opened again.
    await _go(tester, d, AssistantPage.today);
    await _go(tester, d, AssistantPage.todo);
    expect(tester.widget<TodoRowView>(todoRow(text)).detail, isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an item ticked stays, struck, with its Undo in its date’s '
      'place, until Today is left; then the next fills in', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    final five = _firstFive(fake);
    final second = five[1];
    final at = tester.getRect(_line(five[2]));
    await tester.tap(_tick(second));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect(_lines(tester), five);
    expect(_undo(second), findsOne);
    expect(
      tester.widget<Text>(inTodayCard(find.text(second))).style?.decoration,
      TextDecoration.lineThrough,
    );
    // Nothing under it moved.
    expect(tester.getRect(_line(five[2])), at);
    expect(find.text('Done: $second'), findsNothing); // the card's Undo only
    // Undo: open again, where it was.
    await tester.tap(_undo(second));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(_undo(second), findsNothing);
    expect(_lines(tester), five);
    // Ticked again and left: the next open item fills in.
    await tester.tap(_tick(second));
    await tester.pumpAndSettle();
    await _go(tester, d, AssistantPage.schedules);
    await _go(tester, d, AssistantPage.today);
    expect(_lines(tester), _firstFive(fake));
    expect(_lines(tester), isNot(contains(second)));
    expect(_lines(tester), hasLength(todoCardItems));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a refused tick puts the box back and says why', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    final first = _firstFive(fake).first;
    // The item changed since it was listed.
    final e = fake.todoEntries.firstWhere((e) => e.text == first);
    e.line = '${e.line} (due $todoFixtureDay)';
    await tester.tap(_tick(first));
    await tester.pumpAndSettle();
    expect(find.text(todoChangedWords), findsOne);
    expect(_undo(first), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('nothing open: one line, and See all', (tester) async {
    final fake = todoFake();
    fake.todoEntries = [
      for (final e in fake.todoEntries)
        if (e.done || e.group == 'waiting' || e.group == 'later') e,
    ];
    final d = await openToday(tester, fake: fake);
    expect(inTodayCard(find.text('Nothing on your list.')), findsOne);
    expect(inTodayCard(find.byType(Button)), findsNothing);
    expect(inTodayCard(find.text('See all')), findsOne);
    fake
      ..todoEntries = <pb.TodoEntry>[]
      ..sendTodoChanged();
    await tester.pumpAndSettle();
    expect(inTodayCard(find.text('Nothing on your list.')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('listing: skeleton rows, no spinner', (tester) async {
    final listed = Completer<Object>();
    final fake = todoFake()
      ..answer = (input) => input is ListTodoRequest ? listed.future : null;
    final d = await openToday(tester, fake: fake, settle: false);
    await tester.pump(const Duration(milliseconds: 200));
    expect(inTodayCard(find.byType(TodoCardLoading)), findsOne);
    expect(inTodayCard(find.byType(Skeleton)), findsNWidgets(6));
    expect(inTodayCard(find.byType(Spinner)), findsNothing);
    fake.answer = null;
    listed.complete(fake.todoList());
    await tester.pumpAndSettle();
    expect(_lines(tester), _firstFive(fake));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('failed: Try again lists again; the home moving: words', (
    tester,
  ) async {
    final fake = todoFake()
      ..todoFails = ConnectException(Code.unavailable, 'No answer');
    final d = await openToday(tester, fake: fake);
    expect(inTodayCard(find.text("Couldn't read your list.")), findsOne);
    final asked = fake.todoLists;
    await tester.tap(inTodayCard(buttonLabeled('Try again')));
    await tester.pumpAndSettle();
    expect(fake.todoLists, greaterThan(asked));
    expect(_lines(tester), _firstFive(fake));
    fake
      ..todoProblem = 'The home is moving.'
      ..sendTodoChanged();
    await tester.pumpAndSettle();
    expect(
      inTodayCard(find.text("Your list shows once the home's move is done.")),
      findsOne,
    );
    expect(find.byType(TodoCardItem), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no card from a daemon below the To do calls', (tester) async {
    final d = await openToday(tester, fake: todoFake()..api = todoApi - 1);
    expect(find.byType(TodayColumn), findsOne);
    expect(todayCard, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('at the column’s least, a long title is cut on one line with '
      'the whole in a tooltip', (tester) async {
    paneWidths.value = {todayColumn.name: todayColumn.min};
    const long =
        'Send Rosa the sourdough order numbers and the rye and spelt '
        'totals for November, with the invoice dates';
    final fake = todoFake();
    final first = _firstFive(fake).first;
    fake.todoEntries.firstWhere((e) => e.text == first).text = long;
    final d = await openToday(tester, fake: fake);
    final text = inTodayCard(find.text(long));
    expect(tester.widget<Text>(text).maxLines, 1);
    expect(
      find.ancestor(of: text, matching: find.byTooltip('$long\n$showOnTodo')),
      findsOne,
    );
    expect(tester.takeException(), isNull);
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('golden of the card, and ticked, ${b.name}', (tester) async {
      final fake = todoFake();
      final d = await openToday(tester, fake: fake, brightness: b);
      await expectLater(
        todayCard,
        matchesGoldenFile('goldens/todo_today_card_${b.name}.png'),
      );
      final five = _firstFive(fake);
      await tester.tap(_tick(five[0]));
      await tester.pumpAndSettle();
      await tester.tap(_tick(five[2]));
      await tester.pumpAndSettle();
      await expectLater(
        todayCard,
        matchesGoldenFile('goldens/todo_today_card_ticked_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
