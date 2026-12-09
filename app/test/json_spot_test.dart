// The JSON view's reading of where the caret is (`json_spot.dart`), as
// VS Code's JSON completion reads it: a key or a value, the token a
// completion replaces, the object's other keys, a comment, and the comma
// rule, on whole and on broken text. `|` marks the caret.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/settings/json_spot.dart';

JsonSpot _at(String marked) {
  final caret = marked.indexOf('|');
  return jsonSpotAt(marked.replaceFirst('|', ''), caret);
}

typedef _Row = ({
  String text,
  JsonPlace place,
  String typed,
  String key,
  bool comma,
});

void main() {
  final rows = <String, _Row>{
    'an empty object': (
      text: '{|}',
      place: JsonPlace.key,
      typed: '',
      key: '',
      comma: false,
    ),
    'a quote opened before the end': (
      text: '{\n  "|\n}',
      place: JsonPlace.key,
      typed: '"',
      key: '',
      comma: false,
    ),
    'a key typed, unclosed': (
      text: '{\n  "edi|\n}',
      place: JsonPlace.key,
      typed: '"edi',
      key: 'edi',
      comma: false,
    ),
    'a key typed, closed, the caret inside': (
      text: '{\n  "ed|it"\n}',
      place: JsonPlace.key,
      typed: '"ed',
      key: 'edit',
      comma: false,
    ),
    'a key before another': (
      text: '{\n  "te|\n  "chats.sound": true\n}',
      place: JsonPlace.key,
      typed: '"te',
      key: 'te',
      comma: true,
    ),
    'a bare word where a key goes': (
      text: '{\n  term|\n}',
      place: JsonPlace.key,
      typed: 'term',
      key: 'term',
      comma: false,
    ),
    'after a value whose comma is missing': (
      text: '{\n  "a": 1\n  "|\n}',
      place: JsonPlace.key,
      typed: '"',
      key: '',
      comma: false,
    ),
    'after a comma, before a comment and the end': (
      text: '{\n  "a": 1,\n  | // later\n}',
      place: JsonPlace.key,
      typed: '',
      key: '',
      comma: false,
    ),
    'right after a colon': (
      text: '{\n  "appearance.mode":|\n}',
      place: JsonPlace.value,
      typed: '',
      key: 'appearance.mode',
      comma: false,
    ),
    'a value string opened': (
      text: '{\n  "appearance.mode": "li|\n}',
      place: JsonPlace.value,
      typed: '"li',
      key: 'appearance.mode',
      comma: false,
    ),
    'a value word before the next key': (
      text: '{\n  "chats.sound": tr|\n  "b": 2\n}',
      place: JsonPlace.value,
      typed: 'tr',
      key: 'chats.sound',
      comma: true,
    ),
    'a number value, its comma there': (
      text: '{\n  "terminal.fontSize": 1|4,\n  "b": 2\n}',
      place: JsonPlace.value,
      typed: '1',
      key: 'terminal.fontSize',
      comma: false,
    ),
    'a key with no colon yet': (
      text: '{\n  "a" |\n}',
      place: JsonPlace.none,
      typed: '',
      key: '',
      comma: false,
    ),
    'before the top object': (
      text: '// mine\n|{\n}',
      place: JsonPlace.none,
      typed: '',
      key: '',
      comma: false,
    ),
  };
  for (final MapEntry(key: name, value: row) in rows.entries) {
    test(name, () {
      final s = _at(row.text);
      expect(s.place, row.place, reason: 'place');
      if (row.place == JsonPlace.none) return;
      expect(s.typed, row.typed, reason: 'typed');
      expect(s.key, row.key, reason: 'key');
      expect(s.commaAfter, row.comma, reason: 'comma');
      expect(s.top, isTrue);
    });
  }

  test('a string is replaced whole, both quotes, closed or not', () {
    const closed = '{\n  "ed|it": 1\n}';
    final s = _at(closed);
    final text = closed.replaceFirst('|', '');
    expect(text.substring(s.start, s.end), '"edit"');
    expect(s.hasValue, isTrue, reason: 'only the key is replaced');
    expect(s.inString, isTrue);
    const open = '{\n  "ed|it\n}';
    final o = _at(open);
    expect(open.replaceFirst('|', '').substring(o.start, o.end), '"edit');
    expect(o.hasValue, isFalse);
    final before = _at('{\n  |"edit"\n}');
    expect(before.inString, isFalse, reason: 'before its opening quote');
    expect(before.start, before.end);
    final after = _at('{\n  "edit"|\n}');
    expect(after.place, JsonPlace.key, reason: 'its closing quote counts');
    expect(after.typed, '"edit"');
  });

  test("the object's other keys, before and after the caret", () {
    final s = _at(
      '{\n  "a": 1,\n  "|",\n  "b": {"inner": 2},\n  /* "c": 3 */\n  "d": [1]\n}',
    );
    expect(s.keys, {'a', 'b', 'd'});
    final own = _at('{\n  "a": 1,\n  "a|"\n}');
    expect(own.keys, {'a'}, reason: 'the other "a", not the one typed');
    expect(_at('{\n  "zz|": 1\n}').keys, isEmpty);
  });

  test('comments are nothing to complete', () {
    for (final text in [
      '{\n  // "te|\n}',
      '{\n  /* "te| */\n}',
      '{\n  /* not closed "te|\n}',
      '// top|\n{}',
    ]) {
      final s = _at(text);
      expect(s.place, JsonPlace.none, reason: text);
      expect(s.inComment, isTrue, reason: text);
    }
    expect(_at('{\n  "a": 1 /* x */|\n}').inComment, isFalse);
    expect(_at('{\n  "a": "// not a comment|"\n}').place, JsonPlace.value);
  });

  test('inside a nested object or list nothing is offered', () {
    final map = _at('{\n  "reply.cards": {\n    "|\n  }\n}');
    expect(map.place, JsonPlace.key);
    expect(map.top, isFalse);
    expect(_at('{\n  "chats.list": ["|\n}').place, JsonPlace.none);
  });

  test('escaped quotes stay inside their string', () {
    final s = _at(r'{"a": "x\"y|", "b": 1}');
    expect(s.place, JsonPlace.value);
    expect(s.typed, r'"x\"y');
    expect(s.keys, {'a', 'b'});
  });
}
