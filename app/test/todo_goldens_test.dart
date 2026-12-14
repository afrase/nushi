import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart';

// The To do page's rows in each state, and the day's question, as
// goldens in both themes: plain, Today's with a first step, late, with
// a chip, selected with its detail, ticked with its Undo, snoozed,
// removed, just added; a row being edited; the question's card.

void main() {
  setUpAll(loadFonts);

  for (final b in Brightness.values) {
    testWidgets('golden of the rows, ${b.name}', (tester) async {
      final d = await openTodo(
        tester,
        size: const Size(1000, 1300),
        brightness: b,
      );
      await tester.enterText(
        find.byKey(const ValueKey('todo-capture')),
        'Ask Ivy about Saturday cover',
      );
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      await tester.tap(todoTick('Send Rosa the sourdough order numbers'));
      await tester.pumpAndSettle();
      for (final (row, path) in [
        ('Order 20 kg of rye flour', ['Later', 'Tomorrow']),
        ('Pay the flour invoice', ['Remove']),
      ]) {
        await tester.tap(inTodoRow(row, find.byType(IconTap)));
        await tester.pumpAndSettle();
        for (final p in path) {
          await tester.tap(find.text(p).last);
          await tester.pumpAndSettle();
        }
      }
      await tester.tap(find.text('Waiting'));
      await tester.tap(
        inTodoRow('Renew the market stall permit', find.text('3 days late')),
      );
      await tester.pumpAndSettle();
      // The toasts gone, so only the page shows.
      await tester.pump(const Duration(seconds: 11));
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(TodoPage),
        matchesGoldenFile('goldens/todo_rows_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('golden of a row edited, ${b.name}', (tester) async {
      final d = await openTodo(
        tester,
        size: const Size(1000, 800),
        brightness: b,
      );
      await tester.tap(find.text('Fix the coupon rounding on the bakery site'));
      await tester.pumpAndSettle();
      await expectLater(
        todoRow('Fix the coupon rounding on the bakery site'),
        matchesGoldenFile('goldens/todo_row_editing_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('golden of the question, ${b.name}', (tester) async {
      final d = await openTodo(
        tester,
        size: const Size(1000, 800),
        brightness: b,
      );
      await expectLater(
        find.byKey(const ValueKey('todo-question')),
        matchesGoldenFile('goldens/todo_question_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
