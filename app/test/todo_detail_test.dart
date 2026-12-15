import 'package:flutter_test/flutter_test.dart';
import 'package:markdown_view/markdown_view.dart' show FileLink;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart';
import 'todo_fixture_app.dart';

// A To do item opened in place: its summary on the row; its detail with
// the due date, a chat's quote, its notes and their links, Chat about
// this.

const _stall = 'Renew the market stall permit';
const _coupons = 'Fix the coupon rounding on the bakery site';
const _rye = 'Order 20 kg of rye flour';

/// The fake with [stallFile] in the assistant's home and nothing else.
FakeDaemon _fake() => todoFake()
  ..on(
    (input) => switch (input) {
      FindChatFilesRequest(:final paths) => FindChatFilesResponse(
        found: paths.where((p) => p == stallFile),
      ),
      _ => null,
    },
  );

/// Opens the detail of the row of [text].
Future<void> _open(WidgetTester tester, String text) async {
  await tester.tap(find.text(text));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a row shows its summary; its detail: the due date, the '
      'notes with a link to a file in the home, Chat about this', (
    tester,
  ) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    expect(inTodoRow(_stall, find.text(stallSummary)), findsOne);
    // No summary, no second line.
    expect(
      inTodoRow(_rye, find.textContaining('rye')).evaluate(),
      hasLength(1),
    );
    await _open(tester, _stall);
    expect(inTodoRow(_stall, find.text('Due Mon 26 Oct')), findsOne);
    expect(inTodoRow(_stall, find.text('Notes')), findsOne);
    expect(inTodoRow(_stall, find.textContaining('rang the office')), findsOne);
    // The file there links; the one not there, and nothing outside the
    // home, is asked or linked.
    final asks = fake.calls.whereType<FindChatFilesRequest>().toList();
    expect(asks.last.chatId, assistantChatId);
    expect(asks.last.paths.toSet(), {stallFile, 'notes/permit-2025.md'});
    expect(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'stall-permit.md')),
      findsOne,
    );
    expect(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'permit-2025.md')),
      findsNothing,
    );
    await tester.tap(
      inTodoRow(_stall, find.widgetWithText(FileLink, 'stall-permit.md')),
    );
    await tester.pumpAndSettle();
    expect(d.assistantChat!.files.shown.value?.path, stallFile);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a chat-added item shows its quote under From the chat, '
      'read only, and no notes yet; Chat about this opens its focus chat', (
    tester,
  ) async {
    final fake = _fake();
    final d = await openTodo(tester, fake: fake);
    await _open(tester, _coupons);
    expect(inTodoRow(_coupons, find.text('From the chat')), findsWidgets);
    expect(inTodoRow(_coupons, find.text(couponsQuote)), findsWidgets);
    expect(inTodoRow(_coupons, find.text('No notes yet.')), findsOne);
    expect(inTodoRow(_coupons, find.text('bakery-site')), findsOne);
    await tester.tap(
      inTodoRow(_coupons, find.widgetWithText(Button, 'Chat about this')),
    );
    await tester.pumpAndSettle();
    expect(fake.todoFocusAsks, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);
}
