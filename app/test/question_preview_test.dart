// The previews of a question's options (Option.preview), Claude's and
// Deshi's, and a question without options.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/preview/preview.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:nushi/transcript/questions/question_parts.dart';
import 'package:nushi/transcript/questions/question_pick_bar.dart';
import 'package:nushi/transcript/questions/question_preview.dart';

import 'deshi_tools_fixture.dart';
import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

/// [item]'s card, [width] wide; what it sends goes to [sent].
Future<void> _card(
  WidgetTester tester,
  Item item, {
  double width = 800,
  List<List<FieldAnswer>?>? sent,
}) async {
  await tester.binding.setSurfaceSize(Size(width, 1000));
  addTearDown(() => tester.binding.setSurfaceSize(null));
  await tester.pumpWidget(
    themed(
      SingleChildScrollView(
        child: QuestionCard(
          item,
          agent: 'Deshi',
          draft: QuestionDraft(),
          onAnswer: (a) async => sent?.add(a),
        ),
      ),
      still: true,
    ),
  );
  await tester.pumpAndSettle();
}

Finder _said(String words) => find.textContaining(words, findRichText: true);
final Finder _preview = find.byType(PreviewBox);

Future<void> _key(WidgetTester tester, LogicalKeyboardKey k) async {
  await tester.sendKeyEvent(k);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the preview of the option in focus stands beside the options, '
      'and the card keeps its height', (tester) async {
    await _card(tester, previewed());
    final card = tester.getSize(find.byType(QuestionCard));
    expect(_said('│ Bake │ Order │'), findsOne); // the first, nothing picked
    final row = tester.getRect(find.byType(QuestionOption).first);
    expect(tester.getRect(_preview).left, greaterThan(row.right));
    expect(tester.getRect(_preview).top, row.top);

    await _key(tester, LogicalKeyboardKey.arrowDown); // on it still
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_said('<li>Rye</li>'), findsOne);
    expect(_said('│ Bake │ Order │'), findsNothing);
    expect(tester.getSize(find.byType(QuestionCard)), card);

    await tester.tap(find.text('The whole list').first);
    await tester.pumpAndSettle();
    expect(_said('one loaf a line'), findsOne);
    expect(tester.getSize(find.byType(QuestionCard)), card);

    await tester.tap(find.text('Nothing yet'));
    await tester.pumpAndSettle();
    expect(find.text('No preview'), findsOne);
    expect(tester.getSize(find.byType(QuestionCard)), card);
  });

  testWidgets('a long preview scrolls in itself', (tester) async {
    await _card(tester, previewed());
    await tester.tap(find.text('The whole list'));
    await tester.pumpAndSettle();
    final box = tester.getRect(_preview);
    expect(tester.getRect(_said('Loaf 40')).top, greaterThan(box.bottom));
    await tester.drag(
      find.descendant(of: _preview, matching: find.byType(Scrollable)),
      const Offset(0, -2000),
    );
    await tester.pumpAndSettle();
    expect(tester.getRect(_said('Loaf 40')).bottom, lessThan(box.bottom));
    expect(tester.getRect(_preview), box);
  });

  testWidgets('narrow, the preview is under the options', (tester) async {
    await _card(tester, previewed(), width: 420);
    final card = tester.getSize(find.byType(QuestionCard));
    final last = tester.getRect(find.byType(QuestionOption).last);
    expect(tester.getRect(_preview).top, greaterThan(last.bottom));
    expect(tester.getRect(_preview).width, last.width);
    await tester.tap(find.text('A grid'));
    await tester.pumpAndSettle();
    expect(_said('<li>Rye</li>'), findsOne);
    expect(tester.getSize(find.byType(QuestionCard)), card);
  });

  testWidgets('with several picks the preview goes by the keys', (
    tester,
  ) async {
    await _card(tester, previewed(several: true));
    await _key(tester, LogicalKeyboardKey.space);
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_said('<li>Rye</li>'), findsOne);
  });

  testWidgets('a question without a preview has no room for one', (
    tester,
  ) async {
    await _card(tester, previewed(options: [option('Rye'), option('Spelt')]));
    expect(_preview, findsNothing);
  });

  testWidgets("answered, only the pick's preview shows, once it is opened", (
    tester,
  ) async {
    await _card(tester, previewed(values: ['A grid']));
    expect(_preview, findsNothing);
    await tester.tap(find.text('What goes on the front page?'));
    await tester.pumpAndSettle();
    expect(_preview, findsOne);
    expect(_said('<li>Rye</li>'), findsOne);
  });

  testWidgets("a preview's picture is read from the chat's folder", (
    tester,
  ) async {
    final asked = <String>[];
    final was = imageFileRefusal;
    imageFileRefusal = (path) async {
      asked.add(path);
      return 'not there';
    };
    addTearDown(() => imageFileRefusal = was);
    await tester.pumpWidget(
      themed(
        Previews(
          folder: '/Users/me/bakery-site',
          open: (_) {},
          child: const PreviewText('![The page](shots/page.png)'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(asked, ['/Users/me/bakery-site/shots/page.png']);
    expect(_said('The page'), findsOne);
  });

  test('what is drawn with characters keeps its lines, and Markdown is '
      'Markdown', () {
    for (final kept in [
      drawnLayout,
      '+------+\n| Rye  |\n+------+',
      'def bake():\n    return rye',
      '# The loaf of the day\ndef bake(**loaf):\n    return loaf',
      'Rye\nSpelt',
    ]) {
      expect(writtenByLine(kept), isTrue, reason: kept);
    }
    for (final markdown in [
      longPreview,
      'One plain line',
      '# Rye\nA dark loaf',
      '| Loaf | Price |\n|---|---|\n| Rye | 4.20 |',
      '1. Mix\n2. Bake',
      '```\n┌─┐\n```',
      '![The page](page.png)',
      paragraphs,
      '**Order** first:\n\n- Rye, baked\n  every morning\n- Spelt',
      '1. Mix the **flour**\n\n   Let it rest.\n2. Bake',
    ]) {
      expect(writtenByLine(markdown), isFalse, reason: markdown);
    }
  });

  testWidgets('only what is drawn, or code, scrolls sideways', (tester) async {
    final line = 'Rye and spelt, ' * 12;
    for (final (text, wraps) in [
      ('$line\nand oats', true),
      ('$drawnLayout\n$line', false),
      ('bake:\n    $line', false),
    ]) {
      await tester.pumpWidget(
        themed(Center(child: SizedBox(width: 400, child: PreviewText(text)))),
      );
      final width = tester.getSize(_said('Rye and spelt')).width;
      expect(width, wraps ? lessThanOrEqualTo(400) : greaterThan(400));
    }
  });

  testWidgets('a long title is cut in its tab', (tester) async {
    final item = fourQuestions()..fields.first.title = longTitle;
    await _card(tester, item, width: 390);
    expect(tester.takeException(), isNull);
    expect(tester.getRect(find.text(longTitle)).right, lessThan(390));
  });

  testWidgets(
    'a question without options is answered in its box, with Return',
    (tester) async {
      final sent = <List<FieldAnswer>?>[];
      await _card(tester, openQuestion(), sent: sent);
      expect(find.text('Type your answer…'), findsOne);
      await tester.enterText(find.byType(TextField), 'The Meadow Bakery');
      await tester.pumpAndSettle();
      expect(find.byType(PickBar), findsNothing); // no note on anything
      expect(find.text('With note'), findsNothing);
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      expect(sent.single!.single.fieldId, 'question_0');
      expect(sent.single!.single.values, ['The Meadow Bakery']);
    },
  );

  testWidgets('typing on its card goes into the box', (tester) async {
    await _card(tester, openQuestion());
    await _key(tester, LogicalKeyboardKey.keyR);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      'r',
    );
  });

  testWidgets('answered, it says the answer alone', (tester) async {
    await _card(tester, openQuestion(own: 'The Meadow Bakery'));
    expect(find.text('The Meadow Bakery', findRichText: true), findsOne);
  });

  testWidgets('four questions, answered one by one', (tester) async {
    final sent = <List<FieldAnswer>?>[];
    await _card(tester, fourQuestions(), sent: sent);
    await _key(tester, LogicalKeyboardKey.digit1); // on to the next
    expect(find.text('Which loaves can be ordered?'), findsOne);
    await _key(tester, LogicalKeyboardKey.digit1);
    await _key(tester, LogicalKeyboardKey.digit2);
    await _key(tester, LogicalKeyboardKey.enter);
    expect(find.text('What is the shop called?'), findsOne);
    expect(find.text('Type your answer…'), findsOne);
    await tester.enterText(find.byType(TextField), 'The Meadow Bakery');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(find.text('When does it go live?'), findsOne);
    await _key(tester, LogicalKeyboardKey.digit2);
    expect(find.widgetWithText(Button, 'Submit'), findsOne);
    await _key(tester, LogicalKeyboardKey.enter);
    expect(
      {for (final a in sent.single!) a.fieldId: a.values.join(', ')},
      {
        'question_0': 'One loaf',
        'question_1': 'Rye, Spelt',
        'question_2': 'The Meadow Bakery',
        'question_3': 'Tonight',
      },
    );
  });

  testWidgets('answered, an open question is known by what it asks', (
    tester,
  ) async {
    await _card(tester, fourQuestions(status: 'answered'));
    expect(_said('What is the shop called?  The Meadow Bakery'), findsOne);
  });
}
