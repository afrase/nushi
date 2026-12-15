import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'shown_source.dart' show menuItem;
import 'todo_fixture_app.dart';

// The To do page's rows in each state, as goldens in both themes:
// plain, late, with a chip, selected with its detail, ticked with its
// Undo, moved to Someday, removed, just added; a row being edited; a
// chat-added item opened, with its quote, notes and a Result.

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
        ('Order 20 kg of rye flour', ['Someday']),
        ('Pay the flour invoice', ['Remove']),
      ]) {
        await tester.tap(inTodoRow(row, find.byType(IconTap)));
        await tester.pumpAndSettle();
        for (final p in path) {
          await tester.tap(menuItem(p));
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
      await tester.tap(
        inTodoRow(
          'Fix the coupon rounding on the bakery site',
          find.byType(IconTap),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(menuItem('Edit title'));
      await tester.pumpAndSettle();
      await expectLater(
        todoRow('Fix the coupon rounding on the bakery site'),
        matchesGoldenFile('goldens/todo_row_editing_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('golden of an item opened, ${b.name}', (tester) async {
      const coupons = 'Fix the coupon rounding on the bakery site';
      final fake = todoFake();
      // Its chat still there, as a link.
      fake.todoEntries.firstWhere((e) => e.text == coupons)
        ..fromChat = 'c'
        ..body =
            'The odd prices are the loaves at 3.35 and 4.15.\n\n'
            '- Round each line, then the total\n'
            '- Keep the receipt layout\n\n'
            '## Results\n\n'
            'Result 2026-10-28: the rounding is in the total, not the lines.'
        ..summary = 'The odd prices are the loaves at 3.35 and 4.15.';
      final d = await openTodo(
        tester,
        fake: fake,
        size: const Size(1000, 900),
        brightness: b,
      );
      await tester.tap(find.text(coupons));
      await tester.pumpAndSettle();
      await expectLater(
        todoRow(coupons),
        matchesGoldenFile('goldens/todo_detail_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
