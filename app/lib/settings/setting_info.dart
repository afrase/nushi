import 'dart:convert';

import 'package:nushi/gen/settings_list.dart';

/// One setting of the settings file, as the one list of them has it
/// (`internal/usersettings/list.json`, ADR 0166; written as Dart into
/// `lib/gen/settings_list.dart` by `make gen`): its id, type, default,
/// what it may be, what it does in a line, where its control is and
/// which program applies it. Default settings is made from it, a row's Changed
/// mark compares against its default, and the JSON view's completion of
/// names and values is to read it too.
final class SettingInfo {
  const new({
    required this.id,
    required this.type,
    required this.defaultJson,
    required this.description,
    required this.row,
    required this.program,
    this.values = const [],
    this.minimum,
    this.maximum,
    this.maxLength,
    this.oneLine = false,
    this.nullable = false,
    this.keys = const [],
    this.noRow = false,
  });

  /// Its key in the file: dotted, lower camel case.
  final String id;

  /// `boolean`, `integer`, `number`, `string`, `enum`, `stringList`,
  /// `stringMap` or `stringListMap` (an object of string lists, by any
  /// key).
  final String type;

  /// Its default as compact JSON.
  final String defaultJson;

  /// What it does, in a line.
  final String description;

  /// Where its control is, joined by ›: its row's page, group and label,
  /// or, [noRow], the part of the window, the menu and the option.
  final String row;

  /// Whether Settings has no row for it: its control is a menu's or a
  /// pane's option ([row] names it), so nothing shows its Changed mark.
  final bool noRow;

  /// `app` or `daemon`: the program that applies it.
  final String program;

  /// An enum's values, the numbers a number may be, as text, or the
  /// items a string list may hold.
  final List<String> values;
  final num? minimum;
  final num? maximum;
  final int? maxLength;
  final bool oneLine;
  final bool nullable;

  /// A string map's keys.
  final List<String> keys;

  /// The values it may be, as JSON text: an enum's quoted, a number's as
  /// they are; none for a list, whose [values] are its items'.
  List<String> get valuesJson => switch (type) {
    'enum' => [for (final v in values) jsonEncode(v)],
    'stringList' || 'stringListMap' => const [],
    _ => values,
  };

  /// The items a list of it may hold, as JSON text; none for a list that
  /// takes any, or a setting that is no list.
  List<String> get itemsJson => switch (type) {
    'stringList' || 'stringListMap' => [for (final v in values) jsonEncode(v)],
    _ => const [],
  };

  /// Its default as a JSON value.
  Object? get defaultValue => jsonDecode(defaultJson);

  /// The Settings page its row is on: [row]'s first part.
  String get page => row.split(' › ').first;
}

/// The setting called [id]; null for one the list doesn't have.
SettingInfo? settingInfo(String id) {
  for (final s in settingsList) {
    if (s.id == id) return s;
  }
  return null;
}

/// [text] as a JSON value; null when it doesn't read.
Object? jsonOrNull(String text) {
  try {
    return jsonDecode(text);
  } on FormatException {
    return null;
  }
}

/// Whether two JSON values are alike, a number whole or not: a value is
/// its default when they are.
bool sameJson(Object? a, Object? b) => switch ((a, b)) {
  (final List<Object?> x, final List<Object?> y) =>
    x.length == y.length && x.indexed.every((e) => sameJson(e.$2, y[e.$1])),
  (final Map<Object?, Object?> x, final Map<Object?, Object?> y) =>
    x.length == y.length &&
        x.entries.every(
          (e) => y.containsKey(e.key) && sameJson(e.value, y[e.key]),
        ),
  _ => a == b,
};

/// The read-only text of Default settings (VS Code's
/// `defaultSettings.json`): every setting at its default, under a
/// comment of what it does, grouped by the page its row is on (in the
/// order the pages first come in the list), so a line
/// can be copied into the file. [notes] are comment lines of a setting's
/// own, by id, after what it does: the keys' bindings, which only the app
/// can list.
String defaultSettingsText({Map<String, List<String>> notes = const {}}) {
  final out = StringBuffer(
    '// Default settings: every setting at its default. Read-only.\n'
    '// Copy a line into settings.json to change it there.\n'
    '{\n',
  );
  // By page, in the order the pages first come in the list.
  final pages = <String, List<SettingInfo>>{};
  for (final s in settingsList) {
    (pages[s.page] ??= []).add(s);
  }
  final sorted = [for (final l in pages.values) ...l];
  String? page;
  for (final (i, s) in sorted.indexed) {
    if (s.page != page) {
      if (page != null) out.write('\n');
      page = s.page;
      out.write('  // $page\n');
    }
    out
      ..write('\n')
      ..write('  // ${s.description}\n');
    if (s.valuesJson.isNotEmpty) {
      out.write('  // One of: ${s.valuesJson.join(', ')}.\n');
    }
    if (s.itemsJson.isNotEmpty) {
      out.write('  // Each item one of: ${s.itemsJson.join(', ')}.\n');
    }
    if (s.minimum != null || s.maximum != null) {
      out.write('  // From ${_num(s.minimum)} to ${_num(s.maximum)}.\n');
    }
    for (final line in notes[s.id] ?? const <String>[]) {
      out.write('  // $line\n');
    }
    final comma = i == sorted.length - 1 ? '' : ',';
    out.write('  ${jsonEncode(s.id)}: ${oneLineJson(s.defaultValue)}$comma\n');
  }
  out.write('}\n');
  return out.toString();
}

String _num(num? n) => switch (n) {
  null => 'any',
  final n when n == n.roundToDouble() => n.toInt().toString(),
  final n => n.toString(),
};

/// [v] on one line, as Default settings writes a value and the JSON
/// view's completion offers it: a list's items after a space.
String oneLineJson(Object? v) => switch (v) {
  final List<Object?> l when l.isEmpty => '[]',
  final List<Object?> l => '[${l.map(jsonEncode).join(', ')}]',
  _ => jsonEncode(v),
};
