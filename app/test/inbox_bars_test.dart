// The phone's inbox with little room: a phone on its side, a small one and
// large text, with the keyboard up and every bar there is (the link down,
// an old daemon, an update waiting). The chats can still be reached, and
// what the link says is there to read.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart' show apiFloor;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/keyboard.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

const _old = 'Open Nushi on your Mac to update its daemon';
const _update = 'Nushi was updated';
const _down = "Can't reach your Mac";

/// The phone with every bar up.
Future<(Phone, FakeDaemon)> _start(
  WidgetTester tester,
  Size size, {
  EdgeInsets? insets,
  bool still = true,
}) async {
  final fake = FakeDaemon(dailyChats())
    ..answer = (input) =>
        input is PingRequest ? PingResponse(apiVersion: apiFloor - 1) : null;
  final phone = await startPhone(
    tester,
    fake,
    size: size,
    insets: insets,
    brightness: Brightness.light,
    still: still,
  );
  await tester.pumpAndSettle();
  phone.platform.updateReady.value = true;
  fake.down = true;
  await phone.link!.check();
  await phone.link!.check();
  await tester.pumpAndSettle();
  return (phone, fake);
}

/// The keyboard up, leaving [visible] of [size]'s height.
Future<void> _keyboard(
  WidgetTester tester,
  Phone phone,
  Size size,
  double visible,
) async {
  phone.platform.keyboard.value = keyboardInset(
    appBottom: size.height,
    viewportTop: 0,
    viewportHeight: visible,
  );
  await tester.pumpAndSettle();
}

/// Scrolls the one match into view.
Future<void> _reach(WidgetTester tester) async {
  final match = find.text('Water the ferns on a timer');
  final list = find.descendant(
    of: find.byType(CustomScrollView),
    matching: find.byType(Scrollable),
  );
  await tester.scrollUntilVisible(match, 60, scrollable: list.first);
  await tester.ensureVisible(match);
  await tester.pumpAndSettle();
}

Future<void> _end(WidgetTester tester, Phone phone) =>
    endPhone(tester, phone, wait: const Duration(seconds: 40));

void main() {
  setUpAll(loadFonts);

  for (final (name, size, insets, visible, scale) in const [
    (
      'landscape',
      Size(844, 390),
      EdgeInsets.only(left: 47, right: 47, bottom: 21),
      187.0,
      1.0,
    ),
    (
      'landscape_x1.6',
      Size(844, 390),
      EdgeInsets.only(left: 47, right: 47, bottom: 21),
      187.0,
      1.6,
    ),
    ('320', Size(320, 568), EdgeInsets.only(top: 20), 315.0, 1.0),
    ('320_x2.0', Size(320, 568), EdgeInsets.only(top: 20), 315.0, 2.0),
  ]) {
    testWidgets('with every bar up a search’s match is reached and opens '
        '($name)', (tester) async {
      tester.platformDispatcher.textScaleFactorTestValue = scale;
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      final (phone, fake) = await _start(tester, size, insets: insets);
      // The bars at the top of the list, each there to read.
      for (final words in [_down, _old, _update]) {
        expect(find.text(words, skipOffstage: false), findsOne);
      }
      await searchFor(tester, 'ferns');
      await _keyboard(tester, phone, size, visible);

      expect(tester.getRect(find.byType(TextField)).bottom, lessThan(visible));
      expect(find.text('Not connected').hitTestable(), findsOne);
      expect(find.text(_down, skipOffstage: false), findsNothing);
      expect(find.text(_old, skipOffstage: false), findsNothing);
      expect(find.text(_update, skipOffstage: false), findsNothing);
      final list = tester.getRect(find.byType(CustomScrollView));
      expect(list.height, greaterThan(90), reason: 'room for a row');
      await render(tester, find.byType(PhoneApp), 'inbox_bars_$name');

      await _reach(tester);
      final row = tester.getRect(find.text('Water the ferns on a timer'));
      expect(row.top, greaterThanOrEqualTo(list.top - 0.5));
      expect(row.bottom, lessThanOrEqualTo(visible));
      expectTextInside(tester, size.width);
      // The keyboard gone, the bars are back, and the match opens.
      await _keyboard(tester, phone, size, size.height);
      for (final words in [_down, _old, _update]) {
        expect(find.text(words, skipOffstage: false), findsOne);
      }
      // Connected again, so the chat has something to load.
      fake.down = false;
      await phone.link!.check(user: true);
      await tester.pumpAndSettle();
      await _reach(tester);
      await tester.tap(find.text('Water the ferns on a timer'));
      await tester.pumpAndSettle();
      expect(find.byType(ChatScreen), findsOne);
      await _end(tester, phone);
    });
  }

  testWidgets('a search closed over the keyboard keeps to the room above it '
      'until the keyboard is down', (tester) async {
    const size = Size(320, 568);
    const visible = 315.0;
    final (phone, _) = await _start(
      tester,
      size,
      insets: const EdgeInsets.only(top: 20),
      still: false,
    );
    await searchFor(tester, 'ferns');
    await _keyboard(tester, phone, size, visible);
    await tester.tap(find.bySemanticsLabel('Close search'));
    // The browser says the keyboard is going some frames after the field
    // lets go: an overflow in any of them fails the test.
    for (var i = 0; i < 20; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      expect(find.byType(InboxBar), findsNothing);
      expect(find.text('Not connected').hitTestable(), findsOne);
      expect(find.text(_down, skipOffstage: false), findsNothing);
      final list = tester.getRect(find.byType(CustomScrollView));
      expect(list.height, greaterThan(90), reason: 'frame $i');
      expect(list.bottom, lessThanOrEqualTo(visible));
    }
    expect(find.byType(TextField), findsNothing);
    await render(tester, find.byType(PhoneApp), 'inbox_bars_closing_320');

    await _keyboard(tester, phone, size, size.height);
    expect(find.byType(InboxBar), findsOne);
    for (final words in [_down, _old, _update]) {
      expect(find.text(words, skipOffstage: false), findsOne);
    }
    expect(tester.getRect(find.byType(InboxBar)).bottom, size.height);
    await _end(tester, phone);
  });

  testWidgets('on its side, the header and the bar at the bottom going in '
      'one step leave the matches and the field as they were', (tester) async {
    const size = Size(844, 390);
    final phone = await startPhone(
      tester,
      FakeDaemon([
        for (var i = 0; i < 60; i++) chat('c$i', 'claude', 'Row $i', age: i),
      ]),
      size: size,
      insets: const EdgeInsets.only(left: 47, right: 47, bottom: 21),
      still: true,
    );
    await tester.pumpAndSettle();
    await searchFor(tester, 'row');
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -900));
    await tester.pumpAndSettle();
    final list = inboxScroll(tester);
    final read = list.position.pixels;
    expect(read, greaterThan(500));
    final field = tester.state<EditableTextState>(find.byType(EditableText));

    // Under and over what a screen drops its header for, both ways.
    for (final visible in [187.0, size.height, 215.0, 187.0, 215.0, 390.0]) {
      phone.platform.keyboard.value = size.height - visible;
      await tester.pump();
      expect(
        find.text('Chats'),
        visible < 200 ? findsNothing : findsOne,
        reason: '$visible',
      );
      expect(inboxScroll(tester), same(list), reason: '$visible');
      expect(list.position.pixels, read, reason: '$visible');
      expect(
        tester.state(find.byType(EditableText)),
        same(field),
        reason: '$visible',
      );
      expect(field.widget.focusNode.hasFocus, isTrue, reason: '$visible');
      expect(field.textEditingValue.text, 'row');
      await tester.pumpAndSettle();
      expect(list.position.pixels, read, reason: '$visible, settled');
    }
    await endPhone(tester, phone);
  });

  testWidgets('with room the bars stay under the header as the list '
      'scrolls, the keyboard up or not', (tester) async {
    const size = Size(390, 844);
    final (phone, _) = await _start(tester, size);
    final bars = find.byType(ConnectionBar);
    final at = tester.getRect(bars);
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -200));
    await tester.pumpAndSettle();
    expect(tester.getRect(bars), at);
    expect(
      find.ancestor(of: bars, matching: find.byType(CustomScrollView)),
      findsNothing,
    );
    await searchFor(tester, 'seed');
    await _keyboard(tester, phone, size, 506);
    for (final words in [_down, _old, _update]) {
      expect(find.text(words).hitTestable(), findsOne);
    }
    await _keyboard(tester, phone, size, size.height);
    await _end(tester, phone);
  });
}
