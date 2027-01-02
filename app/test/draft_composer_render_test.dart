// Light and dark renders of the local draft composer in the main pane.
// Run `make renders TEST=test/draft_composer_render_test.dart`.

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/draft_composer.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Agent;
import 'package:nushi/theme/theme.dart';

import 'draft_composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_composer_fixture.dart' show picture;

void main() {
  setUpAll(loadFonts);

  for (final b in renderThemes) {
    Future<void> check(
      WidgetTester tester,
      LocalDraft local,
      Size size,
      String name,
    ) async {
      viewport(tester, size, ratio: 2);
      local.draft.askFocus();
      await tester.pumpWidget(
        themed(
          DraftComposer(local),
          tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
          banner: false,
        ),
      );
      await decodeImages(tester);
      await tester.pumpAndSettle();
      final field = tester.state<EditableTextState>(find.byType(EditableText));
      expect(field.widget.focusNode.hasPrimaryFocus, isTrue);
      expectTextInside(tester, size.width);
      await checkView(
        tester,
        find.byType(MaterialApp),
        'draft_composer_${name}_${b.name}',
      );
    }

    LocalDraft draft() => LocalDrafts(tempDir('dc').path).create();

    testWidgets('an empty draft, ${b.name}', (tester) async {
      await check(tester, draft(), const Size(1100, 760), 'empty');
    }, variant: onMac);

    testWidgets('a draft with a file and an image, ${b.name}', (tester) async {
      final local = draft()
        ..agent.value = 'deshi'
        ..folder.value = '/projects/bakery'
        ..worktree.value = true
        ..draft.text.text =
            'Add the rye to the weekend list, and bake it at the '
            'temperatures in the sheet.\n\n'
            '```py\nbake("rye", hours=12)\n```\n'
        ..draft.files.value = [
          const AttachedFile(
            name: 'oven-temperatures.csv',
            size: 18432,
            path: '/projects/bakery/oven-temperatures.csv',
          ),
        ]
        ..draft.images.value = [await picture(tester, 96, 64)];
      await check(tester, local, const Size(1100, 760), 'filled');
    }, variant: onMac);

    testWidgets('images restored and missing, ${b.name}', (tester) async {
      final local =
          restored(tempDir('dc'), [
              await picture(tester, 96, 64),
              await picture(tester, 64, 64),
              await picture(tester, 64, 96),
            ], lost: 1)
            ..agent.value = 'deshi'
            ..folder.value = '/projects/bakery'
            ..draft.text.text = 'Match the crust in these.';
      await check(tester, local, const Size(1100, 760), 'missing');
    }, variant: onMac);

    testWidgets('a narrow pane, long names and text, ${b.name}', (
      tester,
    ) async {
      agentList.value = {
        'baker': Agent(
          name: 'baker',
          title: 'The overnight sourdough and pastry baker',
        ),
      };
      final local = draft()
        ..agent.value = 'baker'
        ..folder.value = '/projects/the-bakery-on-the-corner-by-the-old-mill'
        ..worktree.value = true
        ..draft.text.text = [
          for (var day = 1; day <= 14; day++) 'Day $day: feed the starter.',
        ].join('\n');
      await check(tester, local, const Size(300, 700), 'narrow');
    }, variant: onMac);
  }
}
