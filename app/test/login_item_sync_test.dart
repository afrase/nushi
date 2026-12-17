// Start at login as a setting of the settings file (ADR 0166's amendment
// of 2026-12-16): the app gives the system's login item the file's value,
// and a change made in the system's settings comes back into the file.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/daemon/login_item_sync.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show SettingsEdit;
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart' show settingsWriteAfter;

import 'fake_daemon.dart';
import 'harness.dart';

void main() {
  const channel = MethodChannel('nushi/login');
  late List<MethodCall> calls;
  late String system;

  setUp(() {
    calls = [];
    system = 'notRegistered';
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, (call) async {
          calls.add(call);
          if (call.method == 'set') {
            system = call.arguments == true ? 'enabled' : 'notRegistered';
          }
          return system;
        });
    addTearDown(loginItemSync.stop);
  });
  tearDown(
    () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null),
  );

  List<Object?> sets() => [
    for (final c in calls)
      if (c.method == 'set') c.arguments,
  ];

  test('a login item on before the file had it is taken in once', () async {
    system = 'enabled';
    loginItemSync.start();
    await loginItemSync.look();
    expect(startAtLogin.value, isTrue);
    expect(loginItemSeen.value, isTrue);
    expect(sets(), isEmpty, reason: 'the system already has it');
  });

  test('the setting on at the first look turns the login item on', () async {
    startAtLogin.value = true; // from the file, before the first look
    loginItemSync.start();
    await loginItemSync.look();
    expect(sets(), [true]);
    expect(loginItemSeen.value, isTrue);
  });

  test("a change made in the system's settings comes back into the "
      'setting; one of the setting goes to the system', () async {
    system = 'enabled';
    loginItemSync.start();
    await loginItemSync.look();
    system = 'notRegistered'; // turned off in System Settings
    await loginItemSync.look();
    expect(startAtLogin.value, isFalse);
    expect(sets(), isEmpty);

    startAtLogin.value = true; // a hand edit of the file, say
    await loginItemSync.look(); // after the step the change asked for
    expect(sets(), [true]);
    expect(loginItemSeen.value, isTrue);
    startAtLogin.value = true;
    await loginItemSync.look();
    expect(sets(), [true], reason: 'nothing to give');
  });

  testWidgets("a login item turned off in the system's settings, seen "
      "before the daemon's first answer, goes into the file and stays off", (
    tester,
  ) async {
    settingsMoved.value = true;
    startAtLogin.value = true; // app.json's, as the file had it
    loginItemSeen.value = true;
    final fake = FakeDaemon([])
      ..settingsValues['startup.startAtLogin'] = 'true'
      ..down = true;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    expect(d.daemonApi, 0);
    system = 'notRegistered'; // turned off in System Settings
    loginItemSync.start(); // its first look
    await tester.pump();
    await tester.pump();
    expect(startAtLogin.value, isFalse);

    fake.down = false;
    await tester.pump(const Duration(seconds: 3));
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(startAtLogin.value, isFalse);
    expect(fake.settingsValues['startup.startAtLogin'], 'false');
    expect(sets(), isEmpty, reason: 'the login item stays off');
  });

  testWidgets('a hand edit of settings.json reaches the login item, and the '
      "row's switch reaches the file", (tester) async {
    settingsMoved.value = true;
    loginItemSync.start();
    final fake = FakeDaemon([]);
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pumpWidget(themed(const StartAtLogin()));
    await tester.pump();
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isFalse);

    fake.settingsValues['startup.startAtLogin'] = 'true';
    fake.settingsChanged();
    await tester.pump();
    await tester.pump();
    expect(startAtLogin.value, isTrue);
    expect(sets(), [true]);
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isTrue);
    expect(
      find.byKey(const ValueKey('setting-changed startup.startAtLogin')),
      findsOneWidget,
    );

    await tester.tap(find.byType(Toggle));
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(sets(), [true, false]);
    expect(
      fake.settingsEdits.last.edits.single,
      SettingsEdit(key: 'startup.startAtLogin', value: 'false'),
    );
  });
}
