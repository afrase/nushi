import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/composer_card.dart';
import 'package:nushi/composer/draft_composer.dart';
import 'package:nushi/composer/file_cards.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Agent;
import 'package:nushi/images/images.dart';

import 'draft_composer_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_composer_fixture.dart' show picture;

void main() {
  setUpAll(loadFonts);

  testWidgets('each draft has its own cards, and a × takes off only its '
      'own', (tester) async {
    final create = unsavedDrafts();
    final image = await picture(tester, 40, 40);
    final a = create()
      ..draft.files.value = [
        const AttachedFile(name: 'oven.csv', size: 2048, path: '/b/oven.csv'),
        const AttachedFile(name: 'rye.pdf', size: 4096, path: '/b/rye.pdf'),
      ]
      ..draft.images.value = [image];
    final b = create()
      ..draft.files.value = [
        const AttachedFile(name: 'flour.txt', size: 512, path: '/b/flour.txt'),
      ];
    Finder remove(Finder card) =>
        find.descendant(of: card, matching: find.byTooltip('Remove'));
    final pane = await draftPane(tester);

    await pane.show(a);
    await decodeImages(tester);
    expect(find.byType(FileCard), findsNWidgets(2));
    await tester.tap(remove(find.widgetWithText(FileCard, 'oven.csv')));
    await tester.pumpAndSettle();
    expect(a.draft.files.value.single.name, 'rye.pdf');
    expect(find.byType(Thumbnails), findsOneWidget);

    await pane.show(b);
    await tester.enterText(draftField, 'Order more flour');
    expect(find.text('flour.txt'), findsOneWidget);
    expect(find.text('rye.pdf'), findsNothing);
    expect(find.byType(Thumbnails), findsNothing);
    await tester.tap(remove(find.byType(FileCard)));
    await tester.pumpAndSettle();
    expect(find.byType(FileCard), findsNothing);
    expect(b.draft.files.value, isEmpty);

    await pane.show(a);
    await decodeImages(tester);
    expect(a.draft.text.text, isEmpty);
    expect(find.text('rye.pdf'), findsOneWidget);
    expect(find.text('oven.csv'), findsNothing);
    final shown = tester.widget<Thumbnails>(find.byType(Thumbnails));
    expect(shown.images.single, same(image));
    await tester.tap(remove(find.byType(Thumbnails)));
    await tester.pumpAndSettle();
    expect(a.draft.images.value, isEmpty);
    expect(find.byType(Thumbnails), findsNothing);
    expect(find.text('rye.pdf'), findsOneWidget);
  }, variant: onMac);

  testWidgets('an image that couldn’t be read has a card that only says '
      'so, after the others', (tester) async {
    final one = await picture(tester, 40, 40);
    final two = await picture(tester, 60, 40);
    final a = restored(tempDir('dc'), [one, two], lost: 1);
    final missing = a.missingImages.value;
    expect(missing, hasLength(1));
    final pane = await draftPane(tester);
    await pane.show(a);
    await decodeImages(tester);

    final card = find
        .ancestor(
          of: find.text('Couldn’t load the image'),
          matching: find.byType(Container),
        )
        .first;
    final image = tester.getRect(find.byType(Thumbnails));
    expect(tester.getRect(card).left - image.right, 6);
    expect(tester.getSize(card).height, 44);
    expect(
      find.descendant(of: card, matching: find.byType(Pressable)),
      findsNothing,
    );
    expect(find.byTooltip('Remove'), findsOneWidget); // Only the loaded image.

    await tester.tap(find.byTooltip('Remove'));
    await tester.pumpAndSettle();
    expect(find.byType(Thumbnails), findsNothing);
    expect(card, findsOneWidget);
    expect(a.missingImages.value, missing);

    // Show one card per missing image even when the draft has no other content.
    await pane.show(restored(tempDir('dc'), [one, two], lost: 2));
    await tester.pumpAndSettle();
    expect(find.text('Couldn’t load the image'), findsNWidgets(2));
  }, variant: onMac);

  testWidgets('a resize keeps the field, its focus and a composition; the '
      'card and its folder stay centred as one', (tester) async {
    final a = unsavedDrafts()()
      ..agent.value = 'deshi'
      ..folder.value = '/projects/bakery';
    final pane = await draftPane(tester, const Size(1700, 900));
    await pane.show(a);
    const composing = TextEditingValue(
      text: 'rye にほん',
      selection: TextSelection.collapsed(offset: 7),
      composing: TextRange(start: 4, end: 7),
    );
    a.draft.text.value = composing;
    final field = draftEditable(tester);
    for (final (width, card) in [
      (1700.0, 800.0),
      (720.0, 672.0),
      (320.0, 272.0),
    ]) {
      viewport(tester, Size(width, 900));
      await tester.pumpAndSettle();
      expect(draftEditable(tester), same(field));
      expect(draftFocused(tester), isTrue);
      expect(a.draft.text.value, composing);

      final box = tester.getRect(find.byType(BoxCard));
      expect(box.width, card, reason: 'at $width');
      expect(box.center.dx, width / 2);
      final folder = tester.getRect(
        find.ancestor(of: find.text('bakery'), matching: find.byType(Wrap)),
      );
      // The field above the pane is 50 pt tall. The folder row has 3 pt
      // of padding at the top and bottom.
      expect((box.top + folder.bottom + 3) / 2, closeTo((50 + 900) / 2, 0.5));
      expect(folder.top - 3 - box.bottom, closeTo(10, 0.01));
      // Roomy at any width: the agent is under the text, not beside it.
      final text = tester.getRect(draftField);
      final mark = tester.getRect(find.byType(AgentMark));
      expect(mark.top, greaterThan(text.bottom));
    }
    a.draft.text.clearComposing();
  }, variant: onMac);

  testWidgets('it says whom and where it’s for, with nothing to press', (
    tester,
  ) async {
    final a = unsavedDrafts()();
    final pane = await draftPane(tester);
    await pane.show(a);
    expect(find.text('Write a message'), findsOneWidget);
    expect(find.text('No folder'), findsOneWidget);
    expect(find.text('New worktree'), findsNothing);
    expect(find.byType(AgentMark), findsNothing);
    final empty = tester.getRect(find.byType(BoxCard));

    a
      ..agent.value = 'deshi'
      ..folder.value = '/projects/bakery'
      ..worktree.value = true;
    await tester.pumpAndSettle();
    expect(find.text('Message Deshi'), findsOneWidget);
    expect(find.text('Deshi'), findsOneWidget);
    expect(find.byType(AgentMark), findsOneWidget);
    expect(find.text('bakery'), findsOneWidget);
    expect(find.text('New worktree'), findsOneWidget);
    expect(tester.getRect(find.byType(BoxCard)), empty);
    expect(
      find.descendant(
        of: find.byType(DraftComposer),
        matching: find.byType(Pressable),
      ),
      findsNothing,
    );
  }, variant: onMac);

  testWidgets('long names take more lines, and past ten lines the text '
      'scrolls in its box', (tester) async {
    agentList.value = {
      'baker': Agent(
        name: 'baker',
        title: 'The overnight sourdough and pastry baker',
      ),
    };
    final a = unsavedDrafts()()
      ..agent.value = 'baker'
      ..folder.value = '/projects/the-bakery-on-the-corner-by-the-old-mill'
      ..worktree.value = true;
    final pane = await draftPane(tester, const Size(240, 700));
    await pane.show(a);
    await tester.pumpAndSettle();
    expectTextInside(tester, 240);
    for (final name in [
      'The overnight sourdough and pastry baker',
      'the-bakery-on-the-corner-by-the-old-mill',
    ]) {
      final shown = tester.renderObject<RenderParagraph>(
        find.descendant(of: find.text(name), matching: find.byType(RichText)),
      );
      final line = shown.getFullHeightForCaret(const TextPosition(offset: 0));
      expect(shown.size.height, greaterThan(line * 1.5), reason: name);
    }

    a.draft.text.text = List.filled(10, 'rye').join('\n');
    await tester.pumpAndSettle();
    final ten = tester.getSize(draftField).height;
    expect(draftEditable(tester).renderEditable.maxScrollExtent, 0);
    a.draft.text.text = List.filled(30, 'rye').join('\n');
    await tester.pumpAndSettle();
    expect(tester.getSize(draftField).height, ten);
    expect(
      draftEditable(tester).renderEditable.maxScrollExtent,
      greaterThan(0),
    );
  }, variant: onMac);

  testWidgets('a pane too short for it scrolls', (tester) async {
    final a = unsavedDrafts()()
      ..draft.text.text = List.filled(12, 'rye').join('\n')
      ..draft.files.value = [
        for (var i = 0; i < 8; i++)
          AttachedFile(name: 'rye$i.pdf', size: 4096, path: '/b/rye$i.pdf'),
      ];
    final pane = await draftPane(tester, const Size(400, 300));
    await pane.show(a);
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text('No folder'));
    await tester.pumpAndSettle();
    expect(tester.getRect(find.text('No folder')).bottom, lessThan(300));
  }, variant: onMac);
}
