// What the app tells of the keys in the settings file (ADR 0166's
// amendment of 2026-12-16), which the daemon checks only for their shape:
// Default settings lists every binding with its key by default, and
// Problems says what is wrong with a binding written by hand, on its line.
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/acts.dart' show findKey, pinKey;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show SettingsFile, SettingsProblem;
import 'package:nushi/keys/key_choice.dart';
import 'package:nushi/keys/keys_in_file.dart';
import 'package:nushi/keys/vim_bindings.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_json_harness.dart';

void main() {
  test('Default settings lists every binding with its key by default', () {
    final text = defaultSettingsText(notes: keyDefaultsLines());
    for (final b in rebindable) {
      final key = jsonEncode(shortcutText(b.standard) ?? '');
      expect(
        text,
        contains('  //   "${b.id}": $key (${bindingName(b)})\n'),
        reason: '${b.id}',
      );
    }
    for (final id in vimBindingIds) {
      expect(
        text,
        contains('  //   "$id": ${oneLineJson(vimDefaultKeys(id))}'),
      );
    }
    expect(text, contains('  //   "pin": "Cmd+D" (Pin chat)\n'));
    expect(text, contains('  //   "first": ["g", "g"] (First character)\n'));
    // The lines come before the setting's own, so a copy of it is whole.
    final at = text.indexOf('"keyboard.shortcuts": {}');
    expect(text.lastIndexOf('"pin": "Cmd+D"', at), greaterThan(0));
  });

  group('what only the app can tell of a binding', () {
    const text =
        '{\n'
        '  "keyboard.shortcuts": {\n'
        '    "pin": "Cmd+J",\n'
        '    "find": "Cmd+J",\n'
        '    "aLaterOne": "Cmd+K",\n'
        '    "sidebar": "Cmd+Nope"\n'
        '  },\n'
        '  "vim.bindings": {"down": ["jj"], "up": ["1"], "nope": ["x"]}\n'
        '}\n';
    const keys = {
      'pin': 'Cmd+J',
      'find': 'Cmd+J',
      'aLaterOne': 'Cmd+K',
      'sidebar': 'Cmd+Nope',
    };
    const vim = {
      'down': ['jj'],
      'up': ['1'],
      'nope': ['x'],
    };
    final values = {
      'keyboard.shortcuts': jsonEncode(keys),
      'vim.bindings': jsonEncode(vim),
    };

    test('each on its line, in the words the rows use', () {
      shortcutKeys.value = {...keys};
      vimBindings.value = {...vim};
      final got = [
        for (final p in keyProblems(values, text)) (p.line, p.kind, p.reason),
      ];
      // The later of the two Cmd+J loses it, as the page settles them.
      final loser = rebindable.indexOf(pinKey) > rebindable.indexOf(findKey)
          ? 'pin'
          : 'find';
      final other = loser == 'pin' ? findKey : pinKey;
      expect(got, [
        (
          loser == 'pin' ? 3 : 4,
          'invalid',
          "keyboard.shortcuts' $loser: Not used: ⌘J is "
              "${bindingName(other)}'s",
        ),
        (
          5,
          'unknown',
          'keyboard.shortcuts: Nushi has no shortcut aLaterOne; kept as '
              'written',
        ),
        (
          6,
          'invalid',
          "keyboard.shortcuts' sidebar is \"Cmd+Nope\", which isn't a key "
              'Nushi can read, as "Shift+Cmd+K"; its default is used',
        ),
        (
          8,
          'invalid',
          'vim.bindings\' down is ["jj"], not one or two keys, each one '
              'character, Esc or Ctrl with a letter; its default is used',
        ),
        (
          8,
          'invalid',
          "vim.bindings' up: Your 1 isn't used: 1: 1 to 9 start a count",
        ),
        (
          8,
          'unknown',
          'vim.bindings: Nushi has no binding nope; kept as written',
        ),
      ]);
    });

    test("they join the file's own, by line", () {
      shortcutKeys.value = {...keys};
      vimBindings.value = {...vim};
      final file = SettingsFile(
        values: values.entries,
        problems: [
          SettingsProblem(line: 5, kind: 'warning', reason: 'a comma'),
          SettingsProblem(line: 9, kind: 'warning', reason: 'another'),
        ],
      );
      final lines = [
        for (final p in withKeyProblems(file, text)) (p.line, p.reason),
      ];
      expect([for (final (l, _) in lines) l], [3, 5, 5, 6, 8, 8, 8, 9]);
      expect(lines[1].$2, 'a comma', reason: "the file's first");
      expect(
        withKeyProblems(SettingsFile(problems: file.problems), text),
        file.problems,
      );
    });
  });

  testWidgets('the JSON view says what is wrong with a binding written by '
      'hand', (tester) async {
    final fake = FakeDaemon([])
      ..settingsText =
          '{\n'
          '  "keyboard.shortcuts": {"sidebar": "Cmd+Nope"}\n'
          '}\n'
      ..settingsValues['keyboard.shortcuts'] = '{"sidebar":"Cmd+Nope"}';
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    expect(
      find.textContaining("keyboard.shortcuts' sidebar is"),
      findsOneWidget,
    );
    expect(find.text('Warning'), findsOneWidget);
    // Written right, the problem goes.
    fake
      ..settingsText =
          '{\n  "keyboard.shortcuts": {"sidebar": "Alt+Cmd+S"}\n}\n'
      ..settingsValues['keyboard.shortcuts'] = '{"sidebar":"Alt+Cmd+S"}'
      ..settingsChanged();
    await tester.pumpAndSettle();
    expect(find.textContaining("keyboard.shortcuts' sidebar"), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
