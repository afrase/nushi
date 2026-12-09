/// How well [pattern] matches [word], as VS Code's suggest list filters
/// (`filters.ts`' `fuzzyScore`, in a smaller form): each of the pattern's
/// characters in order, case aside, the first on a word start
/// (`matchOnWordStartOnly`), and more for a run of them, a word start
/// and the same case. A word starts at its first character, after one of
/// `."-_/: [` and at a capital after a small letter. Null when it doesn't
/// match; else the score and where each character matched, for
/// highlighting. An empty pattern matches everything alike.
({int score, List<int> at})? fuzzyScore(String pattern, String word) {
  final m = pattern.length;
  final n = word.length;
  if (m == 0) return (score: 0, at: const []);
  if (m > n) return null;
  final p = pattern.toLowerCase();
  final w = word.toLowerCase();
  final starts = [for (var j = 0; j < n; j++) _startsWord(word, j)];
  const none = -1 << 30;
  // best[i][j]: the best score with pattern[i] matched at word[j]; from:
  // where pattern[i - 1] matched for it.
  final best = List.generate(m, (_) => List.filled(n, none));
  final from = List.generate(m, (_) => List.filled(n, -1));
  int gain(int i, int j, {required bool run}) =>
      1 +
      (pattern.codeUnitAt(i) == word.codeUnitAt(j) ? 1 : 0) +
      (run ? 5 : 0) +
      (starts[j] ? (j == 0 ? 8 : 6) : 0);
  for (var j = 0; j < n; j++) {
    if (starts[j] && w.codeUnitAt(j) == p.codeUnitAt(0)) {
      best[0][j] = gain(0, j, run: false);
    }
  }
  for (var i = 1; i < m; i++) {
    final prev = best[i - 1];
    var top = none; // the best of prev[0 .. j - 2]
    var topAt = -1;
    for (var j = 1; j < n; j++) {
      if (j >= 2 && prev[j - 2] > top) {
        top = prev[j - 2];
        topAt = j - 2;
      }
      if (w.codeUnitAt(j) != p.codeUnitAt(i)) continue;
      final gap = top == none ? none : top + gain(i, j, run: false);
      final run = prev[j - 1] == none
          ? none
          : prev[j - 1] + gain(i, j, run: true);
      if (run >= gap && run != none) {
        best[i][j] = run;
        from[i][j] = j - 1;
      } else if (gap != none) {
        best[i][j] = gap;
        from[i][j] = topAt;
      }
    }
  }
  var end = -1;
  for (var j = 0; j < n; j++) {
    if (best[m - 1][j] != none &&
        (end < 0 || best[m - 1][j] > best[m - 1][end])) {
      end = j;
    }
  }
  if (end < 0) return null;
  final at = List.filled(m, 0);
  for (var i = m - 1, j = end; i >= 0; i--) {
    at[i] = j;
    j = from[i][j];
  }
  // A pattern that is the whole word scores above every partial one.
  final whole = m == n ? 20 : 0;
  return (score: best[m - 1][end] + whole, at: at);
}

const _separators = '."-_/: [';

bool _startsWord(String word, int j) {
  if (j == 0) return true;
  final before = word[j - 1];
  if (_separators.contains(before)) return true;
  final c = word.codeUnitAt(j);
  final b = word.codeUnitAt(j - 1);
  final upper = c >= 0x41 && c <= 0x5a;
  final lowerBefore = b >= 0x61 && b <= 0x7a;
  return upper && lowerBefore;
}
