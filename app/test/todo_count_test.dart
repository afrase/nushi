import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart';

// The sidebar's Assistant row counts today's three still open: a muted
// number, none at 0, none from a daemon without the list.

/// The count on the Assistant row.
const ValueKey<String> _count = ValueKey('todo-picks-left');

void main() {
  setUpAll(loadFonts);

  testWidgets('the Assistant row counts today’s three left, and only '
      'those', (tester) async {
    final fake = todoFake();
    final d = await openTodo(tester, fake: fake);
    expect(tester.widget<Text>(find.byKey(_count)).data, '3');
    expect(find.byTooltip("3 of today's three left"), findsOne);
    await tester.tap(todoTick('Send Rosa the sourdough order numbers'));
    await tester.pumpAndSettle();
    expect(tester.widget<Text>(find.byKey(_count)).data, '2');
    for (final e in fake.todoEntries.where((e) => e.group == 'today')) {
      e
        ..group = 'next'
        ..today = '';
    }
    fake.sendTodoChanged();
    await tester.pumpAndSettle();
    expect(find.byKey(_count), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('below API 173: no count, nothing listed', (tester) async {
    final fake = todoFake()..api = todoApi - 1;
    final d = await openTodo(tester, fake: fake);
    expect(find.byKey(_count), findsNothing);
    expect(fake.todoLists, 0);
    await closeView(tester, d);
  }, variant: onMac);
}
