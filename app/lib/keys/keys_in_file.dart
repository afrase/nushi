import 'dart:convert';

import 'package:flutter/foundation.dart' show listEquals;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show SettingsFile, SettingsProblem;
import 'package:nushi/keys/key_choice.dart';
import 'package:nushi/keys/vim_bindings.dart';
import 'package:nushi/keys/vim_key_names.dart' show vimBindingName;
import 'package:nushi/keys/vim_key_rules.dart' show vimUnusedChoice;
import 'package:nushi/settings/setting_info.dart' show jsonOrNull, oneLineJson;
import 'package:nushi/transcript/vim/transcript_vim_actions.dart'
    show VimChatKey;

// The keys' two settings of the file (ADR 0166's amendment of
// 2026-12-16) as the settings.json view shows them: Default settings'
// lines naming each binding with its key by default here, and what is
// wrong with a binding written by hand. The daemon checks only their
// shape, an object of keys by name: which names there are, which keys
// can be read and which clash, only the app knows.

/// The app's shortcuts' setting: a key by binding name.
const shortcutsSetting = 'keyboard.shortcuts';

/// Vim mode's bindings' setting: keys by binding name.
const vimBindingsSetting = 'vim.bindings';

/// Default settings' lines under each keys setting: every binding's name
/// with its key by default here (where Cmd is the command key, the Mac's
/// ⌘ or Control) and what Settings › Keyboard shortcuts calls it.
Map<String, List<String>> keyDefaultsLines() => {
  shortcutsSetting: [
    'Each shortcut by name, with its key by default:',
    for (final b in rebindable)
      [
        '  ${jsonEncode(b.id)}:',
        jsonEncode(shortcutText(b.standard) ?? ''),
        '(${bindingName(b)})',
      ].join(' '),
  ],
  vimBindingsSetting: [
    'Each binding by name, with its keys by default:',
    for (final id in vimBindingIds)
      [
        '  ${jsonEncode(id)}:',
        oneLineJson(vimDefaultKeys(id)),
        '(${vimBindingName(id)})',
      ].join(' '),
  ],
};

/// [file]'s problems with what is wrong with the keys it holds
/// ([keyProblems] on [text], its text as saved), by line: the file's first
/// on a line they share.
List<SettingsProblem> withKeyProblems(SettingsFile file, String text) {
  final keys = keyProblems(file.values, text);
  if (keys.isEmpty) return file.problems;
  final all = [...file.problems, ...keys].indexed.toList()
    ..sort(
      (a, b) => a.$2.line != b.$2.line
          ? a.$2.line.compareTo(b.$2.line)
          : a.$1.compareTo(b.$1),
    );
  return [for (final (_, p) in all) p];
}

/// What is wrong with the bindings the file's [values] (by setting id,
/// as compact JSON) hold, each on its line of [text], the file as saved:
/// a name no binding has (kept, as a newer app's), keys that can't be
/// read, and keys that aren't used (refused, or another's), in the words
/// the page's rows use. Read with the choices as the page has them, the
/// file's own once it is in step.
List<SettingsProblem> keyProblems(Map<String, String> values, String text) => [
  for (final (name, value) in _entries(values[shortcutsSetting]))
    if (_shortcutWhy(name, value) case (final kind, final why))
      SettingsProblem(
        line: _line(text, shortcutsSetting, name),
        key: shortcutsSetting,
        kind: kind,
        reason: why,
      ),
  for (final (name, value) in _entries(values[vimBindingsSetting]))
    if (_vimWhy(name, value) case (final kind, final why))
      SettingsProblem(
        line: _line(text, vimBindingsSetting, name),
        key: vimBindingsSetting,
        kind: kind,
        reason: why,
      ),
];

/// [json]'s entries, an object's, in its order; none for anything else.
Iterable<(String, Object?)> _entries(String? json) sync* {
  if (json == null) return;
  if (jsonOrNull(json) case final Map<String, Object?> m) {
    for (final MapEntry(:key, :value) in m.entries) {
      yield (key, value);
    }
  }
}

/// The kind and words of what is wrong with shortcut [name] written as
/// [value]; null when nothing is.
(String, String)? _shortcutWhy(String name, Object? value) {
  const s = shortcutsSetting;
  if (value is! String) return null; // the daemon's to say
  if (!rebindable.any((b) => b.id == name)) {
    return ('unknown', '$s: Nushi has no shortcut $name; kept as written');
  }
  if (value.isNotEmpty && parseShortcut(value) == null) {
    return (
      'invalid',
      "$s' $name is ${jsonEncode(value)}, which isn't a key Nushi can "
          'read, as "Shift+Cmd+K"; its default is used',
    );
  }
  final r = resolved(name);
  if (r.issue case final why? when r.stored == value) {
    return ('invalid', "$s' $name: $why");
  }
  return null;
}

/// The kind and words of what is wrong with Vim binding [name] written
/// as [value]; null when nothing is.
(String, String)? _vimWhy(String name, Object? value) {
  const s = vimBindingsSetting;
  if (value is! List || value.any((k) => k is! String)) return null;
  final keys = value.cast<String>();
  if (!vimBindingIds.contains(name)) {
    return ('unknown', '$s: Nushi has no binding $name; kept as written');
  }
  if (!vimKeysReadable(name, keys)) {
    final kinds = switch (VimChatKey.values.asNameMap()[name]) {
      VimChatKey.enter => 'one key, Esc or Ctrl with a letter',
      VimChatKey.stop => 'one key, Ctrl with a letter',
      null => 'one or two keys, each one character, Esc or Ctrl with a letter',
    };
    return (
      'invalid',
      "$s' $name is ${jsonEncode(keys)}, not $kinds; its default is used",
    );
  }
  if (vimUnusedChoice(name) case final why?
      when listEquals(vimKeysOf(name), keys)) {
    return ('invalid', "$s' $name: $why");
  }
  return null;
}

/// The line (from 1) of [text] where binding [name] of [setting] is
/// written: the first key of its name after the setting's; the setting's
/// own line when it isn't found, and 1 when that isn't either.
int _line(String text, String setting, String name) {
  int lineAt(int offset) =>
      '\n'.allMatches(text.substring(0, offset)).length + 1;
  final at = RegExp('${RegExp.escape(jsonEncode(setting))}\\s*:')
      .firstMatch(text);
  if (at == null) return 1;
  final entry = RegExp('${RegExp.escape(jsonEncode(name))}\\s*:')
      .firstMatch(text.substring(at.end));
  return lineAt(entry == null ? at.start : at.end + entry.start);
}
