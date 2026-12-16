// The daemon's services' switches in the settings file (ADR 0166's
// amendment of 2026-12-16): their rows keep their own calls, which the
// daemon writes into the file, and are marked as the file sets them; with
// a daemon before `settingsAllApi` they have no marks.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart' show settingsAllApi;

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

/// Settings at [section] on [fake], tall enough for every row.
Future<Daemon> _show(
  WidgetTester tester,
  FakeDaemon fake,
  SettingsSection section,
) async {
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, section, size: const Size(1000, 2400));
  return d;
}

Finder _changed(String id) => find.byKey(ValueKey('setting-changed $id'));
Finder _more(String id) => find.byKey(ValueKey('setting-more $id'));

void main() {
  setUpAll(loadFonts);

  testWidgets('Remote access on in settings.json marks its row Changed', (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    fake.settingsValues['remote.enable'] = 'true';
    final d = await _show(tester, fake, SettingsSection.remote);
    expect(_changed('remote.enable'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon before settingsAllApi: the switch has no marks, the '
      'relay keeps its', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake()
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsAllApi - 1)
            : null,
      );
    fake.settingsValues['remote.enable'] = 'true';
    final d = await _show(tester, fake, SettingsSection.remote);
    expect(_more('remote.enable'), findsNothing);
    expect(_changed('remote.enable'), findsNothing);
    expect(_more('remote.relay'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the assistant's rows are marked as settings.json sets them", (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake()..assistantOn(agent: 'codex');
    fake.settingsValues
      ..['assistant.enable'] = 'true'
      ..['assistant.agent'] = '"codex"';
    final d = await _show(tester, fake, SettingsSection.assistant);
    expect(_changed('assistant.agent'), findsOneWidget);
    expect(_changed('assistant.enable'), findsOneWidget, reason: 'Turn off');
    await closeView(tester, d);

    fake.assistantOff();
    final off = await _show(tester, fake, SettingsSection.assistant);
    expect(_more('assistant.enable'), findsOneWidget, reason: 'Turn on');
    await closeView(tester, off);
  }, variant: onMac);

  testWidgets('the Turn on sheet picks the agent settings.json names', (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    fake.settingsValues['assistant.agent'] = '"codex"';
    final d = await _show(tester, fake, SettingsSection.assistant);
    await tester.tap(find.byKey(const ValueKey('assistant-turn-on-open')));
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('assistant-agent')),
        matching: find.text('Codex'),
      ),
      findsOneWidget,
    );
    await tester.tapAt(Offset.zero); // the sheet closes
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);
}
