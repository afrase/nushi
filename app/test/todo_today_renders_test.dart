import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/assistant/todo_row.dart' show TodoTickBox;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ListTodoRequest;
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart' show todoFixtureDay;
import 'todo_today_fixture.dart';

// Today drawn whole, to look at (make renders): the column at its first
// width, dragged wide and narrow, gone at 720, and the To do today card
// in each of its states, dark and light.

/// Draws Today as [scene] leaves it, at each of [widths] and theme, as
/// `<name>_<width>_<theme>.png`.
void _renders(
  String name,
  Future<void> Function(WidgetTester tester, FakeDaemon fake) scene, {
  FakeDaemon Function()? fake,
  bool settle = true,
  List<double> widths = const [1700],
  double? column,
}) {
  for (final b in Brightness.values) {
    for (final w in widths) {
      final at = '${w.toInt()}_${b.name}';
      renderTest('$name $at', (tester) async {
        if (column != null) paneWidths.value = {todayColumn.name: column};
        final f = (fake ?? todoFake)();
        final d = await openToday(
          tester,
          fake: f,
          size: Size(w, 1000),
          brightness: b,
          settle: settle,
        );
        await scene(tester, f);
        await render(tester, find.byType(NushiApp), '${name}_$at');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

/// Every open item of the list off Today.
FakeDaemon _unpicked() {
  final f = todoFake();
  for (final e in f.todoEntries.where((e) => e.group == 'today')) {
    e
      ..group = 'next'
      ..today = '';
  }
  return f;
}

/// Today's three done today.
FakeDaemon _allDone() {
  final f = todoFake();
  for (final e in f.todoEntries.where((e) => e.group == 'today')) {
    e
      ..group = 'done'
      ..done = true
      ..doneOn = todoFixtureDay;
  }
  return f;
}

/// The first pick and its step long.
FakeDaemon _long() {
  final f = todoFake();
  f.todoEntries.first
    ..text =
        'Send Rosa the sourdough order numbers and the rye and spelt '
        'totals for November, with the invoice dates'
    ..step =
        'open the November order sheet and copy the three totals into '
        'a new mail to Rosa';
  f.todoEntries[1].text =
      'Book the oven service for next week, after the Saturday market '
      'and before the bread delivery on Tuesday';
  return f;
}

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  _renders('today', (tester, _) async {}, widths: const [1700, 720]);
  _renders('today_560', (tester, _) async {}, column: 560);
  _renders('today_320', (tester, _) async {}, column: 320);

  // At the column's least, a long pick and its first step wrap.
  _renders('card_long_320', (tester, _) async {}, column: 320, fake: _long);

  // The lit pick ticked, the other two not; at 720 the column is tucked
  // away, so the page shows without it.
  _renders('card_ticked', (tester, _) async {
    final box = inTodayCard(find.byType(TodoTickBox));
    if (box.evaluate().isEmpty) return;
    await tester.tap(box.first);
    await tester.pumpAndSettle();
  }, widths: const [1700, 720]);

  _renders('card_other_lit', (tester, _) async {
    await tester.tap(inTodayCard(find.text('Draft the spring menu card')));
    await tester.pumpAndSettle();
  });

  _renders('card_all_done', (tester, _) async {}, fake: _allDone);
  _renders('card_nothing_picked', (tester, _) async {}, fake: _unpicked);
  _renders(
    'card_empty',
    (tester, _) async {},
    fake: () => todoFake()
      ..todoEntries = []
      ..todoQuestion = null,
  );

  _renders(
    'card_loading',
    (tester, _) async {
      for (var i = 0; i < 6; i++) {
        await tester.pump(const Duration(milliseconds: 100));
      }
    },
    fake: () =>
        todoFake()
          ..answer = (input) =>
              input is ListTodoRequest ? Completer<Object>().future : null,
    settle: false,
  );

  _renders(
    'card_failed',
    (tester, _) async {},
    fake: () => todoFake()
      ..answer = (input) => input is ListTodoRequest
          ? throw ConnectException(
              Code.unavailable,
              'The daemon stopped answering',
            )
          : null,
  );

  _renders(
    'card_held',
    (tester, _) async {},
    fake: () => todoFake()..todoProblem = 'The home is moving.',
  );
}
