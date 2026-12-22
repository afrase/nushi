// GitHub's good states (a passed check, an approval, an open pull request)
// in the themes whose `done` is a yellow green (ADR 0086's amendment of
// 2026-12-22): each drawn in `githubGood`, a true green. Renders to look at
// (`make renders TEST=test/github_good_test.dart`), each theme's both sets.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/nord.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'pull_fixture.dart';

/// A garden planner's pull request: checks passed, running and failed, one
/// reviewer's approval and one still to come, a thread resolved.
GitHubPull _pull() => GitHubPull(
  item: GitHubItem(
    ref: GitHubRef(host: 'github.com', repo: 'octo/greenhouse', number: 84),
    id: 'PR_84',
    pull: true,
    title: 'Water the seedlings by soil, not by the clock',
    url: 'https://github.com/octo/greenhouse/pull/84',
    state: 'open',
    author: 'fern',
    updatedMs: msAgo(const Duration(minutes: 4)),
    createdMs: msAgo(const Duration(hours: 5)),
    checks: 'failure',
    review: 'approved',
    headOid: 'b' * 40,
  ),
  body: 'Each bed is watered when its soil is dry.',
  base: 'main',
  head: 'water-by-soil',
  headRepo: 'octo/greenhouse',
  baseOid: 'a' * 40,
  headOid: 'b' * 40,
  mergeable: 'mergeable',
  mergeState: 'blocked',
  merge: GitHubMerge(canMerge: true, blocks: ['checks_failing']),
  additions: 48,
  deletions: 12,
  changedFiles: 3,
  commits: 3,
  reviewers: [
    GitHubReviewer(login: 'basil', state: 'approved'),
    GitHubReviewer(login: 'olive', state: 'requested'),
  ],
  reviews: [
    said('basil', 'The beds look happier.', review: 'approved', id: 'R1'),
  ],
  conversation: [
    said('basil', 'The beds look happier.', review: 'approved', id: 'R1'),
  ],
  threads: [
    thread('T1', 'beds/water.py', 12, [
      said('basil', 'Rain counts as watering too?', reviewId: 'R1'),
      said('fern', 'It does now.', reviewId: 'R2'),
    ], resolved: true),
  ],
  checks: [
    check('frost warnings', state: 'failure', required: true, id: 41),
    check('seed catalogue', state: 'in_progress', id: 42),
    for (final n in ['beds', 'soil sensors', 'compost', 'lint', 'docs'])
      check(n, required: n == 'beds'),
  ],
);

/// What the window draws in [ink]: an icon, a fill, or a run's words.
Set<String> _drawnIn(WidgetTester tester, Color ink) {
  final out = <String>{};
  for (final w in tester.allWidgets) {
    switch (w) {
      case Icon(:final color, :final icon) when color == ink:
        out.add('icon ${icon?.codePoint}');
      case ColoredBox(:final color) when color == ink:
        out.add('fill');
      case DecoratedBox(decoration: BoxDecoration(:final color))
          when color == ink:
        out.add('fill');
      case RichText(:final text):
        text.visitChildren((s) {
          if (s is TextSpan && s.text != null && s.style?.color == ink) {
            out.add(s.text!);
          }
          return true;
        });
    }
  }
  return out;
}

void main() {
  setUpAll(loadFonts);

  // Nord's: its done is no other token's color, so what is left in it
  // shows. Only the lines added keep it, a diff's count.
  testWidgets("a pull request's good states take githubGood, and only its "
      'added lines keep done', (tester) async {
    colorTheme.value = 'nord';
    final (d, _) = await openPullTab(
      tester,
      _pull(),
      size: const Size(1440, 1000),
      details: true,
      commits: fixtureCommits(many: true),
    );
    expect(_drawnIn(tester, nordDark.done), {'+48'});
    expect(
      _drawnIn(tester, nordDark.githubGood),
      containsAll([
        'fill', // the segments' bars
        'Open',
        'Resolved',
        'icon ${Icons.check.codePoint}', // basil's approval, a commit
        'icon ${Icons.check_circle_outline.codePoint}', // the review
      ]),
    );
    await tester.tap(find.textContaining('Checks  '));
    await tester.pumpAndSettle();
    expect(_drawnIn(tester, nordDark.done), {'+48'});
    expect(_drawnIn(tester, nordDark.githubGood), contains('5 passed'));
    await closeView(tester, d);
  }, variant: onMac);

  for (final id in ['tokyo-night', 'nord', 'solarized']) {
    for (final b in Brightness.values) {
      renderTest("$id, ${b.name}: a pull request's good states", (
        tester,
      ) async {
        colorTheme.value = id;
        final (d, _) = await openPullTab(
          tester,
          _pull(),
          size: const Size(1440, 1000),
          brightness: b,
          details: true,
          commits: fixtureCommits(many: true),
        );
        final name = 'github_good_${id}_${b.name}';
        await render(tester, find.byType(NushiApp), '${name}_overview');
        await tester.tap(find.textContaining('Checks  '));
        await tester.pumpAndSettle();
        await render(tester, find.byType(NushiApp), '${name}_checks');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
