import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart' show SizedBox, ThemeMode;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_notices.dart';

import 'fake_daemon.dart';
import 'fake_desktop.dart';
import 'harness.dart';

/// The daemon's edits, as key and value, in order.
List<(String, String, bool)> _edits(FakeDaemon fake) => [
  for (final r in fake.settingsEdits)
    for (final e in r.edits) (e.key, e.value, e.ifMissing),
];

/// A daemon that has the settings file, its move made.
Future<(FakeDaemon, Daemon)> _linked(
  WidgetTester tester, {
  void Function(FakeDaemon)? before,
}) async {
  settingsMoved.value = true;
  final fake = FakeDaemon([]);
  before?.call(fake);
  final d = await fake.connect(tester);
  addTearDown(d.dispose);
  expect(d.settingsFile.live, isTrue);
  return (fake, d);
}

void main() {
  testWidgets('a pref changed anywhere is written into the file 200 ms '
      'after the last change, as VS Code does, and kept in app.json too', (
    tester,
  ) async {
    final (fake, _) = await _linked(tester);
    enterStartsLine.value = true;
    await tester.pump(const Duration(milliseconds: 150));
    appearance.value = ThemeMode.dark;
    await tester.pump(const Duration(milliseconds: 150));
    expect(fake.settingsEdits, isEmpty, reason: '200 ms after the last');
    await tester.pump(settingsWriteAfter);
    // One edit for the changes made together, in the list's order.
    expect(_edits(fake), [
      ('appearance.mode', '"dark"', false),
      ('chats.enterStartsNewLine', 'true', false),
    ]);
    expect(fake.settingsEdits, hasLength(1));
    expect(fake.settingsValues, {
      'chats.enterStartsNewLine': 'true',
      'appearance.mode': '"dark"',
    });
    expect(readSaved(), containsPair('enterStartsLine', true));
    expect(readSaved(), containsPair('appearance', 'dark'));
  });

  testWidgets('a hand edit applies at once, a key taken out is its default, '
      'and app.json keeps the copy', (tester) async {
    final (fake, _) = await _linked(
      tester,
      before: (f) => f.settingsValues['terminal.fontSize'] = '14',
    );
    expect(terminalFontSize.value, 14);
    fake.settingsValues
      ..remove('terminal.fontSize')
      ..['vim.enable'] = 'true'
      ..['github.reviewBots.logins'] = '["review-bot","lint-bot"]';
    fake.settingsChanged();
    await tester.pump();
    expect(terminalFontSize.value, 12.5);
    expect(vimKeys.value, isTrue);
    expect(githubFindingBots.value, 'review-bot, lint-bot');
    expect(fake.settingsEdits, isEmpty, reason: 'no echo is written back');
    expect(readSaved(), containsPair('vimKeys', true));
  });

  testWidgets('text typed in a field is written a second after the last '
      'key, as a list', (tester) async {
    final (fake, _) = await _linked(tester);
    for (final text in ['r', 'review-bot,', 'review-bot, lint-bot']) {
      githubFindingBots.value = text;
      await tester.pump(const Duration(milliseconds: 300));
    }
    expect(fake.settingsEdits, isEmpty);
    await tester.pump(const Duration(seconds: 1));
    expect(_edits(fake), [
      ('github.reviewBots.logins', '["review-bot","lint-bot"]', false),
    ]);
    expect(githubFindingBots.value, 'review-bot, lint-bot');
  });

  testWidgets('a broken file says so once, keeps the last good values, '
      'and refuses a change, which goes back with a toast and Open file', (
    tester,
  ) async {
    final (fake, d) = await _linked(
      tester,
      before: (f) => f.settingsValues['vim.enable'] = 'true',
    );
    await tester.pumpWidget(
      themed(
        ToastHost(
          child: SettingsNotices(daemon: d, child: const SizedBox()),
        ),
      ),
    );
    fake
      ..settingsBrokenAt = 4
      ..settingsChanged()
      ..settingsChanged(); // the next look, or another broken save
    await tester.pump();
    await tester.pump();
    expect(
      find.text(
        'settings.json has an error on line 4, so the last good settings '
        'are used',
      ),
      findsOneWidget,
    );
    expect(vimKeys.value, isTrue);
    vimKeys.value = false;
    await tester.pumpAndSettle();
    expect(vimKeys.value, isTrue, reason: 'the value in force');
    expect(
      find.text("settings.json has an error on line 4, so it wasn't changed"),
      findsOneWidget,
    );
    expect(buttonLabeled('Open file'), findsOneWidget);
    await tester.tap(buttonLabeled('Open file'));
    await tester.pumpAndSettle();
    expect(fakeDesktop(), [
      ['-t', '/data/User/settings.json'],
    ]);
  });

  testWidgets('the toast that says the file is broken goes once it reads '
      'again', (tester) async {
    final (fake, d) = await _linked(tester);
    await tester.pumpWidget(
      themed(
        ToastHost(
          child: SettingsNotices(daemon: d, child: const SizedBox()),
        ),
      ),
    );
    fake
      ..settingsBrokenAt = 4
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    const said =
        'settings.json has an error on line 4, so the last good settings '
        'are used';
    expect(find.text(said), findsOneWidget);
    await tester.pump(const Duration(seconds: 2)); // fixed well before 12 s
    fake
      ..settingsBrokenAt = null
      ..settingsChanged();
    await tester.pump();
    await tester.pumpAndSettle();
    expect(find.text(said), findsNothing);
  });

  testWidgets("a file that can't be read says why, with no line, and "
      'refuses a change in the same words', (tester) async {
    final (fake, d) = await _linked(tester);
    await tester.pumpWidget(
      themed(
        ToastHost(
          child: SettingsNotices(daemon: d, child: const SizedBox()),
        ),
      ),
    );
    fake
      ..settingsUnreadable = "it isn't a plain file"
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    expect(
      find.text(
        "settings.json can't be read (it isn't a plain file), so the last "
        'good settings are used',
      ),
      findsOneWidget,
    );
    vimKeys.value = true;
    await tester.pumpAndSettle();
    expect(vimKeys.value, isFalse);
    expect(
      find.text(
        "settings.json can't be read (it isn't a plain file), so it wasn't "
        'changed',
      ),
      findsOneWidget,
    );
  });

  testWidgets("the move sends the app's changed prefs once, only where the "
      'file has no key, never a default, and app.json reads the same', (
    tester,
  ) async {
    // An app.json as the last stable release keeps it (invented values).
    const stable = <String, Object?>{
      'appearance': 'light',
      'theme': 'tokyo-night',
      'termSize': 14.0,
      'enterStartsLine': true,
      'githubFindingBots': 'review-bot, lint-bot',
      'cardAsks': {'check': 'Fix it and run the tests.'},
      'checkSpelling': true, // set, but the default
      'panes': {'sidebar': 280.0}, // kept state
    };
    for (final p in allPrefs) {
      p.readFrom(stable);
    }
    expect(settingsMoved.value, isFalse);
    final fake = FakeDaemon([])
      ..settingsValues['appearance.theme'] = '"nushi-dim"'; // by hand
    final d = await fake.connect(tester);
    await tester.pump();
    expect(_edits(fake).toSet(), {
      ('appearance.mode', '"light"', true),
      ('appearance.theme', '"tokyo-night"', true),
      ('terminal.fontSize', '14.0', true),
      ('chats.enterStartsNewLine', 'true', true),
      ('github.reviewBots.logins', '["review-bot","lint-bot"]', true),
      ('github.replyCardAsks', '{"check":"Fix it and run the tests."}', true),
    });
    expect(fake.settingsValues['appearance.theme'], '"nushi-dim"');
    expect(colorTheme.value, 'nushi-dim', reason: "the file's own key wins");
    expect(terminalFontSize.value, 14);
    expect(settingsMoved.value, isTrue);
    final saved = readSaved();
    for (final key in [
      'appearance',
      'termSize',
      'enterStartsLine',
      'cardAsks',
    ]) {
      expect(saved[key], stable[key], reason: key);
    }
    expect(saved['panes'], stable['panes']);

    // Linked again (a reconnect, a relaunch): nothing is moved twice.
    final again = fake.settingsEdits.length;
    d.dispose();
    final d2 = await fake.connect(tester);
    addTearDown(d2.dispose);
    expect(fake.settingsEdits, hasLength(again));
  });

  testWidgets('a pref changed where the file could not hear it (the stable '
      'release, after a downgrade) is written over it at the next link, and '
      'a hand edit made meanwhile applies', (tester) async {
    // app.json as the stable release leaves it after a downgrade
    // (invented values): the move's mark and the synced values kept, the
    // theme changed there.
    const saved = <String, Object?>{
      'settingsMoved': true,
      'settingsSynced': {
        'appearance.theme': 'tokyo-night',
        'terminal.fontSize': 12.5,
      },
      'theme': 'nushi-dim',
    };
    for (final p in allPrefs) {
      p.readFrom(saved);
    }
    forgetRunState(); // a launch: nothing heard yet
    final fake = FakeDaemon([])
      ..settingsValues['appearance.theme'] = '"tokyo-night"'
      ..settingsValues['terminal.fontSize'] = '14'; // by hand meanwhile
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(_edits(fake), [('appearance.theme', '"nushi-dim"', false)]);
    expect(colorTheme.value, 'nushi-dim');
    expect(terminalFontSize.value, 14);
    expect(
      settingsSynced.value,
      allOf(
        containsPair('appearance.theme', 'nushi-dim'),
        containsPair('terminal.fontSize', 14),
      ),
    );
  });

  testWidgets('the move waits for a broken file to read', (tester) async {
    vimKeys.value = true;
    final fake = FakeDaemon([])..settingsBrokenAt = 2;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    expect(fake.settingsEdits, isEmpty);
    expect(settingsMoved.value, isFalse);
    expect(vimKeys.value, isTrue, reason: "app.json's value stays");
    fake
      ..settingsBrokenAt = null
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    expect(_edits(fake), [('vim.enable', 'true', true)]);
    expect(settingsMoved.value, isTrue);
  });

  testWidgets('a daemon before the settings file keeps app.json alone', (
    tester,
  ) async {
    final fake = FakeDaemon([])
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsFileApi - 1)
            : null,
      );
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    vimKeys.value = true;
    await tester.pump();
    expect(d.settingsFile.live, isFalse);
    expect(fake.calls.whereType<WatchSettingsRequest>(), isEmpty);
    expect(fake.settingsEdits, isEmpty);
    expect(readSaved(), containsPair('vimKeys', true));
  });

  testWidgets('a change made while the daemon is away is written once it '
      'is back', (tester) async {
    final (fake, d) = await _linked(tester);
    fake.down = true;
    await tester.pump(const Duration(seconds: 3));
    expect(d.settingsFile.live, isFalse);
    chatFullWidth.value = true;
    await tester.pump();
    expect(fake.settingsEdits, isEmpty);
    fake.down = false;
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    expect(_edits(fake), [('appearance.chatFullWidth', 'true', false)]);
  });

  testWidgets('a change refused by a file broken since the daemon started '
      'goes back to its value as last in step with the file, sent once', (
    tester,
  ) async {
    const saved = <String, Object?>{
      'settingsMoved': true,
      'settingsSynced': {'appearance.mode': 'light'},
      'appearance': 'light',
    };
    for (final p in allPrefs) {
      p.readFrom(saved);
    }
    forgetRunState();
    final fake = FakeDaemon([])
      ..settingsRead = false
      ..settingsBrokenAt = 3;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty);
    appearance.value = ThemeMode.dark;
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(_edits(fake), [('appearance.mode', '"dark"', false)]);
    expect(appearance.value, ThemeMode.light);
    expect(readSaved(), containsPair('appearance', 'light'));
    await tester.pump(const Duration(seconds: 1));
    expect(fake.settingsEdits, hasLength(1), reason: 'not sent again');
  });

  testWidgets('a pref changed in the stable release, met by a file broken '
      'since the daemon started, waits for the file to read and is written '
      'then, through a refused change of another', (tester) async {
    const saved = <String, Object?>{
      'settingsMoved': true,
      'settingsSynced': {
        'appearance.theme': 'tokyo-night',
        'vim.enable': false,
      },
      'theme': 'nushi-dim',
    };
    for (final p in allPrefs) {
      p.readFrom(saved);
    }
    forgetRunState();
    final fake = FakeDaemon([])
      ..settingsValues['appearance.theme'] = '"tokyo-night"'
      ..settingsRead = false
      ..settingsBrokenAt = 3;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty, reason: 'a broken file refuses it');
    expect(colorTheme.value, 'nushi-dim');
    vimKeys.value = true;
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(fake.settingsEdits, hasLength(1));
    expect(vimKeys.value, isFalse);
    expect(colorTheme.value, 'nushi-dim', reason: 'kept to write');
    expect(readSaved(), containsPair('theme', 'nushi-dim'));
    fake
      ..settingsRead = true
      ..settingsBrokenAt = null
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    expect(_edits(fake).last, ('appearance.theme', '"nushi-dim"', false));
    expect(fake.settingsValues['appearance.theme'], '"nushi-dim"');
    expect(colorTheme.value, 'nushi-dim');
    expect(vimKeys.value, isFalse);
  });
}
