// Renders of the rows whose settings the daemon keeps in the settings
// file for a service of its own (ADR 0166's 2026-12-15 amendment):
// Remote access's Relay and the assistant's Offers, Changed while
// settings.json sets them, and Remote access on with no relay; and of
// the switches that joined on 2026-12-16: Remote access's own, and Start
// at login, which the system keeps.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/remote.dart' show remoteState;
import 'package:nushi/settings/settings.dart' show settingsMoved;

import 'fake_app_install.dart';
import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';
import 'settings_harness.dart';

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    for (final b in renderThemes) {
      renderTest('Remote access, its relay set in settings.json, $w, '
          '${b.name}', (tester) async {
        settingsMoved.value = true;
        final fake = settingsFake();
        fake.settingsValues['remote.relay'] = '"wss://relay.example.com"';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.remote,
          size: size,
          brightness: b,
        );
        expect(
          find.byKey(const ValueKey('setting-changed remote.relay')),
          findsOneWidget,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'settings_remote_relay_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);

      renderTest('Remote access on in settings.json, $w, ${b.name}', (
        tester,
      ) async {
        settingsMoved.value = true;
        final fake = settingsFake();
        fake.settingsValues['remote.enable'] = 'true';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.remote,
          size: size,
          brightness: b,
        );
        // As the daemon turns it on from the file.
        remoteState.value = remoteState.value!.deepCopy()
          ..on = true
          ..state = 'connected';
        await tester.pumpAndSettle();
        expect(
          find.byKey(const ValueKey('setting-changed remote.enable')),
          findsOneWidget,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'settings_remote_enable_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);

      renderTest('Start at login on in settings.json, $w, ${b.name}', (
        tester,
      ) async {
        settingsMoved.value = true;
        (native.install as FakeAppInstall).daemon = '/Applications/nushid';
        const channel = MethodChannel('nushi/login');
        final messenger =
            TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
              ..setMockMethodCallHandler(channel, (_) async => 'enabled');
        addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
        final fake = settingsFake();
        fake.settingsValues['startup.startAtLogin'] = 'true';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.general,
          size: size,
          brightness: b,
        );
        await tester.scrollUntilVisible(
          find.text('Start at login'),
          200,
          scrollable: find
              .ancestor(
                of: find.text('Sleep idle chats'),
                matching: find.byType(Scrollable),
              )
              .first,
        );
        await tester.pumpAndSettle();
        expect(
          find.byKey(const ValueKey('setting-changed startup.startAtLogin')),
          findsOneWidget,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'settings_general_start_at_login_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);

      renderTest('Remote access on with no relay set, $w, ${b.name}', (
        tester,
      ) async {
        settingsMoved.value = true;
        final d = await pumpSettingsApp(
          tester,
          settingsFake(),
          SettingsSection.remote,
          size: size,
          brightness: b,
        );
        remoteState.value = remoteState.value!.deepCopy()
          ..on = true
          ..relay = ''
          ..state = 'norelay'
          ..error = 'no relay is set';
        await tester.pumpAndSettle();
        expect(find.text('No relay is set'), findsOneWidget);
        await render(
          tester,
          find.byType(NushiApp),
          'settings_remote_norelay_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);

      renderTest('Assistant, Offers off in settings.json, $w, ${b.name}', (
        tester,
      ) async {
        settingsMoved.value = true;
        final fake = settingsFake()..assistantOn();
        fake.assistant = fake.assistant.deepCopy()..offersOff = true;
        fake.settingsValues['assistant.offers'] = 'false';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: b,
        );
        expect(
          find.byKey(const ValueKey('setting-changed assistant.offers')),
          findsOneWidget,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'settings_assistant_offers_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);
    }
  }
}
