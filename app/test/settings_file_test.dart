import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart' show SizedBox, ThemeMode;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_json.dart';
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
    // The file in Settings itself, where it's fixed.
    expect(buttonLabeled('Edit as JSON'), findsOneWidget);
    await tester.tap(buttonLabeled('Edit as JSON'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.json, isTrue);
  });

  testWidgets("with a daemon before the file's text calls, the toast's "
      'button opens the file in your editor', (tester) async {
    final (fake, d) = await _linked(
      tester,
      before: (f) => f.on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsJsonApi - 1)
            : null,
      ),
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
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    await tester.tap(buttonLabeled('Open file'));
    await tester.pumpAndSettle();
    expect(fakeDesktop(), [
      ['-t', '/data/User/settings.json'],
    ]);
    expect(d.settingsOpen, isNull);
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

  testWidgets('settings added after the move are moved once more, only '
      'where the file has no key, never a default', (tester) async {
    // app.json as a release with the first move made keeps it.
    const kept = <String, Object?>{
      'settingsMoved': true,
      'tabSize': 2,
      'unified': true,
      'flat': true,
      'vimKeys': true, // moved before: not sent again
    };
    for (final p in allPrefs) {
      p.readFrom(kept);
    }
    forgetRunState(); // as at launch: nothing changed yet
    final fake = FakeDaemon([])
      ..settingsValues['changes.flatList'] = 'false'; // by hand
    final d = await fake.connect(tester);
    await tester.pump();
    expect(_edits(fake).toSet(), {
      ('files.tabSize', '2', true),
      ('changes.unifiedDiffs', 'true', true),
      ('changes.flatList', 'true', true),
    });
    expect(fake.settingsValues['changes.flatList'], 'false');
    expect(changesFlat.value, isFalse, reason: "the file's own key wins");
    expect(tabSize.value, 2);
    expect(vimKeys.value, isFalse, reason: 'the file has no vim.enable');
    expect(settingsMovedLater.value, settingsAddedLater);

    final again = fake.settingsEdits.length;
    d.dispose();
    final d2 = await fake.connect(tester);
    addTearDown(d2.dispose);
    await tester.pump();
    expect(fake.settingsEdits, hasLength(again), reason: 'once');
  });

  testWidgets('a broken file holds the later move back, the others take its '
      'last good values meanwhile', (tester) async {
    const kept = <String, Object?>{'settingsMoved': true, 'tabSize': 8};
    for (final p in allPrefs) {
      p.readFrom(kept);
    }
    forgetRunState();
    final fake = FakeDaemon([])
      ..settingsValues['vim.enable'] = 'true'
      ..settingsBrokenAt = 3;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(vimKeys.value, isTrue, reason: 'the last good value');
    expect(tabSize.value, 8, reason: "app.json's, not moved yet");
    expect(fake.settingsEdits, isEmpty);
    fake
      ..settingsBrokenAt = null
      ..settingsChanged();
    await tester.pump();
    await tester.pump();
    expect(_edits(fake), [('files.tabSize', '8', true)]);
    expect(tabSize.value, 8);
  });

  testWidgets('the move waits for a broken file to read, and is made '
      'once', (tester) async {
    vimKeys.value = true;
    final fake = FakeDaemon([])..settingsBrokenAt = 2;
    final d = await fake.connect(tester);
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

    // A hand edit, then a relaunch: the file's values, and no move again.
    fake
      ..settingsValues.remove('vim.enable')
      ..settingsChanged();
    await tester.pump();
    expect(vimKeys.value, isFalse);
    d.dispose();
    final relaunch = readSaved();
    for (final p in allPrefs) {
      p.readFrom(relaunch);
    }
    forgetRunState();
    final d2 = await fake.connect(tester);
    addTearDown(d2.dispose);
    await tester.pump(const Duration(seconds: 1));
    expect(fake.settingsEdits, hasLength(1), reason: 'the move, once');
    expect(fake.settingsValues, isEmpty);
    expect(vimKeys.value, isFalse);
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

  testWidgets('a daemon before the later settings keeps them in app.json '
      'alone, and the rest go through the file as before', (tester) async {
    const kept = <String, Object?>{'settingsMoved': true, 'tabSize': 2};
    for (final p in allPrefs) {
      p.readFrom(kept);
    }
    forgetRunState();
    final fake = FakeDaemon([])
      ..api = settingsMoreApi - 1
      ..settingsValues['vim.enable'] = 'true';
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(d.settingsFile.live, isTrue);
    expect(fake.settingsEdits, isEmpty, reason: 'no later move');
    expect(tabSize.value, 2, reason: "app.json's");
    expect(vimKeys.value, isTrue, reason: "the file's");
    expect(settingsMovedLater.value, isEmpty);
    expect(d.settingsFile.knows('files.tabSize'), isFalse);
    expect(d.settingsFile.knows('vim.enable'), isTrue);

    previewTabs.value = !previewTabs.value;
    chatFullWidth.value = true;
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(_edits(fake), [('appearance.chatFullWidth', 'true', false)]);
    // Another watch update applies the file as before.
    fake
      ..settingsValues['vim.enable'] = 'false'
      ..settingsChanged();
    await tester.pump();
    expect(vimKeys.value, isFalse);
    expect(tabSize.value, 2);
    expect(readSaved(), containsPair('previewTabs', previewTabs.value));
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

  testWidgets("an edit's answer older than the watch's last word doesn't "
      'set the file or the prefs back', (tester) async {
    final held = Completer<EditSettingsResponse>();
    final (fake, d) = await _linked(
      tester,
      before: (f) => f.on(
        (input) => input is EditSettingsRequest && !held.isCompleted
            ? held.future
            : null,
      ),
    );
    chatFullWidth.value = true;
    await tester.pump(settingsWriteAfter);
    expect(fake.settingsEdits, hasLength(1));
    // The daemon wrote it and its watch said so; the answer is held.
    final answer = fake.answerEditSettings(fake.settingsEdits.single);
    await tester.pump();
    // A hand edit after it, said by the watch before the answer comes.
    fake
      ..settingsValues['vim.enable'] = 'true'
      ..settingsChanged();
    await tester.pump();
    expect(vimKeys.value, isTrue);
    final newest = d.settingsFile.value!.version;
    held.complete(answer);
    await tester.pump();
    await tester.pump();
    expect(vimKeys.value, isTrue, reason: 'not set back by the answer');
    expect(d.settingsFile.value!.version, newest);
    expect(chatFullWidth.value, isTrue);
    await tester.pump(const Duration(seconds: 1));
    expect(fake.settingsEdits, hasLength(1), reason: 'marked written');
  });

  testWidgets('a change made before the daemon first answers is written, '
      "not taken back by the file's older value", (tester) async {
    settingsMoved.value = true;
    final fake = FakeDaemon([])
      ..settingsValues['appearance.chatFullWidth'] = 'false'
      ..down = true;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    expect(d.daemonApi, 0);
    chatFullWidth.value = true;
    await tester.pump();
    fake.down = false;
    await tester.pump(const Duration(seconds: 3));
    expect(d.settingsFile.live, isTrue);
    expect(chatFullWidth.value, isTrue, reason: 'the change, not the file');
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(_edits(fake), [('appearance.chatFullWidth', 'true', false)]);
    expect(fake.settingsValues['appearance.chatFullWidth'], 'true');
  });

  testWidgets('a change made before an older daemon first answers stays in '
      'app.json alone', (tester) async {
    final fake = FakeDaemon([])
      ..api = settingsFileApi - 1
      ..down = true;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    vimKeys.value = true;
    await tester.pump();
    fake.down = false;
    await tester.pump(const Duration(seconds: 3));
    expect(d.settingsFile.live, isFalse);
    expect(readSaved(), containsPair('vimKeys', true));
    // A later daemon with the file gets no stale edit.
    fake.api = settingsAllApi;
    settingsMoved.value = true;
    await fake.restart(tester);
    expect(d.settingsFile.live, isTrue);
    await tester.pump(const Duration(seconds: 1));
    expect(_edits(fake), isEmpty);
  });

  testWidgets('a file broken since the daemon started: a refused change '
      'goes back to the value in force, a relaunch sends nothing, and once '
      "fixed the file's values are in force", (tester) async {
    // app.json after the move (invented values); the file was then
    // broken by hand, and its theme changed in the same edit.
    const saved = <String, Object?>{
      'settingsMoved': true,
      'appearance': 'light',
      'theme': 'tokyo-night',
    };
    for (final p in allPrefs) {
      p.readFrom(saved);
    }
    forgetRunState();
    final fake = FakeDaemon([])
      ..settingsValues['appearance.mode'] = '"light"'
      ..settingsValues['appearance.theme'] = '"nushi-dim"'
      ..settingsValues['terminal.fontSize'] = '14'
      ..settingsRead = false
      ..settingsBrokenAt = 3;
    var d = await fake.connect(tester);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty);
    appearance.value = ThemeMode.dark;
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(_edits(fake), [('appearance.mode', '"dark"', false)]);
    expect(appearance.value, ThemeMode.light, reason: 'the value in force');
    expect(colorTheme.value, 'tokyo-night');
    expect(readSaved(), containsPair('appearance', 'light'));
    await tester.pump(const Duration(seconds: 1));
    expect(fake.settingsEdits, hasLength(1), reason: 'not sent again');

    // The app relaunched, the file still broken: nothing is sent.
    d.dispose();
    final relaunch = readSaved();
    for (final p in allPrefs) {
      p.readFrom(relaunch);
    }
    forgetRunState();
    d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump(const Duration(seconds: 1));
    expect(fake.settingsEdits, hasLength(1));
    expect(appearance.value, ThemeMode.light);

    // Fixed: the file's values are in force, and nothing is written.
    fake
      ..settingsRead = true
      ..settingsBrokenAt = null
      ..settingsChanged();
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(appearance.value, ThemeMode.light);
    expect(colorTheme.value, 'nushi-dim');
    expect(terminalFontSize.value, 14);
    expect(fake.settingsEdits, hasLength(1));
    expect(fake.settingsValues, {
      'appearance.mode': '"light"',
      'appearance.theme': '"nushi-dim"',
      'terminal.fontSize': '14',
    });
  });
}
