// The phone's Settings: what it's paired with, whole at every size, the
// notifications in each state, and Forget apart at the end. Forgetting:
// phone_test.dart; a flip of the switch: phone_push_test.dart.
import 'dart:typed_data';

import 'package:connectrpc/connect.dart';
import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/platform.dart';
import 'package:nushi/phone/settings_screen.dart';
import 'package:nushi/phone/subscription.dart';
import 'package:nushi/settings/remote.dart' show keyFingerprint;

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

/// A relay and a device with long names.
const _longRelay = 'wss://relay.greenhouses-and-gardens.example.com:8443/nushi';
const _longName = 'The potting shed’s old iPhone';

Future<Phone> _open(
  WidgetTester tester, {
  FakeDaemon? fake,
  Size size = const Size(390, 844),
  EdgeInsets insets = EdgeInsets.zero,
  double scale = 1,
  Brightness brightness = Brightness.dark,
  PushState push = PushState.off,
  bool long = false,
}) async {
  tester.platformDispatcher.textScaleFactorTestValue = scale;
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  final phone = await startPhone(
    tester,
    fake ?? FakeDaemon(inboxChats()),
    size: size,
    insets: insets,
    brightness: brightness,
    platform: PhonePlatform()
      ..push = push
      ..saved = {
        ...pairedRecord(),
        if (long) ...{'relay': _longRelay, 'name': _longName},
      },
    still: true,
  );
  await tester.pumpAndSettle();
  phone.push = push;
  await tester.tap(find.bySemanticsLabel('Settings'));
  await tester.pumpAndSettle();
  return phone;
}

/// A daemon whose computer doesn't answer.
FakeDaemon _away() =>
    FakeDaemon(inboxChats())
      ..answer = (input) => input is PingRequest
          ? throw ConnectException(
              Code.unavailable,
              'daemon unavailable',
              cause: Unreachable.mac,
            )
          : null;

/// [text] is shown whole, on the screen's [width], once scrolled to.
Future<void> _expectWhole(
  WidgetTester tester,
  String text,
  double width,
) async {
  final shown = find.text(text);
  expect(shown, findsOne, reason: text);
  await tester.ensureVisible(shown);
  await tester.pumpAndSettle();
  final box = tester.getRect(shown);
  expect(box.left, greaterThanOrEqualTo(0));
  expect(box.right, lessThanOrEqualTo(width));
  for (final p in tester.renderObjectList<RenderParagraph>(
    find.descendant(of: shown, matching: find.byType(RichText)),
  )) {
    expect(p.didExceedMaxLines, isFalse, reason: text);
  }
}

Future<void> _draw(WidgetTester tester, String name) =>
    render(tester, find.byType(PhoneApp), 'phone_settings_$name');

void main() {
  setUpAll(loadFonts);

  final fingerprint = keyFingerprint(Uint8List(32)..[0] = 9);

  for (final (name, size, scale) in const [
    ('390', Size(390, 844), 1.0),
    ('320', Size(320, 568), 1.0),
    ('320_x2', Size(320, 568), 2.0),
    ('side', Size(844, 390), 1.0),
  ]) {
    testWidgets('at $name: the relay, this device and the key are whole, a '
        'long one too, and each control is in reach', (tester) async {
      final phone = await _open(tester, size: size, scale: scale, long: true);
      for (final words in [
        'Connected',
        _longName,
        _longRelay,
        "Mac's key",
        fingerprint,
        'Notifications',
      ]) {
        await _expectWhole(tester, words, size.width);
      }
      expectTextInside(tester, size.width);
      await tester.ensureVisible(find.byType(Toggle));
      await tester.pumpAndSettle();
      expect(find.byType(Toggle).hitTestable(), findsOne);
      await tester.ensureVisible(find.text('Forget this Mac'));
      await tester.pumpAndSettle();
      expect(find.text('Forget this Mac').hitTestable(), findsOne);
      await endPhone(tester, phone);
    });
  }

  testWidgets('Forget is red, and apart from the rows over it', (tester) async {
    final phone = await _open(tester);
    final forget = find.widgetWithText(Button, 'Forget this Mac');
    expect(tester.widget<Button>(forget).kind, ButtonKind.destructive);
    expect(
      tester.getRect(forget).top - tester.getRect(find.byType(ListTile)).bottom,
      greaterThanOrEqualTo(32),
    );
    // Asked first, and Cancel keeps the pairing.
    await tester.tap(forget);
    await tester.pumpAndSettle();
    expect(find.text('Forget this Mac?'), findsOne);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(phone.platform.saved, isNotNull);
    expect(find.byType(SettingsScreen), findsOne);
    await endPhone(tester, phone);
  });

  for (final (push, says, flips) in [
    (PushState.off, 'Get notified when a chat finishes', true),
    (PushState.on, 'Notifications never include chat content.', true),
    (PushState.denied, 'Notifications are off for Nushi in the phone’s', false),
    (PushState.unsupported, 'once Nushi is on the Home Screen.', false),
  ]) {
    testWidgets('notifications ${push.name}: said, and the switch '
        '${flips ? 'flips' : 'is off'}', (tester) async {
      final phone = await _open(tester, push: push);
      expect(find.textContaining(says), findsOne);
      final toggle = tester.widget<Toggle>(find.byType(Toggle));
      expect(toggle.value, push == PushState.on);
      expect(toggle.onChanged, flips ? isNotNull : isNull);
      await endPhone(tester, phone);
    });
  }

  testWidgets('not connected: said, and the switch waits for it', (
    tester,
  ) async {
    final phone = await _open(tester, fake: _away());
    expect(find.text('Not connected'), findsOne);
    expect(find.text('Connect to the Mac to change this.'), findsOne);
    expect(tester.widget<Toggle>(find.byType(Toggle)).onChanged, isNull);
    await endPhone(tester, phone);
  });

  final (size: usual, insets: safe) = iPhones['390']!;
  final side = iPhones.values.firstWhere((s) => s.size.width > s.size.height);
  for (final (name, size, insets, scale, brightness, push, long) in [
    ('390_dark', usual, safe, 1.0, Brightness.dark, PushState.on, false),
    ('390_light', usual, safe, 1.0, Brightness.light, PushState.off, false),
    ('denied', usual, safe, 1.0, Brightness.light, PushState.denied, true),
    (
      '320',
      const Size(320, 568),
      const EdgeInsets.only(top: 20),
      1.0,
      Brightness.light,
      PushState.on,
      true,
    ),
    (
      '320_x2',
      const Size(320, 1400),
      const EdgeInsets.only(top: 20),
      2.0,
      Brightness.dark,
      PushState.on,
      true,
    ),
    ('side', side.size, side.insets, 1.0, Brightness.dark, PushState.on, true),
  ]) {
    renderTest('Settings, $name', (tester) async {
      final phone = await _open(
        tester,
        size: size,
        insets: insets,
        scale: scale,
        brightness: brightness,
        push: push,
        long: long,
      );
      await _draw(tester, name);
      await endPhone(tester, phone);
    });
  }

  renderTest('Settings, not connected', (tester) async {
    final phone = await _open(tester, fake: _away(), size: usual, insets: safe);
    await _draw(tester, 'away');
    await endPhone(tester, phone);
  });
}
