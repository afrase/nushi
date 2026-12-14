import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_row.dart' show TodoTickBox;
import 'package:nushi/assistant/todo_today_card.dart';
import 'package:nushi/assistant/todo_today_parts.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ListTodoRequest;
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart' show todoFixtureDay;
import 'todo_today_fixture.dart';

// Today's To do today card (focus first): one pick lit with its first
// step and Open; the others a line each; each of its states.

const _rosa = 'Send Rosa the sourdough order numbers';
const _oven = 'Book the oven service for next week';
const _menu = 'Draft the spring menu card';

/// The text of the lit pick.
String _lit(WidgetTester tester) => tester
    .widget<TodoLitPick>(inTodayCard(find.byType(TodoLitPick)))
    .entry
    .text;

/// The other picks' texts, in order.
List<String> _lines(WidgetTester tester) => [
  for (final l in tester.widgetList<TodoPickLine>(
    inTodayCard(find.byType(TodoPickLine)),
  ))
    l.entry.text,
];

/// The tick box beside [text] in the card.
Finder _tick(String text) => find
    .descendant(
      of: find.ancestor(
        of: inTodayCard(find.text(text)),
        matching: find.byWidgetPredicate(
          (w) => w is TodoLitPick || w is TodoPickLine,
        ),
      ),
      matching: find.byType(TodoTickBox),
    )
    .first;

/// The card's button [label], where it can be pressed (Undo's slot is
/// kept while it's hidden).
Finder _shown(String label) => inTodayCard(buttonLabeled(label)).hitTestable();

/// Whether the card's Open can be pressed.
bool _openOn(WidgetTester tester) =>
    tester.widget<Button>(inTodayCard(buttonLabeled('Open'))).onPressed != null;

Future<void> _go(WidgetTester tester, Daemon d, AssistantPage page) async {
  d.go(AssistantPlace(page));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the first card, before an order saved without it; See all '
      'goes to the To do page', (tester) async {
    widgetOrder.value = ['Coming up', 'Last night'];
    final d = await openToday(tester);
    final cards = tester
        .widget<PanelWidgets>(
          find.descendant(
            of: find.byType(TodayColumn),
            matching: find.byType(PanelWidgets),
          ),
        )
        .widgets;
    expect(cards.first.title, todoTodayTitle);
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

  testWidgets('the first pick lit with its date, first step and Open, no '
      'Do it; the other two a line each, with no counts', (tester) async {
    final d = await openToday(tester);
    expect(_lit(tester), _rosa);
    expect(_lines(tester), [_oven, _menu]);
    expect(inTodayCard(find.text('Due today')), findsOne);
    expect(
      inTodayCard(find.textContaining('open the November order sheet')),
      findsOne,
    );
    expect(inTodayCard(find.text('Due Mon')), findsOne);
    // Open gives the item its focus chat; there is no Do it.
    expect(_openOn(tester), isTrue);
    expect(inTodayCard(buttonLabeled('Do it')), findsNothing);
    expect(find.text('Do it'), findsNothing);
    expect(inTodayCard(find.textContaining('3')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a click on another pick lights it, kept for the day while '
      'the app runs', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    await tester.tap(inTodayCard(find.text(_menu)));
    await tester.pumpAndSettle();
    expect(_lit(tester), _menu);
    expect(_lines(tester), [_rosa, _oven]);
    expect(inTodayCard(find.textContaining('list the five breads')), findsOne);
    // Away and back: the same one.
    await _go(tester, d, AssistantPage.schedules);
    await _go(tester, d, AssistantPage.today);
    expect(_lit(tester), _menu);
    // A new day: the first open pick again.
    fake
      ..todoDay = '2026-10-30'
      ..sendTodoChanged();
    await tester.pumpAndSettle();
    expect(_lit(tester), _rosa);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the lit pick ticked stays, struck, with Done and Undo, until '
      'Today is left; then the next lights', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    Rect open() => tester.getRect(inTodayCard(buttonLabeled('Open')));
    Rect undo() => tester.getRect(inTodayCard(buttonLabeled('Undo')));
    final (openAt, undoAt) = (open(), undo());
    expect(undoAt.left, greaterThan(openAt.right));
    expect(_shown('Undo'), findsNothing);
    await tester.tap(_tick(_rosa));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect(_lit(tester), _rosa);
    expect(inTodayCard(find.text('Done 12:00')), findsOne);
    expect(_shown('Undo'), findsOne);
    expect(_openOn(tester), isFalse);
    // Open stays where it was, Undo in its own slot: nothing moved.
    expect((open(), undo()), (openAt, undoAt));
    // Its first step stays: nothing under it moves.
    expect(inTodayCard(find.textContaining('open the November')), findsOne);
    expect(
      tester.widget<Text>(inTodayCard(find.text(_rosa))).style?.decoration,
      TextDecoration.lineThrough,
    );
    expect(find.text('Done: $_rosa'), findsNothing); // the card's Undo only
    // Undo: open again, lit.
    await tester.tap(_shown('Undo'));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(_shown('Undo'), findsNothing);
    expect(_openOn(tester), isTrue);
    expect(open(), openAt);
    expect(_lit(tester), _rosa);
    // Ticked again and left: the next open pick lights.
    await tester.tap(_tick(_rosa));
    await tester.pumpAndSettle();
    await _go(tester, d, AssistantPage.todo);
    await _go(tester, d, AssistantPage.today);
    expect(_lit(tester), _oven);
    expect(_lines(tester), [_menu]);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a lit pick with no date ticked: Done fills its kept line, '
      'and Open and Undo stay put', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    await tester.tap(inTodayCard(find.text(_oven)));
    await tester.pumpAndSettle();
    expect(_lit(tester), _oven);
    // No date under it yet.
    expect(
      find.descendant(
        of: inTodayCard(find.byType(TodoLitPick)),
        matching: find.textContaining('Due'),
      ),
      findsNothing,
    );
    Rect open() => tester.getRect(inTodayCard(buttonLabeled('Open')));
    Rect undo() => tester.getRect(inTodayCard(buttonLabeled('Undo')));
    final (openAt, undoAt) = (open(), undo());
    await tester.tap(_tick(_oven));
    await tester.pumpAndSettle();
    expect(inTodayCard(find.text('Done 12:00')), findsOne);
    expect(_shown('Undo'), findsOne);
    expect((open(), undo()), (openAt, undoAt));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('another pick ticked stays struck with an Undo in its date’s '
      'place', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    await tester.tap(_tick(_menu));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'tick');
    expect(_lines(tester), [_oven, _menu]);
    expect(inTodayCard(find.text('Due Mon')), findsNothing);
    expect(_lit(tester), _rosa);
    await tester.tap(
      find.descendant(
        of: inTodayCard(find.byType(TodoPickLine)),
        matching: find.text('Undo'),
      ),
    );
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.op, 'undo');
    expect(inTodayCard(find.text('Due Mon')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a refused tick puts the box back and says why', (tester) async {
    final fake = todoFake();
    final d = await openToday(tester, fake: fake);
    // The item changed since it was listed.
    fake.todoEntries.first.line = '- [ ] $_rosa (due $todoFixtureDay)';
    await tester.tap(_tick(_rosa));
    await tester.pumpAndSettle();
    expect(find.text(todoChangedWords), findsOne);
    expect(_shown('Undo'), findsNothing);
    expect(_openOn(tester), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('nothing picked: Pick three; all done: Pick one more; nothing '
      'to pick says why', (tester) async {
    final fake = todoFake();
    for (final e in fake.todoEntries.where((e) => e.group == 'today')) {
      e
        ..group = 'next'
        ..today = '';
    }
    final d = await openToday(tester, fake: fake);
    expect(inTodayCard(find.text('Nothing picked for today.')), findsOne);
    await tester.tap(inTodayCard(buttonLabeled('Pick three')));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.single.op, 'pick');
    expect(fake.todoChanges.single.value, '3');
    expect(find.byType(TodoLitPick), findsOne);
    // Every pick done: one more.
    for (final e in fake.todoEntries.where((e) => e.group == 'today')) {
      e
        ..group = 'done'
        ..done = true
        ..doneOn = todoFixtureDay;
    }
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(inTodayCard(find.text('All three done.')), findsOne);
    await tester.tap(inTodayCard(buttonLabeled('Pick one more')));
    await tester.pumpAndSettle();
    expect(fake.todoChanges.last.value, '1');
    // Nothing left to pick: it says so.
    for (final e in fake.todoEntries.where((e) => !e.done)) {
      e
        ..group = 'done'
        ..done = true
        ..doneOn = todoFixtureDay;
    }
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    final b = tester.widget<Button>(
      inTodayCard(buttonLabeled('Pick one more')),
    );
    expect(b.onPressed, isNull);
    expect(b.tooltip, nothingToPick);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an empty list: Open To do goes to the page', (tester) async {
    final d = await openToday(
      tester,
      fake: todoFake()
        ..todoEntries = []
        ..todoQuestion = null,
    );
    expect(inTodayCard(find.text('Your list is empty.')), findsOne);
    await tester.tap(inTodayCard(buttonLabeled('Open To do')));
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.todo));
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
    expect(_lit(tester), _rosa);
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
    expect(_lit(tester), _rosa);
    fake
      ..todoProblem = 'The home is moving.'
      ..sendTodoChanged();
    await tester.pumpAndSettle();
    expect(
      inTodayCard(find.text("Your list shows once the home's move is done.")),
      findsOne,
    );
    expect(find.byType(TodoLitPick), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no card from a daemon below the To do calls', (tester) async {
    final d = await openToday(tester, fake: todoFake()..api = todoApi - 1);
    expect(find.byType(TodayColumn), findsOne);
    expect(todayCard, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('at the column’s least, long text wraps to two lines, then '
      'is cut with the whole in a tooltip', (tester) async {
    paneWidths.value = {todayColumn.name: todayColumn.min};
    const long =
        'Send Rosa the sourdough order numbers and the rye and spelt '
        'totals for November, with the invoice dates';
    final fake = todoFake();
    fake.todoEntries.first.text = long;
    final d = await openToday(tester, fake: fake);
    final text = inTodayCard(find.text(long));
    expect(tester.widget<Text>(text).maxLines, 2);
    expect(find.ancestor(of: text, matching: find.byTooltip(long)), findsOne);
    expect(tester.takeException(), isNull);
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('golden of the card, lit and ticked, ${b.name}', (
      tester,
    ) async {
      final d = await openToday(tester, brightness: b);
      await expectLater(
        todayCard,
        matchesGoldenFile('goldens/todo_today_card_${b.name}.png'),
      );
      await tester.tap(_tick(_rosa));
      await tester.pumpAndSettle();
      await tester.tap(_tick(_menu));
      await tester.pumpAndSettle();
      await expectLater(
        todayCard,
        matchesGoldenFile('goldens/todo_today_card_ticked_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
