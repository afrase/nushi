import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show FindChatFilesRequest, FindChatFilesResponse, ListTodoRequest;
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart' show stallFile;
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

const _stall = 'Renew the market stall permit';
const _coupons = 'Fix the coupon rounding on the bakery site';

/// The list in every state, [stallFile] in the assistant's home, and the
/// coupon item with notes under its chat's quote.
FakeDaemon _detailFake() {
  final f = todoFake()
    ..on(
      (input) => switch (input) {
        FindChatFilesRequest(:final paths) => FindChatFilesResponse(
          found: paths.where((p) => p == stallFile),
        ),
        _ => null,
      },
    );
  f.todoEntries.firstWhere((e) => e.text == _coupons)
    ..fromChat = 'c'
    ..body =
        'The odd prices are the loaves at 3.35 and 4.15.\n\n'
        '- Round each line, then the total\n'
        '- Keep the receipt layout\n\n'
        '## Results\n\n'
        'Result 2026-10-28: the rounding is in the total, not the lines.';
  return f;
}

/// Opens the row of [text] and its notes' box.
Future<void> _editNotes(WidgetTester tester, String text) async {
  await tester.tap(find.text(text));
  await tester.pumpAndSettle();
  await tester.tap(inTodoRow(text, find.widgetWithText(Button, 'Edit')));
  await tester.pumpAndSettle();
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

  // An item opened: its notes as Markdown, a file there linked and one
  // that isn't plain.
  _renders('detail', (tester, _) async {
    await tester.tap(find.text(_stall));
    await tester.pumpAndSettle();
  }, fake: _detailFake);

  // A chat-added item: the chat's quote, then the user's notes.
  _renders('detail_quote', (tester, _) async {
    await tester.tap(find.text(_coupons));
    await tester.pumpAndSettle();
  }, fake: _detailFake);

  _renders('detail_editing', (tester, _) async {
    await _editNotes(tester, _stall);
  }, fake: _detailFake);

  // A save refused: the notes changed while the box was open.
  _renders('detail_changed', (tester, fake) async {
    await _editNotes(tester, _stall);
    await tester.enterText(
      inTodoRow(_stall, find.byType(TextField)),
      'Bring the receipt and the stall number, B14.',
    );
    fake.setTodoBody(
      fake.todoEntries.firstWhere((e) => e.text == _stall),
      'The office says the form comes by post this week.',
    );
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Button, 'Save'));
    await tester.pumpAndSettle();
  }, fake: _detailFake);

  _renders('row_menu', (tester, _) async {
    await _menu(tester, 'Renew the market stall permit');
  });

  _renders('editing', (tester, _) async {
    await _menu(tester, 'Order 20 kg of rye flour');
    await tester.tap(find.text('Edit title'));
    await tester.pumpAndSettle();
  });

  // A row ticked, the others not: Undo in its own slot.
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
    await tester.tap(find.text('Someday').last);
    await tester.pumpAndSettle();
    await _menu(tester, 'Pay the flour invoice');
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
  });

  _renders(
    'empty',
    (tester, _) async {},
    fake: () => todoFake()..todoEntries = [],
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
