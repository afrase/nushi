// Renders of the rows whose settings the daemon keeps in the settings
// file for a service of its own (ADR 0166's 2026-12-15 amendment):
// Remote access's Relay, Changed while settings.json sets it, and
// Remote access on with no relay.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/remote.dart' show remoteState;
import 'package:nushi/settings/settings.dart' show settingsMoved;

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
    }
  }
}
