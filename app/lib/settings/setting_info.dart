import 'dart:convert';

import 'package:nushi/gen/settings_list.dart';

/// One setting of the settings file, as the one list of them has it
/// (`internal/usersettings/list.json`, ADR 0166; written as Dart into
/// `lib/gen/settings_list.dart` by `make gen`): its id, type, default,
/// what it may be, what it does in a line, where its row is and which
/// program applies it. Default settings is made from it, a row's Changed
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
  });

  /// Its key in the file: dotted, lower camel case.
  final String id;

  /// `boolean`, `integer`, `number`, `string`, `enum`, `stringList` or
  /// `stringMap`.
  final String type;

  /// Its default as compact JSON.
  final String defaultJson;

  /// What it does, in a line.
  final String description;

  /// Where its row is: the page, the group and the row's label, joined by
  /// ›.
  final String row;

  /// `app` or `daemon`: the program that applies it.
  final String program;

  /// An enum's values, or the numbers a number may be, as text.
  final List<String> values;
  final num? minimum;
  final num? maximum;
  final int? maxLength;
  final bool oneLine;
  final bool nullable;

  /// A string map's keys.
  final List<String> keys;

  /// [values] as JSON text: an enum's quoted, a number's as they are.
  List<String> get valuesJson =>
      type == 'enum' ? [for (final v in values) jsonEncode(v)] : values;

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
/// can be copied into the file.
String defaultSettingsText() {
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
    if (s.values.isNotEmpty) {
      out.write('  // One of: ${s.valuesJson.join(', ')}.\n');
    }
    if (s.minimum != null || s.maximum != null) {
      out.write('  // From ${_num(s.minimum)} to ${_num(s.maximum)}.\n');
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
