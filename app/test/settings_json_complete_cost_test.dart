// What settings.json's completion costs a typed key on a big file (ADR
// 0166): its reading of where the caret is starts at the caret's line,
// so a key reads that line's tokens and one past them, whatever the
// file's size, and never joins the whole text. The first key after the
// view opens reads up to the caret once, and the list opening at a key
// reads the object whole, once, for the keys it has; a jump then reads
// from the last place kept before it.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/settings/json_spot.dart' show JsonReader;
import 'package:nushi/settings/json_tokens.dart';
import 'package:sumi/testing.dart' show CoreStats;

import 'harness.dart';
import 'ime_helpers.dart';
import 'settings_harness.dart' show settingsFake;
import 'settings_json_harness.dart';

/// Tokens a typed key may read: the caret's line and one past it.
const _perKey = 16;

void main() {
  // An invented file of about a megabyte: 28,000 made-up keys.
  final keys = [
    for (var i = 0; i < 28000; i++) '  "made.up.key$i": "some text $i",',
  ];
  final text =
      '{\n'
      '  "first.made.up": "",\n'
      '${keys.join('\n')}\n'
      '  "last.made.up": "",\n'
      '  \n'
      '}\n';

  /// Types [letters] a key at a time at [line], [column], then at the
  /// places of [then], each key's tokens read and units joined recorded.
  Future<List<(int, int)>> typeAt(
    WidgetTester tester,
    int line,
    int column,
    String letters, {
    List<(int, int, String)> then = const [],
  }) async {
    final d = await jsonApp(tester, settingsFake()..settingsText = text);
    await openJson(tester);
    final out = <(int, int)>[];
    for (final (line, column, letters) in [(line, column, letters), ...then]) {
      await typeInJson(tester, d, line, '', column: column);
      for (final ch in letters.split('')) {
        final read = JsonLexer.read;
        final joined = CoreStats.unitsJoined;
        await typeDeltas(tester, ch);
        await tester.pump();
        out.add((JsonLexer.read - read, CoreStats.unitsJoined - joined));
      }
    }
    await closeView(tester, d);
    return out;
  }

  test('the file is about a megabyte', () {
    expect(text.length, greaterThan(1000000));
  });

  testWidgets('letters in a value at the top read their line only', (
    tester,
  ) async {
    for (final (read, joined) in await typeAt(tester, 1, 20, 'abcdefghij')) {
      expect(read, lessThanOrEqualTo(_perKey));
      expect(joined, 0, reason: 'the text is never joined');
    }
  }, variant: onMac);

  testWidgets('at the end the first letter reads up to the caret once, '
      'the rest their line; a jump reads from the last kept place', (
    tester,
  ) async {
    final keys = await typeAt(
      tester,
      28002,
      19,
      'abcdefghij',
      then: [(14000, 19, 'abc')],
    );
    expect(keys.first.$1, greaterThan(28000 * 4), reason: 'the whole file');
    for (final (read, joined) in keys.skip(1).take(9)) {
      expect(read, lessThanOrEqualTo(_perKey));
      expect(joined, 0);
    }
    final jump = keys[10].$1;
    expect(jump, lessThanOrEqualTo(JsonReader.keptEvery + _perKey));
    for (final (read, joined) in keys.skip(11)) {
      expect(read, lessThanOrEqualTo(_perKey));
      expect(joined, 0);
    }
  }, variant: onMac);

  testWidgets('a key typed at the end: the object read whole as the list '
      'opens, then its line only', (tester) async {
    final keys = await typeAt(tester, 28003, 2, '"slaft');
    expect(keys.first.$1, greaterThan(28000 * 4), reason: 'its other keys');
    for (final (read, joined) in keys.skip(1)) {
      expect(read, lessThanOrEqualTo(_perKey));
      expect(joined, 0);
    }
  }, variant: onMac);
}
