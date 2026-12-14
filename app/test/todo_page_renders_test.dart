import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ListTodoRequest;
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture_app.dart';

// The To do page drawn whole, to look at (make renders): each of its
// states at 1700 and 720 wide, dark and light.

/// Draws the page as [scene] leaves it, at each size and theme, as
/// `<name>_<width>_<theme>.png`.
void _renders(
  String name,
  Future<void> Function(WidgetTester tester, FakeDaemon fake) scene, {
  FakeDaemon Function()? fake,
  bool settle = true,
}) {
  for (final b in Brightness.values) {
    for (final w in [1700.0, 720.0]) {
      final at = '${w.toInt()}_${b.name}';
      renderTest('$name $at', (tester) async {
        final f = (fake ?? todoFake)();
        final d = await openTodo(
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

/// Opens the ⋯ of the row of [text].
Future<void> _menu(WidgetTester tester, String text) async {
  await tester.tap(inTodoRow(text, find.byType(IconTap)));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  _renders('page', (tester, _) async {});

  _renders('page_open', (tester, _) async {
    todoFoldsOpen.addAll([
      TodoSection.waiting,
      TodoSection.later,
      TodoSection.done,
    ]);
    // The folds open as the page builds again.
    await tester.tap(find.text('Waiting'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Waiting'));
    await tester.pumpAndSettle();
  });

  _renders('selected', (tester, _) async {
    await tester.tap(
      inTodoRow('Renew the market stall permit', find.text('3 days late')),
    );
    await tester.pumpAndSettle();
  });

  _renders('row_menu', (tester, _) async {
    await _menu(tester, 'Renew the market stall permit');
    await tester.tap(find.text('Later'));
    await tester.pumpAndSettle();
  });

  _renders('editing', (tester, _) async {
    await tester.tap(find.text('Order 20 kg of rye flour'));
    await tester.pumpAndSettle();
  });

  // One of Today's rows ticked, the others not: Undo in its own slot,
  // Open where it was.
  _renders('ticked', (tester, _) async {
    await tester.tap(todoTick('Send Rosa the sourdough order numbers'));
    await tester.pumpAndSettle();
  });

  // A project item's ⋯, with New chat in its project.
  _renders('project_menu', (tester, _) async {
    await _menu(tester, 'Fix the coupon rounding on the bakery site');
  });

  _renders('after_presses', (tester, _) async {
    await tester.enterText(
      find.byKey(const ValueKey('todo-capture')),
      'Ask Ivy about Saturday cover',
    );
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    await tester.tap(todoTick('Send Rosa the sourdough order numbers'));
    await tester.pumpAndSettle();
    await _menu(tester, 'Order 20 kg of rye flour');
    await tester.tap(find.text('Later'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Tomorrow').last);
    await tester.pumpAndSettle();
    await _menu(tester, 'Pay the flour invoice');
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
  });

  _renders('stale_removed', (tester, _) async {
    await tester.tap(
      find.descendant(
        of: find.byKey(const ValueKey('todo-question')),
        matching: find.widgetWithText(Button, 'Remove'),
      ),
    );
    await tester.pumpAndSettle();
  });

  _renders(
    'empty',
    (tester, _) async {},
    fake: () => todoFake()
      ..todoEntries = []
      ..todoQuestion = null,
  );

  _renders(
    'loading',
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
    'failed',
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
    'held',
    (tester, _) async {},
    fake: () => todoFake()..todoProblem = 'The home is moving.',
  );
}
