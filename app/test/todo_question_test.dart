import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ChangeTodoRequest;
import 'package:nushi/motion/spinner.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart';

// The day's stale To do question: one card under Today, each answer
// marking the day's question answered, at most one a day.

const ValueKey<String> _card = ValueKey('todo-question');

void main() {
  setUpAll(loadFonts);

  for (final (label, op) in [
    ('Keep', 'keep'),
    ('Someday', 'someday'),
    ('Remove', 'remove'),
    ('Not now', 'not_now'),
  ]) {
    testWidgets('$label answers the day’s question, and the card goes', (
      tester,
    ) async {
      final fake = todoFake();
      final d = await openTodo(tester, fake: fake);
      expect(find.byKey(_card), findsOne);
      await tester.tap(
        find.descendant(
          of: find.byKey(_card),
          matching: find.widgetWithText(Button, label),
        ),
      );
      await tester.pumpAndSettle();
      final asked = fake.todoChanges.single;
      expect(asked.op, op);
      expect(asked.question, isTrue);
      expect(asked.line, '- [ ] Sort the old recipe binders');
      expect(find.byKey(_card), findsNothing);
      // One a day: the daemon answers no other.
      fake.sendTodoChanged();
      await tester.pumpAndSettle();
      expect(find.byKey(_card), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (label, words) in [
    ('Remove', 'Removed: Sort the old recipe binders'),
    ('Someday', 'Moved to Someday: Sort the old recipe binders'),
  ]) {
    testWidgets('$label says which item went, and its Undo steps it back', (
      tester,
    ) async {
      final fake = todoFake();
      final d = await openTodo(tester, fake: fake);
      await tester.tap(
        find.descendant(
          of: find.byKey(_card),
          matching: find.widgetWithText(Button, label),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text(words), findsOne);
      await tester.tap(find.widgetWithText(Button, 'Undo').hitTestable());
      await tester.pumpAndSettle();
      expect(fake.todoChanges.last.op, 'undo');
      expect(fake.todoChanges.last.value, isNotEmpty);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('the pressed answer spins with its label kept; a second '
      'press does nothing meanwhile', (tester) async {
    final fake = todoFake();
    final gate = Completer<void>();
    fake.answer = (input) => input is ChangeTodoRequest
        ? gate.future.then((_) => fake.answerTodo(input))
        : null;
    final d = await openTodo(tester, fake: fake);
    Finder answer(String label) => find.descendant(
      of: find.byKey(_card),
      matching: find.widgetWithText(Button, label),
    );
    await tester.tap(answer('Keep'));
    await tester.pump(const Duration(milliseconds: 400));
    expect(
      find.descendant(of: answer('Keep'), matching: find.byType(Spinner)),
      findsOne,
    );
    expect(
      find.descendant(of: answer('Keep'), matching: find.text('Keep')),
      findsOne,
    );
    await tester.tap(answer('Remove'));
    await tester.pump();
    gate.complete();
    await tester.pumpAndSettle();
    expect(fake.todoChanges.map((c) => c.op), ['keep']);
    await closeView(tester, d);
  }, variant: onMac);
}
