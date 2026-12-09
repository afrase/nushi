import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_issue.dart';
import 'package:nushi/github/pulls/github_pull.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';

import 'fake_daemon.dart';
import 'github_fixture.dart' as gh;
import 'harness.dart';
import 'one_spinner.dart';
import 'pull_fixture.dart';

// A press whose call ends by reading the pull request or the issue again
// (a disable, a post, a re-run) holds its control until the page shows
// what changed; the page's "Updated…" line stays still meanwhile, so one
// thing moves for the wait (docs/design.md's Waiting words move).

/// The page's line ("Updated just now"), wherever it is.
Finder get _line => find.byKey(const ValueKey('pull-kept'));

/// Whether the line spins (", refreshing" after its spinner).
bool _lineSpins(WidgetTester tester) => find
    .descendant(of: _line, matching: find.byType(Spinner), matchRoot: true)
    .evaluate()
    .isNotEmpty;

void main() {
  setUpAll(loadFonts);

  for (final width in [1700.0, 900.0]) {
    testWidgets('the tab: Disable auto-merge holds Disabling… through the '
        'read after it, the line still (${width.toInt()} wide)', (
      tester,
    ) async {
      Completer<GetGitHubPullResponse>? read;
      final (d, _) = await openPullTab(
        tester,
        mergePull('auto'),
        size: Size(width, 900),
        more: (input) => switch (input) {
          DisableGitHubAutoMergeRequest() => DisableGitHubAutoMergeResponse(),
          GetGitHubPullRequest() => read?.future,
          _ => null,
        },
      );
      read = Completer();
      await tester.tap(buttonLabeled('Disable auto-merge').first);
      await tester.pump();
      await tester.pump(Waits.slow + Waits.loading);
      await render(
        tester,
        find.byType(MaterialApp),
        'pull_tab_disabling_${width.toInt()}',
      );
      expect(buttonLabeled('Disabling…'), findsOne);
      expect(_lineSpins(tester), isFalse);
      expectOneSpinner(tester, find.byType(GitHubPullPane), reason: 'reading');
      read.complete(GetGitHubPullResponse(pull: mergePull('ready')));
      await tester.pumpAndSettle();
      expect(buttonLabeled('Disabling…'), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets("the tab: a comment's Posting… holds through the read after "
      'it, the line still', (tester) async {
    Completer<GetGitHubPullResponse>? read;
    // Tall, so the line at the page's top and the box both show.
    final (d, _) = await openPullTab(
      tester,
      fixturePull(),
      size: const Size(1700, 2400),
      more: (input) => switch (input) {
        AddGitHubCommentRequest() => AddGitHubCommentResponse(),
        GetGitHubPullRequest() => read?.future,
        _ => null,
      },
    );
    final box = find.byType(TextField).last;
    expect(_line.hitTestable(), findsOne);
    expect(find.byType(TextField).last.hitTestable(), findsOne);
    await tester.enterText(box, 'Rebased on main.');
    await tester.pump();
    read = Completer();
    await tester.tap(buttonLabeled('Comment'));
    await tester.pump();
    await tester.pump(Waits.slow + Waits.loading);
    expect(buttonLabeled('Posting…'), findsOne);
    expect(_lineSpins(tester), isFalse);
    expectOneSpinner(tester, find.byType(GitHubPullPane), reason: 'posting');
    read.complete(GetGitHubPullResponse(pull: fixturePull()));
    await tester.pumpAndSettle();
    expect(buttonLabeled('Posting…'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the tab's own Refresh still says it on the line", (
    tester,
  ) async {
    Completer<GetGitHubPullResponse>? read;
    final (d, _) = await openPullTab(
      tester,
      fixturePull(),
      more: (input) => input is GetGitHubPullRequest ? read?.future : null,
    );
    await tester.pump(const Duration(seconds: 20)); // past the 10 s guard
    read = Completer();
    await tester.tap(find.byKey(const ValueKey('pull-refresh')));
    await tester.pump();
    await tester.pump();
    expect(_lineSpins(tester), isTrue);
    expectOneSpinner(tester, find.byType(GitHubPullPane), reason: 'refresh');
    read.complete(GetGitHubPullResponse(pull: fixturePull()));
    await tester.pumpAndSettle();
    await tester.pump(Waits.refreshShown);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the GitHub view's issue: Posting… holds through the read "
      'after it, the line still', (tester) async {
    Completer<GetGitHubIssueResponse>? read;
    final (_, d) = await gh.openView(
      tester,
      size: const Size(1100, 900),
      more: (input) => switch (input) {
        AddGitHubCommentRequest() => AddGitHubCommentResponse(),
        GetGitHubIssueRequest() => read?.future,
        _ => null,
      },
    );
    await tester.tap(find.text('Add a Mul function'));
    await tester.pumpAndSettle();
    final pane = find.byType(GitHubIssuePane);
    final box = find.descendant(of: pane, matching: find.byType(TextField));
    await tester.ensureVisible(box.last);
    await tester.pumpAndSettle();
    await tester.enterText(box.last, 'I can take it.');
    await tester.pump();
    read = Completer();
    await tester.tap(
      find.descendant(of: pane, matching: buttonLabeled('Comment')),
    );
    await tester.pump();
    await tester.pump(Waits.slow + Waits.loading);
    await render(tester, find.byType(MaterialApp), 'issue_posting');
    expect(buttonLabeled('Posting…'), findsOne);
    expectOneSpinner(tester, pane, reason: 'posting');
    read.complete(
      GetGitHubIssueResponse(
        issue: GitHubIssue(item: gh.item(2, 'Add a Mul function', pull: false)),
      ),
    );
    await tester.pumpAndSettle();
    expect(buttonLabeled('Posting…'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the GitHub view's pull request: Posting… holds through the "
      'read after it, the line still', (tester) async {
    Completer<GetGitHubPullResponse>? read;
    final (_, d) = await gh.openView(
      tester,
      size: const Size(1700, 2400),
      more: (input) => switch (input) {
        AddGitHubCommentRequest() => AddGitHubCommentResponse(),
        GetGitHubPullRequest() => read?.future,
        _ => null,
      },
    );
    await tester.sendKeyEvent(LogicalKeyboardKey.keyJ);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    final pane = find.byType(GitHubPullPane);
    final box = find.descendant(of: pane, matching: find.byType(TextField));
    expect(_line.hitTestable(), findsOne);
    expect(box.last.hitTestable(), findsOne);
    await tester.enterText(box.last, 'Rebased on main.');
    await tester.pump();
    read = Completer();
    await tester.tap(
      find.descendant(of: pane, matching: buttonLabeled('Comment')),
    );
    await tester.pump();
    await tester.pump(Waits.slow + Waits.loading);
    expect(buttonLabeled('Posting…'), findsOne);
    expect(_lineSpins(tester), isFalse);
    expectOneSpinner(tester, pane, reason: 'posting');
    read.complete(GetGitHubPullResponse(pull: fixturePull()));
    await tester.pumpAndSettle();
    expect(buttonLabeled('Posting…'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
