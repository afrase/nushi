// What settings.json's completion offers and inserts
// (`setting_choices.dart`), as VS Code's JSON completion and suggest list do
// (autocomplete-facts §2, §3), on an invented list of settings.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/settings/json_spot.dart';
import 'package:nushi/settings/setting_choices.dart';
import 'package:nushi/settings/setting_info.dart';

SettingInfo _s(
  String id,
  String type,
  String defaultJson, {
  List<String> values = const [],
  bool nullable = false,
}) => SettingInfo(
  id: id,
  type: type,
  defaultJson: defaultJson,
  description: 'What $id does.',
  row: 'Page › Group › Row',
  program: 'app',
  values: values,
  nullable: nullable,
);

final List<SettingInfo> _list = [
  _s('editor.fontSize', 'integer', '14'),
  _s('editor.wrap', 'enum', '"off"', values: ['off', 'on', 'bounded']),
  _s('chats.sound', 'boolean', 'false'),
  _s('look.theme', 'string', '"plain"'),
  _s('files.hidden', 'stringList', '[]'),
  _s('files.globs', 'stringList', '["*.md"]'),
  _s('reply.words', 'stringMap', '{"one":"first","two":"second"}'),
  _s('chats.limit', 'integer', 'null', nullable: true),
  _s('editor.indent', 'integer', '4', values: ['2', '4', '8']),
];

JsonSpot _at(String marked) {
  final caret = marked.indexOf('|');
  return jsonSpotAt(marked.replaceFirst('|', ''), caret);
}

List<String> _labels(String marked) {
  final spot = _at(marked);
  return [
    for (final r in rankChoices(settingChoices(spot, _list), spot.typed))
      r.choice.label,
  ];
}

/// [marked] after picking the row labelled [label], `[` and `]` around
/// what's selected after (only `|` when nothing is).
String _pick(String marked, String label) {
  final spot = _at(marked);
  final text = marked.replaceFirst('|', '');
  final c = settingChoices(spot, _list).firstWhere((c) => c.label == label);
  final e = settingEdit(c, spot);
  final s = e.selectStart;
  final t = e.selectEnd;
  final inserted = s == t
      ? '${e.text.substring(0, s)}|${e.text.substring(s)}'
      : '${e.text.substring(0, s)}[${e.text.substring(s, t)}]'
            '${e.text.substring(t)}';
  return text.replaceRange(e.start, e.end, inserted);
}

void main() {
  group('at a key', () {
    test('every setting not set yet, by id with only a quote typed', () {
      expect(_labels('{\n  "chats.sound": true,\n  "|\n}'), [
        'chats.limit',
        'editor.fontSize',
        'editor.indent',
        'editor.wrap',
        'files.globs',
        'files.hidden',
        'look.theme',
        'reply.words',
      ]);
    });

    test('filtered and ordered by the match as typed', () {
      expect(_labels('{\n  "fil|\n}'), ['files.globs', 'files.hidden']);
      expect(_labels('{\n  "ewr|\n}'), ['editor.wrap', 'reply.words']);
      expect(_labels('{\n  "wrap|\n}').first, 'editor.wrap');
    });

    test("each row says the setting's default, and what it does", () {
      final spot = _at('{\n  "|\n}');
      final rows = settingChoices(spot, _list);
      final size = rows.firstWhere((c) => c.label == 'editor.fontSize');
      expect(size.detail, '14');
      expect(size.description, 'What editor.fontSize does.');
      final globs = rows.firstWhere((c) => c.label == 'files.globs');
      expect(globs.detail, '["*.md"]');
    });

    test('nothing in a nested object, a list or a comment', () {
      expect(_labels('{\n  "reply.words": {\n    "|\n  }\n}'), isEmpty);
      expect(_labels('{\n  "files.globs": ["|\n}'), isEmpty);
      expect(_labels('{\n  // "|\n}'), isEmpty);
    });
  });

  group('at a value', () {
    test("an enum's values, its default marked, by label", () {
      final spot = _at('{\n  "editor.wrap": |\n}');
      final rows = rankChoices(settingChoices(spot, _list), spot.typed);
      expect(
        [for (final r in rows) r.choice.label],
        ['"bounded"', '"off"', '"on"'],
      );
      expect(rows[1].choice.detail, 'Default value');
    });

    test("a number's listed values, unquoted, its default marked", () {
      final spot = _at('{\n  "editor.indent": |\n}');
      final rows = rankChoices(settingChoices(spot, _list), spot.typed);
      expect([for (final r in rows) r.choice.label], ['2', '4', '8']);
      expect(rows[1].choice.detail, 'Default value');
      expect(_labels('{\n  "editor.indent": "|\n}'), isEmpty);
    });

    test('true and false for a boolean, null where it may be', () {
      expect(_labels('{\n  "chats.sound": |\n}'), ['false', 'true']);
      expect(_labels('{\n  "chats.limit": |\n}'), ['null']);
      expect(_labels('{\n  "editor.fontSize": |\n}'), ['14']);
      expect(_labels('{\n  "chats.sound": t|\n}'), ['true']);
    });

    test('after a quote only strings match', () {
      expect(_labels('{\n  "chats.sound": "|\n}'), isEmpty);
      expect(_labels('{\n  "editor.wrap": "o|\n}'), [
        '"off"',
        '"on"',
        '"bounded"',
      ], reason: 'any letters in order after the quote');
    });

    test('nothing for a key Nushi does not know', () {
      expect(_labels('{\n  "made.up": |\n}'), isEmpty);
    });

    test("a list's items are no values: its default alone, picked as one "
        'piece', () {
      final parts = _s(
        'rows.parts',
        'stringList',
        '["status","agent"]',
        values: ['status', 'agent', 'time'],
      );
      final byHost = _s('hosts.hidden', 'stringListMap', '{}');
      for (final (s, label) in [
        (parts, '["status", "agent"]'),
        (byHost, '{}'),
      ]) {
        final spot = _at('{\n  "${s.id}": |\n}');
        final rows = settingChoices(spot, [s]);
        expect([for (final r in rows) r.label], [label], reason: s.id);
        expect(rows.single.detail, 'Default value');
      }
      final spot = _at('{\n  "rows|"\n}');
      final c = settingChoices(spot, [parts]).single;
      final e = settingEdit(c, spot);
      expect(e.text, '"rows.parts": ["status", "agent"]');
      expect(e.reopen, isFalse, reason: 'not an enum to pick from');
    });
  });

  group('what a pick inserts', () {
    test('a default with nothing else to offer goes in selected', () {
      expect(
        _pick('{\n  "fs|"\n}', 'editor.fontSize'),
        '{\n  "editor.fontSize": [14]\n}',
      );
      expect(
        _pick('{\n  "|\n}', 'chats.sound'),
        '{\n  "chats.sound": [false]\n}',
      );
      expect(
        _pick('{\n  "|\n}', 'chats.limit'),
        '{\n  "chats.limit": [null]\n}',
      );
      expect(
        _pick('{\n  "the|\n}', 'look.theme'),
        '{\n  "look.theme": "[plain]"\n}',
        reason: "a string's inside its quotes",
      );
    });

    test('an enum leaves the caret after its colon to pick a value', () {
      final spot = _at('{\n  "wr|"\n}');
      final c = settingChoices(
        spot,
        _list,
      ).firstWhere((c) => c.label == 'editor.wrap');
      final e = settingEdit(c, spot);
      expect(e.reopen, isTrue);
      expect(e.tabOut, isTrue);
      expect(_pick('{\n  "wr|"\n}', 'editor.wrap'), '{\n  "editor.wrap": |\n}');
    });

    test('lists and objects', () {
      expect(
        _pick('{\n  "|\n}', 'files.hidden'),
        '{\n  "files.hidden": [|]\n}',
      );
      expect(
        _pick('{\n  "|\n}', 'files.globs'),
        '{\n  "files.globs": ["*.md"]|\n}',
      );
      final spot = _at('{\n  "|\n}');
      final c = settingChoices(
        spot,
        _list,
      ).firstWhere((c) => c.label == 'reply.words');
      expect(
        settingEdit(c, spot, indent: '  ').text,
        '"reply.words": {\n    "one": "first",\n    "two": "second"\n  }',
      );
    });

    test('a comma unless a comma, a brace or the end follows', () {
      expect(
        _pick('{\n  "|\n  "chats.sound": true\n}', 'editor.fontSize'),
        '{\n  "editor.fontSize": [14],\n  "chats.sound": true\n}',
      );
      expect(
        _pick('{\n  "|",\n  "chats.sound": true\n}', 'editor.fontSize'),
        '{\n  "editor.fontSize": [14],\n  "chats.sound": true\n}',
      );
      expect(
        _pick('{\n  "editor.wrap": |\n  "a": 1\n}', '"on"'),
        '{\n  "editor.wrap": "on",|\n  "a": 1\n}',
      );
    });

    test('a key that has a value is renamed only', () {
      expect(
        _pick('{\n  "edi|": 12\n}', 'editor.fontSize'),
        '{\n  "editor.fontSize"|: 12\n}',
      );
    });

    test('a value replaces the token, quotes never doubled', () {
      expect(
        _pick('{\n  "editor.wrap": "o|"\n}', '"on"'),
        '{\n  "editor.wrap": "on"|\n}',
      );
      expect(
        _pick('{\n  "editor.wrap": "bo|\n}', '"bounded"'),
        '{\n  "editor.wrap": "bounded"|\n}',
      );
    });
  });
}
