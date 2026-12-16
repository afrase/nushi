import 'dart:convert';

import 'package:nushi/settings/json_spot.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/text/fuzzy_score.dart';

// What settings.json's completion offers and what a pick puts in, as VS
// Code's JSON completion has it for settings.json (`jsonCompletion.ts`;
// nushi-review 2026-12-09 json-settings/autocomplete-facts.md §2, §3):
// setting ids at a key of the top object, a setting's values at its
// value, filtered and ordered as its suggest list does.

/// One row of the list: a setting at a key, a value at a value.
final class SettingChoice {
  const new({
    required this.label,
    required this.filter,
    required this.description,
    this.detail = '',
    this.setting,
    this.value,
  });

  /// What the row shows: the id, or the value's JSON.
  final String label;

  /// What's typed is matched against: the id quoted, as JSON writes it,
  /// since the pattern starts at its opening quote; a value's JSON.
  final String filter;

  /// What the row shows at its end, muted: a key's default; "Default
  /// value" on the value that is it.
  final String detail;

  /// What the setting does, shown for the picked row.
  final String description;

  /// The setting a key row names.
  final SettingInfo? setting;

  /// A value row's JSON.
  final String? value;
}

/// A row as ranked for what's typed: where its label matched.
typedef RankedChoice = ({SettingChoice choice, List<int> at});

/// The rows for [spot]: at a key of the top object every setting not set
/// there yet, at a value of a setting its values; nothing anywhere else.
List<SettingChoice> settingChoices(JsonSpot spot, List<SettingInfo> list) {
  if (!spot.top) return const [];
  switch (spot.place) {
    case JsonPlace.key:
      return [
        for (final s in list)
          if (!spot.keys.contains(s.id))
            SettingChoice(
              label: s.id,
              filter: jsonEncode(s.id),
              detail: oneLineJson(s.defaultValue),
              description: s.description,
              setting: s,
            ),
      ];
    case JsonPlace.value:
      for (final s in list) {
        if (s.id == spot.key) return valueChoices(s);
      }
      return const [];
    case JsonPlace.none:
      return const [];
  }
}

/// A setting's values, as VS Code adds them: its listed values (an enum's,
/// or a number's), its default (marked "Default value", one row with the
/// listed value it is),
/// `true` and `false` for a boolean, `null` where it may be.
List<SettingChoice> valueChoices(SettingInfo s) {
  final rows = <String, SettingChoice>{};
  void add(String json, {bool isDefault = false}) {
    final had = rows[json];
    if (had != null && !isDefault) return;
    rows[json] = SettingChoice(
      label: json,
      filter: json,
      detail: isDefault ? 'Default value' : '',
      description: s.description,
      value: json,
    );
  }

  s.valuesJson.forEach(add);
  add(oneLineJson(s.defaultValue), isDefault: true);
  if (s.type == 'boolean' && s.values.isEmpty) {
    add('true');
    add('false');
  }
  if (s.nullable) add('null');
  return rows.values.toList();
}

/// [rows] that match [typed], the best first: by the match's score, then
/// by label, as VS Code's list orders (with nothing typed, by label).
List<RankedChoice> rankChoices(List<SettingChoice> rows, String typed) {
  final hits = <(int, RankedChoice)>[];
  for (final c in rows) {
    final hit = fuzzyScore(typed, c.filter);
    if (hit == null) continue;
    // A key's filter is its label quoted: its matches one to the left.
    final shift = c.filter.length - c.label.length == 2 ? 1 : 0;
    final at = [
      for (final i in hit.at)
        if (i - shift >= 0 && i - shift < c.label.length) i - shift,
    ];
    hits.add((hit.score, (choice: c, at: at)));
  }
  hits.sort((a, b) {
    if (a.$1 != b.$1) return b.$1 - a.$1;
    final x = a.$2.choice.label;
    final y = b.$2.choice.label;
    final folded = x.toLowerCase().compareTo(y.toLowerCase());
    return folded != 0 ? folded : x.compareTo(y);
  });
  return [for (final (_, r) in hits) r];
}

/// What a pick puts in: the text in place of `start` to `end`, what of
/// it is selected after (offsets into `text`), whether the list opens
/// again at the value, and whether Tab then goes to its end (`tabOut`:
/// VS Code's snippet mode).
typedef SettingEdit = ({
  int start,
  int end,
  String text,
  int selectStart,
  int selectEnd,
  bool reopen,
  bool tabOut,
});

/// What picking [c] at [spot] inserts, as VS Code's JSON completion
/// does (`getInsertTextForProperty`, `getInsertTextForGuessedValue`):
/// the whole token at the caret replaced, quotes and all; a key with no
/// value yet gets its value and a comma unless what follows is a comma,
/// `}`, `]` or the end. A setting with one value to offer (its default)
/// gets it selected, so typing replaces it (a string's inside its
/// quotes); one with several (an enum) leaves the caret after `": "` and
/// the list opens there. A key that has a value already is renamed
/// only. [indent] is the line's own, for an object's lines.
SettingEdit settingEdit(SettingChoice c, JsonSpot spot, {String indent = ''}) {
  final comma = spot.commaAfter ? ',' : '';
  SettingEdit plain(String text) => (
    start: spot.start,
    end: spot.end,
    text: text,
    selectStart: text.length,
    selectEnd: text.length,
    reopen: false,
    tabOut: false,
  );
  final s = c.setting;
  if (s == null) return plain('${c.value}$comma');
  final name = jsonEncode(s.id);
  if (spot.hasValue) return plain(name);
  final head = '$name: ';
  if (s.valuesJson.isNotEmpty) {
    // Its values and its default: more than one to offer.
    final text = '$head$comma';
    return (
      start: spot.start,
      end: spot.end,
      text: text,
      selectStart: head.length,
      selectEnd: head.length,
      reopen: true,
      tabOut: true,
    );
  }
  final v = s.defaultValue;
  final (value, from, to) = switch (v) {
    final String text => (jsonEncode(text), 1, jsonEncode(text).length - 1),
    final List<Object?> l when l.isEmpty => ('[]', 1, 1),
    final Map<Object?, Object?> m when m.isEmpty => ('{}', 1, 1),
    final Map<Object?, Object?> m => (_lines(m, indent), -1, -1),
    final List<Object?> _ => (oneLineJson(v), -1, -1),
    _ => (jsonEncode(v), 0, jsonEncode(v).length),
  };
  final text = '$head$value$comma';
  if (from < 0) return plain(text);
  return (
    start: spot.start,
    end: spot.end,
    text: text,
    selectStart: head.length + from,
    selectEnd: head.length + to,
    reopen: false,
    tabOut: true,
  );
}

/// An object's JSON over several lines, each entry one step in from
/// [indent], the closing brace at it.
String _lines(Map<Object?, Object?> m, String indent) {
  final inner = '$indent  ';
  final entries = [
    for (final e in m.entries)
      '$inner${jsonEncode('${e.key}')}: ${oneLineJson(e.value)}',
  ];
  return '{\n${entries.join(',\n')}\n$indent}';
}
