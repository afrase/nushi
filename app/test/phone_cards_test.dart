import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/cards.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:nushi/transcript/questions/question_parts.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';

// The phone's cards for what the agent waits on: on the inbox's amber
// wash, every option the agent gave whole and a finger's target, and
// nothing sent but by a press of Send, Skip or an option of its own.

/// The fill of the card [of] is in.
Color? _fill(WidgetTester tester, Finder of) =>
    (tester
                .widget<Container>(
                  find
                      .descendant(
                        of: find.ancestor(
                          of: of,
                          matching: find.byType(SettleCard),
                        ),
                        matching: find.byType(Container),
                      )
                      .first,
                )
                .decoration!
            as BoxDecoration)
        .color;

Tokens _tokens(WidgetTester tester, Finder of) =>
    NushiTheme.of(tester.element(of)).t;

List<AnswerQuestionRequest> _answers(FakeDaemon fake) =>
    fake.calls.whereType<AnswerQuestionRequest>().toList();

const _sizes = [
  (Size(320, 568), 1.0),
  (Size(320, 568), 2.0),
  (Size(390, 844), 1.0),
  (Size(812, 375), 1.0),
];

void main() {
  setUpAll(loadFonts);

  for (final (size, scale) in _sizes) {
    final on = '${size.width.round()} wide at $scale';

    testWidgets("a question's options are whole and a finger's target, $on", (
      tester,
    ) async {
      final (phone, _) = await openFern(
        tester,
        c: fernChat(status: fernWaits()),
        items: [fernQuestion()],
        size: size,
        scale: scale,
      );
      final rows = find.byType(QuestionOption);
      expect(rows, findsNWidgets(3));
      for (final e in rows.evaluate()) {
        expect(e.size!.height, greaterThanOrEqualTo(44));
      }
      for (final o in fernQuestion().fields.first.options) {
        for (final words in [
          o.name,
          if (o.description.isNotEmpty) o.description,
        ]) {
          final text = tester.renderObject<RenderBox>(find.text(words));
          expect(text.size.width, lessThanOrEqualTo(size.width - 72));
        }
      }
      for (final label in ['Skip', 'Send']) {
        final button = find.widgetWithText(Button, label);
        expect(tester.getSize(button).height, greaterThanOrEqualTo(44));
      }
      expectTextInside(tester, size.width);
      await endPhone(tester, phone);
    });

    testWidgets("a permission's options are one under another, whole, $on", (
      tester,
    ) async {
      final (phone, _) = await openFern(
        tester,
        c: fernChat(status: fernWaits()),
        items: [fernPermission()],
        size: size,
        scale: scale,
      );
      var bottom = double.negativeInfinity; // the first may be scrolled past
      double? width;
      for (final o in fernPermission().options) {
        final r = tester.getRect(find.widgetWithText(Button, o.name));
        expect(r.height, greaterThanOrEqualTo(44));
        expect(r.top, greaterThan(bottom));
        expect(r.width, width ??= r.width);
        bottom = r.bottom;
      }
      expect(find.textContaining('--dry-run'), findsOne);
      expectTextInside(tester, size.width);
      await endPhone(tester, phone);
    });
  }

  testWidgets('waiting, a card is on the amber wash and says so to a screen '
      'reader; answered, on a plain fill', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [fernPermission()],
    );
    final title = find.text('Permission');
    final t = _tokens(tester, title);
    expect(_fill(tester, title), t.needsWash);
    expect(find.bySemanticsLabel(RegExp('Needs you')), findsOne);
    expect(find.byType(NeedsYou), findsNothing);
    fake.emit(
      EventsResponse(
        chatId: 'fern',
        seq: Int64(1),
        item: ItemEvent(
          item: fernPermission()
            ..status = 'answered'
            ..answer = 'y',
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Answered: Yes'), findsOne);
    expect(_fill(tester, title), t.raised);
    await endPhone(tester, phone);
  });

  testWidgets('a pick sends nothing; Send sends it with its note', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [fernQuestion()],
    );
    expect(find.text('Nothing picked yet'), findsOne);
    final send = tester.getRect(find.widgetWithText(Button, 'Send'));
    await tester.tap(find.text('Wait for the next run'));
    await tester.pumpAndSettle();
    expect(find.text('Nothing picked yet'), findsNothing);
    expect(find.text('“Wait for the next run”'), findsOne);
    expect(tester.getRect(find.widgetWithText(Button, 'Send')), send);
    await tester.enterText(
      find.descendant(
        of: find.byType(QuestionCard),
        matching: find.byType(TextField),
      ),
      'but tell me',
    );
    await tester.pumpAndSettle();
    expect(find.text('With note'), findsOne);
    expect(_answers(fake), isEmpty);
    await tester.tap(find.widgetWithText(Button, 'Send'));
    await tester.pumpAndSettle();
    expect(
      {for (final a in _answers(fake).single.answers) a.fieldId: a.values},
      {
        'question_0': ['skip'],
        'question_0_other': ['but tell me'],
      },
    );
    await endPhone(tester, phone);
  });

  testWidgets('text alone is said to be the answer', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [fernQuestion()],
    );
    await tester.enterText(
      find.descendant(
        of: find.byType(QuestionCard),
        matching: find.byType(TextField),
      ),
      'Half of it',
    );
    await tester.pumpAndSettle();
    expect(find.text('Your own answer'), findsOne);
    expect(_answers(fake), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('several questions: none looks picked, Skip is of them all, by '
      'the title, and only Submit sends', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [fernQuestions()],
    );
    final rows = find.byType(QuestionOption);
    final fills = {
      for (final e
          in find.descendant(of: rows, matching: find.byType(Tap)).evaluate())
        (e.widget as Tap).fill,
    };
    expect(fills, hasLength(1));
    expect(
      tester.getCenter(find.widgetWithText(Button, 'Skip')).dy,
      closeTo(tester.getCenter(find.text('Claude asks')).dy, 1),
    );
    await tester.tap(find.text('Moss'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Start'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Tonight'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Submit'));
    await tester.pumpAndSettle();
    expect(_answers(fake), isEmpty);
    await tester.tap(find.widgetWithText(Button, 'Submit'));
    await tester.pumpAndSettle();
    final sent = _answers(fake).single;
    expect(sent.decline, isFalse);
    expect(
      {for (final a in sent.answers) a.fieldId: a.values},
      {
        'question_0': ['moss'],
        'question_1': ['night'],
      },
    );
    await endPhone(tester, phone);
  });
}
