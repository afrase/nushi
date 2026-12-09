// The suggest list's matching (`fuzzy_score.dart`), as VS Code's
// `filters.ts` scores it for settings.json (autocomplete-facts §2).
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/text/fuzzy_score.dart';

void main() {
  test('letters in order from the opening quote', () {
    expect(fuzzyScore('"fsz', '"editor.fontSize"'), isNotNull);
    expect(fuzzyScore('"EDI', '"editor.fontSize"'), isNotNull);
    expect(fuzzyScore('"zf', '"editor.fontSize"'), isNull);
  });

  test('bare, the first letter starts a word', () {
    expect(fuzzyScore('fon', '"editor.fontSize"'), isNotNull);
    expect(fuzzyScore('size', '"editor.fontSize"'), isNotNull);
    expect(fuzzyScore('ize', '"editor.fontSize"'), isNull);
  });

  test('runs and word starts score more, the whole word most', () {
    final run = fuzzyScore('"font', '"editor.fontSize"')!.score;
    final scattered = fuzzyScore('"eoti', '"editor.fontSize"')!.score;
    expect(run, greaterThan(scattered));
    expect(
      fuzzyScore('"on"', '"on"')!.score,
      greaterThan(fuzzyScore('"on', '"on"')!.score),
    );
    expect(fuzzyScore('"fsz', '"editor.fontSize"')!.at, [0, 8, 12, 14]);
  });
}
