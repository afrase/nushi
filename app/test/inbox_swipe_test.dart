import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

Future<void> _swipe(WidgetTester tester, Finder row, [double dx = -180]) async {
  await tester.drag(row, Offset(dx, 0));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a full swipe only reveals actions. Pin and Unpin share the '
      'computer’s order, including chats that need you', (tester) async {
    final fake = FakeDaemon(inboxChats());
    final phone = await startInbox(tester, fake);
    await _swipe(tester, find.byType(ChatRow).first, -340);
    expect(find.text('Archive'), findsOne);
    expect(find.byType(ChatScreen), findsNothing);
    expect(fake.calls.whereType<ArchiveChatRequest>(), isEmpty);
    final pins = fake.calls.whereType<PinChatsRequest>();
    expect(pins, isEmpty);
    await tester.tap(find.text('Pin'));
    await tester.pumpAndSettle();
    expect(pins.single.chatIds, ['idle', 'allow', 'done', 'run']);
    expect(find.text('Archive'), findsNothing);

    await pickTab(tester, 'Pinned');
    expect(restShown(tester), ['idle', 'done', 'run']);
    await _swipe(tester, find.byType(ChatRow).last);
    await tester.tap(find.text('Unpin'));
    await tester.pumpAndSettle();
    expect(pins.last.chatIds, ['idle', 'allow', 'done']);
    expect(restShown(tester), ['idle', 'done']);
    await endPhone(tester, phone);
  });

  testWidgets('Archive from Needs you still asks about running terminals', (
    tester,
  ) async {
    final fake = FakeDaemon(inboxChats())
      ..answer = (input) => input is ListTerminalsRequest
          ? ListTerminalsResponse(
              terminals: [Terminal(id: 't', program: 'serve')],
            )
          : null;
    final phone = await startInbox(tester, fake);
    await _swipe(tester, find.byType(NeedsRow).last);
    expect(find.text('Unpin'), findsOne);
    await tester.tap(find.text('Archive'));
    await tester.pumpAndSettle();
    expect(find.text('Archive the chat?'), findsOne);
    final archives = fake.calls.whereType<ArchiveChatRequest>();
    expect(archives, isEmpty);
    await tester.tap(find.widgetWithText(Button, 'Archive'));
    await tester.pumpAndSettle();
    expect(archives.single.chatId, 'allow');
    expect(archives.single.archived, isTrue);
    await endPhone(tester, phone);
  });

  testWidgets('a short drag snaps back, only one chat stays open, and a '
      'right swipe or tap closes it', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await startPhone(tester, fake);
    await tester.pumpAndSettle();
    await _swipe(tester, find.text('Assistant'));
    expect(find.text('Archive'), findsNothing);
    final row = find.byType(NeedsRow).first;
    await _swipe(tester, row, -40);
    expect(find.text('Archive'), findsNothing);
    await _swipe(tester, row, -105);
    expect(find.text('Pin'), findsOne);
    await _swipe(tester, find.byType(NeedsRow).last);
    expect(find.text('Pin'), findsNothing);
    expect(find.text('Unpin'), findsOne);
    await _swipe(tester, find.text('Unpin'), 140);
    expect(find.text('Archive'), findsNothing);
    await _swipe(tester, row);
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.text('Archive'), findsNothing);
    expect(find.byType(ChatScreen), findsNothing);
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.byType(ChatScreen), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('vertical scrolling closes the buttons and scrolls normally', (
    tester,
  ) async {
    final fake = FakeDaemon([
      for (var i = 0; i < 25; i++) chat('c$i', 'claude', 'Plan $i', age: i),
    ]);
    final phone = await startInbox(tester, fake);
    await _swipe(tester, find.byType(ChatRow).at(4));
    await tester.drag(find.text('Pin'), const Offset(4, -90));
    await tester.pumpAndSettle();
    expect(inboxScroll(tester).position.pixels, greaterThan(0));
    expect(find.text('Archive'), findsNothing);
    expect(fake.calls.whereType<PinChatsRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('a search result keeps its title visible with large text', (
    tester,
  ) async {
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final phone = await startPhone(
      tester,
      FakeDaemon(inboxChats()),
      size: const Size(320, 844),
    );
    await tester.pumpAndSettle();
    await searchFor(tester, 'spring');
    await _swipe(tester, find.byType(NeedsRow));
    final title = tester.getTopLeft(find.text('Plan the spring beds'));
    expect(title.dx, greaterThan(0));
    expect(title.dx, lessThan(tester.getTopLeft(find.text('Pin')).dx));
    expect(find.text('Archive').hitTestable(), findsOne);
    await render(tester, find.byType(PhoneApp), 'swipe_large');
    await endPhone(tester, phone);
  });

  for (final MapEntry(key: name, value: screen) in iPhones.entries) {
    for (final b in renderThemes) {
      testWidgets('swipe actions fit at $name (${b.name})', (tester) async {
        final phone = await startPhone(
          tester,
          FakeDaemon(dailyChats()),
          size: screen.size,
          insets: screen.insets,
          brightness: b,
        );
        await tester.pumpAndSettle();
        await _swipe(tester, find.byType(ChatRow).first);
        expectTextInside(tester, screen.size.width);
        expect(find.text('Pin').hitTestable(), findsOne);
        expect(find.text('Archive').hitTestable(), findsOne);
        await render(tester, find.byType(PhoneApp), 'swipe_${name}_${b.name}');
        await endPhone(tester, phone);
      });
    }
  }
}
