import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/settings_list.dart';
import 'package:nushi/settings/setting_info.dart';

void main() {
  test('the Dart list is the one list of settings, entry for entry', () {
    final list = jsonDecode(
      File('../internal/usersettings/list.json').readAsStringSync(),
    ) as List<Object?>;
    expect(
      settingsList.map((s) => s.id),
      list.map((e) => (e! as Map)['id']),
      reason: 'run make gen',
    );
    for (final (i, e) in list.indexed) {
      final m = e! as Map<String, Object?>;
      final s = settingsList[i];
      expect(sameJson(s.defaultValue, m['default']), isTrue, reason: s.id);
      expect(s.description, m['description'], reason: s.id);
      expect(s.type, m['type'], reason: s.id);
      expect(s.row, m['row'], reason: s.id);
      expect(s.values, m['values'] ?? const <String>[], reason: s.id);
      expect(s.noRow, m['noRow'] ?? false, reason: s.id);
    }
  });

  test('Default settings reads as JSON with comments, every default', () {
    final text = defaultSettingsText();
    final json = text
        .split('\n')
        .where((l) => !l.trimLeft().startsWith('//'))
        .join('\n');
    final read = jsonDecode(json) as Map<String, Object?>;
    expect(read.keys.toSet(), {for (final s in settingsList) s.id});
    expect(
      RegExp(r'^  // Terminal$', multiLine: true).allMatches(text),
      hasLength(1),
    );
    for (final s in settingsList) {
      expect(sameJson(read[s.id], s.defaultValue), isTrue, reason: s.id);
    }
    expect(text, contains("  // The terminal's font size, in points.\n"));
    expect(text, contains('  // From 10 to 20.\n  "terminal.fontSize": 12.5'));
    expect(text, contains('  // One of: "system", "light", "dark".\n'));
    expect(text, contains('  // One of: 2, 4, 8.\n  "files.tabSize": 4'));
    expect(
      text,
      contains(
        '  // Each item one of: "status", "agent", "branch", "project", '
        '"time", "model".\n  "sidebar.rowShows": ["status", "agent", "branch", '
        '"project"]',
      ),
    );
  });
}
