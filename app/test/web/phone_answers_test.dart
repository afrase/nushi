@TestOn('browser')
library;

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:web/web.dart' as web;

import 'phone_editing.dart';

void main() {
  setUpAll(loadPhoneStyles);

  testWidgets(
    'the answer stays literal, with the note and the pick sent once',
    (tester) async {
      final draft = QuestionDraft();
      final sent = <List<FieldAnswer>>[];
      await showPhonePage(
        tester,
        Scaffold(
          body: QuestionCard(
            Item(
              id: 'light',
              status: 'pending',
              kind: ItemKind.ITEM_KIND_QUESTION,
              fields: [
                Field(
                  id: 'bed',
                  title: 'Where?',
                  type: FieldType.FIELD_TYPE_CHOICE,
                  options: [Option(id: 'sun', name: 'Full sun')],
                ),
                Field(
                  id: 'other',
                  title: 'Other',
                  type: FieldType.FIELD_TYPE_TEXT,
                  otherFor: 'bed',
                  note: true,
                ),
              ],
            ),
            agent: 'Gardener',
            draft: draft,
            onAnswer: (answer) async => sent.add(answer!),
          ),
        ),
      );
      final input = mountLine(tester);
      expect(web.window.getComputedStyle(input).fontSize, '16px');
      await tester.tap(find.text('Full sun'));
      await tester.pumpAndSettle();
      expect(input.placeholder, 'Add context for this pick…');
      await focusEditor(tester, input);
      input
        ..dispatchEvent(web.Event('compositionstart'))
        ..value = '**朝** only'
        ..dispatchEvent(web.Event('input'));
      enterIn(input);
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      input.dispatchEvent(web.Event('compositionend'));
      enterIn(input, code: 229);
      await tester.pumpAndSettle();
      expect(sent, isEmpty);
      expect(draft.text['other']!.text, '**朝** only');
      enterIn(input);
      await tester.pumpAndSettle();
      expect(
        {for (final a in sent.single) a.fieldId: a.values.single},
        {'bed': 'sun', 'other': '**朝** only'},
      );
      await tester.pumpWidget(const SizedBox());
      for (final c in draft.text.values) {
        c.dispose();
      }
    },
  );
  testWidgets('a pick marks a replaced answer without losing its edits', (
    tester,
  ) async {
    final draft = QuestionDraft();
    final later = QuestionDraft();
    final showNext = ValueNotifier(false);
    addTearDown(showNext.dispose);
    Widget card(QuestionDraft answers) => QuestionCard(
      Item(
        id: answers == draft ? 'one' : 'two',
        status: 'pending',
        kind: ItemKind.ITEM_KIND_QUESTION,
        fields: [
          Field(
            id: 'site',
            title: 'Where?',
            type: FieldType.FIELD_TYPE_CHOICE,
            options: [Option(id: 'yard', name: 'Outside')],
          ),
          Field(
            id: 'other',
            title: 'Other',
            type: FieldType.FIELD_TYPE_TEXT,
            otherFor: 'site',
            replaces: true,
          ),
        ],
      ),
      agent: 'Gardener',
      draft: answers,
      onAnswer: (_) async => fail('Still editing'),
    );
    await showPhonePage(
      tester,
      Scaffold(
        body: ValueListenableBuilder(
          valueListenable: showNext,
          builder: (_, show, _) =>
              Column(children: [card(draft), if (show) card(later)]),
        ),
      ),
    );
    final input = mountLine(tester);
    await focusEditor(tester, input);
    input
      ..value = 'Indoors'
      ..dispatchEvent(web.Event('input'));
    showNext.value = true;
    await tester.pumpAndSettle();
    // A second waiting card must not take the keys mid-answer.
    expect(web.document.activeElement, input);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.pumpAndSettle();
    expect(draft.picked['site'], ['yard']);
    final prefix = tester.getRect(find.text('Not sent: '));
    final editor = tester.getRect(find.byType(HtmlElementView).first);
    expect(prefix.right, lessThanOrEqualTo(editor.left));
    expect(prefix.center.dy, closeTo(editor.center.dy, 2));
    input
      ..value = 'Indoors only'
      ..dispatchEvent(web.Event('input'));
    await tester.pumpAndSettle();
    expect(find.text('Not sent: '), findsNothing);
    expect(draft.picked['site'], isEmpty);
    expect(input.value, 'Indoors only');
    await tester.pumpWidget(const SizedBox());
    for (final c in [...draft.text.values, ...later.text.values]) {
      c.dispose();
    }
  });

  testWidgets('each question gets its own editor and keeps its draft on Back', (
    tester,
  ) async {
    final draft = QuestionDraft();
    await showPhonePage(
      tester,
      Scaffold(
        body: QuestionCard(
          Item(
            id: 'two',
            status: 'pending',
            kind: ItemKind.ITEM_KIND_QUESTION,
            fields: [
              for (final title in ['Where', 'When'])
                Field(id: title, title: title, type: FieldType.FIELD_TYPE_TEXT),
            ],
          ),
          agent: 'Gardener',
          draft: draft,
          onAnswer: (_) async => fail('Still editing'),
        ),
      ),
    );
    final first = mountLine(tester);
    await focusEditor(tester, first);
    first
      ..value = 'The **porch**'
      ..dispatchEvent(web.Event('input'));
    enterIn(first);
    await tester.pumpAndSettle();
    final second = mountLine(tester);
    expect(second.value, isEmpty);
    first
      ..value = 'Stale'
      ..dispatchEvent(web.Event('input'));
    second
      ..value = 'Next week'
      ..dispatchEvent(web.Event('input'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Where'));
    await tester.pumpAndSettle();
    expect(mountLine(tester).value, 'The **porch**');
    expect(draft.text['When']!.text, 'Next week');
    await tester.pumpWidget(const SizedBox());
    for (final c in draft.text.values) {
      c.dispose();
    }
  });
}
