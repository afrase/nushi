// Settings › Open in… (ADR 0166): the settings file opens in the user's
// editor or shows in Finder, from the title of each page whose rows it
// keeps; and the toasts a broken file brings.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';

import 'fake_daemon.dart';
import 'fake_desktop.dart';
import 'harness.dart';
import 'settings_harness.dart';

/// The Mac app with Settings open on [section], [size] wide, in [b].
Future<(FakeDaemon, Daemon)> _app(
  WidgetTester tester, {
  SettingsSection section = SettingsSection.general,
  Size size = const Size(1700, 1000),
  Brightness b = Brightness.dark,
}) async {
  settingsMoved.value = true;
  viewport(tester, size, brightness: b);
  final fake = settingsFake();
  final d = await fake.connect(tester)
    ..openSettings(section: section);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return (fake, d);
}

final Finder _openIn = find.byKey(const ValueKey('settings-file-open-in'));

/// The menu's row that opens the file in the user's editor.
final Finder _editor = find.textContaining('Your editor', findRichText: true);

void main() {
  setUpAll(loadFonts);

  testWidgets('each page of the file has Open in…, which makes a missing '
      'file and opens it in your editor, or shows it in Finder', (
    tester,
  ) async {
    final (fake, d) = await _app(tester);
    for (final s in [
      SettingsSection.general,
      SettingsSection.appearance,
      SettingsSection.terminal,
      SettingsSection.history,
      SettingsSection.github,
      SettingsSection.logs,
    ]) {
      d.openSettings(section: s);
      await tester.pumpAndSettle();
      expect(_openIn, findsOneWidget, reason: s.name);
    }
    d.openSettings(section: SettingsSection.remote);
    await tester.pumpAndSettle();
    expect(_openIn, findsNothing, reason: 'remote access is no setting');

    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();
    await tester.tap(_openIn);
    await tester.pumpAndSettle();
    expect(_editor, findsOneWidget);
    expect(find.text('Show in Finder'), findsOneWidget);
    await tester.tap(_editor);
    await tester.pumpAndSettle();
    expect(fake.settingsEdits.single.edits, isEmpty, reason: 'made, empty');
    await tester.tap(_openIn);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Show in Finder'));
    await tester.pumpAndSettle();
    expect(fakeDesktop(), [
      ['-t', '/data/User/settings.json'],
      ['-R', '/data/User/settings.json'],
    ]);
    expect(fake.settingsEdits, hasLength(1), reason: 'made once');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon before the settings file has no Open in…', (
    tester,
  ) async {
    viewport(tester, const Size(1200, 900));
    final fake = FakeDaemon([])
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsFileApi - 1)
            : null,
      );
    // Settings alone: the whole app shows only its Restart screen for a
    // daemon older than it, where nothing would be found either way.
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.general);
    expect(find.text('Sleep idle chats'), findsOneWidget);
    expect(_openIn, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    testWidgets('renders, $w', (tester) async {
      final (fake, d) = await _app(tester, size: size);
      expect(tester.takeException(), isNull);
      expectTextInside(tester, size.width);
      final button = tester.getRect(_openIn);
      expect(button.right, lessThanOrEqualTo(size.width - 32));
      await tester.tap(_openIn);
      await tester.pumpAndSettle();
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_open_in_$w');
      // The menu shut by a click on the page, Settings left open.
      await tester.tapAt(tester.getCenter(find.text('Notifications')));
      await tester.pumpAndSettle();
      expect(find.text('Show in Finder'), findsNothing);
      expect(_openIn, findsOneWidget);

      // A broken save noticed, then a row's change it refuses.
      fake
        ..settingsBrokenAt = 4
        ..settingsChanged();
      await tester.pump();
      await tester.pumpAndSettle();
      expect(
        find.text(
          'settings.json has an error on line 4, so the last good '
          'settings are used',
        ),
        findsOneWidget,
      );
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_broken_$w');
      enterStartsLine.value = true;
      await tester.pump();
      await tester.pumpAndSettle();
      expect(enterStartsLine.value, isFalse);
      expect(
        find.text("settings.json has an error on line 4, so it wasn't changed"),
        findsOneWidget,
      );
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_refused_$w');

      // Fixed, then a folder in the file's place: why, with no line.
      fake
        ..settingsBrokenAt = null
        ..settingsChanged();
      await tester.pump();
      await tester.pumpAndSettle();
      fake
        ..settingsUnreadable = "it isn't a plain file"
        ..settingsChanged();
      await tester.pump();
      await tester.pumpAndSettle();
      expect(
        find.text(
          "settings.json can't be read (it isn't a plain file), so the last "
          'good settings are used',
        ),
        findsOneWidget,
      );
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_unreadable_$w');
      await closeView(tester, d);
    }, variant: onMac);
  }
}
