import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_card.dart';
import 'package:nushi/theme/theme.dart';

import 'github_fixture.dart' show item;
import 'harness.dart';

void main() {
  test(
    "an item's state is a tone, its pill's ink and fill as a NotePill's",
    () {
      final issue = item(2, 'Add a Mul function', pull: false);
      for (final (it, pull, tone) in <(GitHubItem?, bool, NoteTone)>[
        (null, true, NoteTone.muted),
        (item(1, 'Open'), true, NoteTone.githubGood),
        (item(1, 'Draft', draft: true), true, NoteTone.muted),
        (item(1, 'Merged', state: 'merged'), true, NoteTone.subagent),
        (item(1, 'Closed', state: 'closed'), true, NoteTone.crashed),
        (issue, false, NoteTone.githubGood),
        (issue.deepCopy()..state = 'closed', false, NoteTone.subagent),
        (
          issue.deepCopy()
            ..state = 'closed'
            ..stateReason = 'not_planned',
          false,
          NoteTone.muted,
        ),
      ]) {
        expect(itemLook(it, pull: pull).$2, tone, reason: it?.title);
      }
      expect(NotePill.colors(Tokens.dark, NoteTone.subagent), (
        Tokens.dark.subagentAccent,
        Tokens.dark.subagentTint,
      ));
      expect(NotePill.colors(Tokens.dark, NoteTone.muted), (
        Tokens.dark.textMuted,
        Tokens.dark.selected,
      ));
    },
  );

  testWidgets("a merged pull request's pill: its tone's ink on its fill", (
    tester,
  ) async {
    await tester.pumpWidget(
      themed(ItemStatePill(item(1, 'Merged', state: 'merged'))),
    );
    final fill =
        tester
                .widget<Container>(
                  find.descendant(
                    of: find.byType(ItemStatePill),
                    matching: find.byType(Container),
                  ),
                )
                .decoration!
            as BoxDecoration;
    expect(fill.color, Tokens.dark.subagentTint);
    expect(
      tester.widget<Text>(find.text('Merged')).style?.color,
      Tokens.dark.subagentAccent,
    );
  });
}
