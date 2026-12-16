// The keys in the settings file (ADR 0166's amendment of 2026-12-16):
// Settings › Keyboard shortcuts' keys and the Vim mode bindings are the
// file's `keyboard.shortcuts` and `vim.bindings`, moved once from
// `app.json`, applied at once from a hand edit, written from the page,
// and kept in `app.json` alone with a daemon before `settingsAllApi`.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/acts.dart' show findKey, pinKey, sidebarKey;
import 'package:nushi/keys/key_choice.dart';
import 'package:nushi/keys/keys.dart' show keyLabel;
import 'package:nushi/keys/vim_bindings.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';

import 'fake_daemon.dart';

/// The daemon's edits, as key, value and whether only where missing.
List<(String, String, bool)> _edits(FakeDaemon fake) => [
  for (final r in fake.settingsEdits)
    for (final e in r.edits) (e.key, e.value, e.ifMissing),
];

/// Every pref as a launch with `app.json` as a release before the keys
/// joined the file left it: the first move and the 2026-12-15 one made.
void _launchWith(Map<String, Object?> more) {
  final kept = {
    'settingsMoved': true,
    'settingsMovedLater': [
      for (final id in settingsAddedLater)
        if (!settingsOfAllApi.contains(id)) id,
    ],
    ...more,
  };
  for (final p in allPrefs) {
    p.readFrom(kept);
  }
  forgetRunState(); // as at launch: nothing changed yet
}

void main() {
  testWidgets('the keys are moved once more from app.json, a newer '
      "app's entries left there", (tester) async {
    _launchWith({
      'shortcuts': {
        'pin': 'Alt+Cmd+P',
        // A newer app's entry of another shape: app.json keeps it.
        'aLaterOne': {'keys': 'Cmd+J'},
      },
      'vimBindings': {
        'down': ['n'],
      },
    });
    final fake = FakeDaemon([]);
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(_edits(fake).toSet(), {
      ('keyboard.shortcuts', '{"pin":"Alt+Cmd+P"}', true),
      ('vim.bindings', '{"down":["n"]}', true),
    });
    expect(keyLabel(pinKey), '⌥⌘P');
    expect(vimKeysOf('down'), ['n']);
    expect(
      settingsMovedLater.value,
      containsAll(['keyboard.shortcuts', 'vim.bindings']),
    );
    // A change written to app.json keeps the newer app's entry.
    chooseKey(sidebarKey, null);
    await tester.pump(settingsWriteAfter);
    expect(
      readSaved()['shortcuts'],
      containsPair('aLaterOne', isA<Map<String, Object?>>()),
    );
    expect(_edits(fake).last, (
      'keyboard.shortcuts',
      '{"pin":"Alt+Cmd+P","sidebar":""}',
      false,
    ));
  });

  testWidgets("a hand edit applies at once; the page's changes are written "
      'into the file', (tester) async {
    settingsMoved.value = true;
    final fake = FakeDaemon([]);
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    fake.settingsValues
      ..['keyboard.shortcuts'] = '{"pin": "Alt+Cmd+P", "find": ""}'
      ..['vim.bindings'] = '{"down": ["n"], "stop": ["Ctrl+G"]}';
    fake.settingsChanged();
    await tester.pump();
    expect(keyLabel(pinKey), '⌥⌘P');
    expect(findKey.single, isNull, reason: 'no key');
    expect(vimKeysOf('down'), ['n']);
    expect(vimKeysOf('stop'), ['Ctrl+G']);
    expect(fake.settingsEdits, isEmpty, reason: 'no echo is written back');

    resetKey(pinKey);
    chooseVimKeys('up', ['i']);
    await tester.pump(settingsWriteAfter);
    expect(_edits(fake), [
      ('keyboard.shortcuts', '{"find":""}', false),
      ('vim.bindings', '{"down":["n"],"stop":["Ctrl+G"],"up":["i"]}', false),
    ]);

    // Reset all to defaults empties both: the daemon takes the keys out.
    resetAllKeys();
    resetAllVimKeys();
    await tester.pump(settingsWriteAfter);
    expect(_edits(fake).skip(2), [
      ('keyboard.shortcuts', '{}', false),
      ('vim.bindings', '{}', false),
    ]);

    // Taken out by hand, each binding is its default again.
    fake.settingsValues
      ..['keyboard.shortcuts'] = '{"pin": "Alt+Cmd+P"}'
      ..['vim.bindings'] = '{"down": ["n"]}';
    fake.settingsChanged();
    await tester.pump();
    fake.settingsValues.clear();
    fake.settingsChanged();
    await tester.pump();
    expect(keyLabel(pinKey), '⌘D');
    expect(vimKeysOf('down'), ['j']);
  });

  testWidgets('a daemon before them keeps the keys in app.json alone', (
    tester,
  ) async {
    _launchWith({
      'shortcuts': {'pin': 'Alt+Cmd+P'},
    });
    final fake = FakeDaemon([])
      ..api = settingsAllApi - 1
      ..settingsValues['keyboard.shortcuts'] = '{"pin": "Alt+Cmd+L"}';
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty, reason: 'no later move');
    expect(keyLabel(pinKey), '⌥⌘P', reason: "app.json's");
    expect(d.settingsFile.knows('keyboard.shortcuts'), isFalse);
    expect(d.settingsFile.knows('vim.bindings'), isFalse);
    chooseVimKeys('down', ['n']);
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty);
    expect(
      readSaved(),
      containsPair('vimBindings', {
        'down': ['n'],
      }),
    );
  });
}
