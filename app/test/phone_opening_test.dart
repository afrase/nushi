// A chat opened on the phone with little room and no link: from the
// inbox's search, the keyboard still up as the chat comes in, every bar
// there is over it. What shows meanwhile keeps to the room there is and
// always says how the loading goes; Try again is there once the keyboard
// is down.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart' show apiFloor;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

const ({Size size, EdgeInsets insets}) _small = (
  size: Size(320, 568),
  insets: EdgeInsets.only(top: 20),
);
const ({Size size, EdgeInsets insets}) _side = (
  size: Size(844, 390),
  insets: EdgeInsets.only(left: 47, right: 47, bottom: 21),
);

/// The phone with its chats listed, then every bar up: the link down, an
/// old daemon, an update waiting.
Future<(Phone, FakeDaemon)> _start(
  WidgetTester tester,
  ({Size size, EdgeInsets insets}) screen,
) async {
  final fake = FakeDaemon(dailyChats())
    ..chatItems['run'] = [
      userSays('u', 'Water the ferns at seven'),
      agentSays('m', 'They get a minute each, at seven.'),
    ]
    ..answer = (input) =>
        input is PingRequest ? PingResponse(apiVersion: apiFloor - 1) : null;
  final phone = await startPhone(
    tester,
    fake,
    size: screen.size,
    insets: screen.insets,
    brightness: Brightness.light,
  );
  await tester.pumpAndSettle();
  fake.down = true;
  await phone.link!.check();
  await phone.link!.check();
  await tester.pumpAndSettle();
  return (phone, fake);
}

/// The words of a chat loading, all of them in the room its screen has.
void _saysLoading(WidgetTester tester, double bottom, String reason) {
  final words = find.descendant(
    of: find.byType(TranscriptSkeleton),
    matching: find.textContaining(RegExp('Loading the chat|trying again')),
  );
  expect(words, findsOne, reason: reason);
  final r = tester.getRect(words);
  final room = tester.getRect(find.byType(TranscriptSkeleton));
  expect(r.top, greaterThanOrEqualTo(room.top - 0.5), reason: reason);
  expect(r.bottom, lessThanOrEqualTo(room.bottom + 0.5), reason: reason);
  expect(room.bottom, lessThanOrEqualTo(bottom), reason: reason);
}

void main() {
  setUpAll(loadFonts);

  for (final (name, screen, visible, scale) in const [
    ('320', _small, 315.0, 1.0),
    ('320_x2.0', _small, 315.0, 2.0),
    ('landscape', _side, 187.0, 1.0),
    ('landscape_x1.6', _side, 187.0, 1.6),
  ]) {
    testWidgets('a match opened offline over the keyboard fits, frame by '
        'frame, then loads ($name)', (tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final (phone, fake) = await _start(tester, screen);
      final size = screen.size;
      await searchFor(tester, 'ferns');
      phone.platform.keyboard.value = size.height - visible;
      await tester.pumpAndSettle();
      final match = find.text('Water the ferns on a timer');
      await tester.ensureVisible(match);
      await tester.pumpAndSettle();
      await tester.tap(match);
      // The keyboard goes some frames after the field let go; an overflow
      // in any frame fails the test.
      for (var i = 0; i < 40; i++) {
        await tester.pump(const Duration(milliseconds: 16));
      }
      expect(find.byType(ChatScreen), findsOne);
      _saysLoading(tester, visible, 'over the keyboard');
      expect(find.byType(NotConnected).hitTestable(), findsOne);
      await render(tester, find.byType(PhoneApp), 'opening_keyboard_$name');

      for (final left in [0.6, 0.3, 0.0]) {
        phone.platform.keyboard.value = (size.height - visible) * left;
        await tester.pump(const Duration(milliseconds: 16));
        _saysLoading(tester, size.height, 'the keyboard $left up');
      }
      for (var i = 0; i < 20; i++) {
        await tester.pump(const Duration(milliseconds: 16));
      }
      // The words, and the way to try again.
      _saysLoading(tester, size.height, 'the keyboard down');
      final again = find.descendant(
        of: find.byType(ChatScreen),
        matching: find.text('Try again'),
      );
      await tester.ensureVisible(again);
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'opening_offline_$name');
      expectTextInside(tester, size.width);
      for (final bar in [ConnectionBar, OldDaemonBar]) {
        expectWordsWhole(tester, find.byType(bar, skipOffstage: false));
      }
      fake.down = false;
      await tester.tap(again);
      await tester.pumpAndSettle();
      expect(find.byType(TranscriptSkeleton), findsNothing);
      expect(find.byType(Transcript), findsOne);
      await endPhone(tester, phone, wait: const Duration(seconds: 40));
    });
  }

  testWidgets('the skeleton takes the room it’s given, whole shapes only, '
      'its words always there', (tester) async {
    final phone = await startPhone(tester, FakeDaemon(dailyChats()));
    final chat = phone.daemon!.chats['run']!;
    for (final scale in [1.0, 3.0]) {
      for (final height in [900.0, 400.0, 200.0, 90.0, 40.0, 12.0, 0.0]) {
        await tester.pumpWidget(
          themed(
            MediaQuery(
              data: MediaQueryData(textScaler: TextScaler.linear(scale)),
              child: Align(
                alignment: Alignment.topLeft,
                child: SizedBox(
                  width: 320,
                  height: height,
                  child: TranscriptSkeleton(chat),
                ),
              ),
            ),
          ),
        );
        expect(find.text('Loading the chat…'), findsOne);
        final room = tester.getRect(find.byType(TranscriptSkeleton));
        for (final e in find.byKey(TranscriptSkeleton.shape).evaluate()) {
          final r = tester.getRect(find.byElementPredicate((x) => x == e));
          expect(r.bottom, lessThanOrEqualTo(room.bottom), reason: '$height');
        }
        if (height >= (scale == 1 ? 40 : 200)) {
          final words = tester.getRect(find.text('Loading the chat…'));
          expect(words.bottom, lessThanOrEqualTo(room.bottom));
        }
      }
    }
    await endPhone(tester, phone);
  });
}
