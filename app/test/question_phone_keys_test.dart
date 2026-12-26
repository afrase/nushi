import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/questions/question_parts.dart';
import 'package:nushi/transcript/questions/question_pick_bar.dart';
import 'package:nushi/transcript/questions/question_tabs.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';

// A phone's question card from a keyboard (an iPad's, or one paired):
// where ↑/↓ are shows once they're used and goes at a touch, and only a
// pick is one to a screen reader. Its tabs under a finger, and Skip.

/// [fernQuestions], the first one's box after its options with [box].
Item _beds({bool box = false}) {
  final q = fernQuestions();
  if (box) {
    q.fields.insert(
      1,
      Field(
        id: 'question_0_other',
        title: 'Other',
        type: FieldType.FIELD_TYPE_TEXT,
        otherFor: 'question_0',
        note: true,
      ),
    );
  }
  return q;
}

Future<void> _key(WidgetTester tester, LogicalKeyboardKey k) async {
  await tester.sendKeyEvent(k);
  await tester.pumpAndSettle();
}

Finder _option(String name) => find.widgetWithText(QuestionOption, name);

/// The option the keys show they're on, or null.
String? _at(WidgetTester tester) {
  final at = [
    for (final w in tester.widgetList<QuestionOption>(
      find.byType(QuestionOption),
    ))
      if (w.at) w.option.name,
  ];
  final rings = find.descendant(
    of: find.byType(QuestionOption),
    matching: find.byWidgetPredicate(
      (w) =>
          w is DecoratedBox &&
          w.position == DecorationPosition.foreground &&
          (w.decoration as BoxDecoration).border != null,
    ),
  );
  expect(rings, findsNWidgets(at.length));
  return at.isEmpty ? null : at.single;
}

/// The options picked, as the card draws them and a screen reader hears.
Set<String> _picked(WidgetTester tester) {
  final drawn = <String>{};
  for (final name in ['Ferns', 'Moss', 'Herbs']) {
    final w = tester.widget<QuestionOption>(_option(name));
    if (w.picked) drawn.add(name);
    expect(
      tester
              .getSemantics(
                find.descendant(
                  of: _option(name),
                  matching: find.byType(Pressable),
                ),
              )
              .flagsCollection
              .isSelected
              .toBoolOrNull() ??
          false,
      w.picked,
      reason: name,
    );
  }
  return drawn;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('↑/↓ show where they are, Space picks there, a touch hides it', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [_beds()],
    );
    expect(_at(tester), isNull);
    expect(_picked(tester), isEmpty);

    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_at(tester), 'Ferns');
    expect(_picked(tester), isEmpty);
    await _key(tester, LogicalKeyboardKey.space);
    expect(_picked(tester), {'Ferns'});
    await _key(tester, LogicalKeyboardKey.arrowDown);
    expect(_at(tester), 'Moss');
    expect(_picked(tester), {'Ferns'});
    await _key(tester, LogicalKeyboardKey.space);
    expect(_picked(tester), {'Ferns', 'Moss'});
    await render(tester, find.byType(PhoneApp), 'chat_question_keys_390');
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_at(tester), 'Ferns');
    await _key(tester, LogicalKeyboardKey.space);
    expect(_picked(tester), {'Moss'});

    await tester.tap(_option('Herbs'));
    await tester.pumpAndSettle();
    expect(_at(tester), isNull);
    expect(_picked(tester), {'Moss', 'Herbs'});
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_at(tester), 'Herbs', reason: 'from where the finger was');
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_at(tester), 'Moss');
    expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('Space with nowhere shown shows where, picking nothing', (
    tester,
  ) async {
    final (phone, _) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [_beds()],
    );
    await _key(tester, LogicalKeyboardKey.space);
    expect(_at(tester), 'Ferns');
    expect(_picked(tester), isEmpty);
    await _key(tester, LogicalKeyboardKey.space);
    expect(_picked(tester), {'Ferns'});
    await endPhone(tester, phone);
  });

  testWidgets('through the box and back to the options', (tester) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [_beds(box: true)],
    );
    for (var i = 0; i < 4; i++) {
      await _key(tester, LogicalKeyboardKey.arrowDown);
    }
    expect(_at(tester), isNull, reason: 'in the box');
    await _key(tester, LogicalKeyboardKey.arrowUp);
    expect(_at(tester), 'Herbs');
    await _key(tester, LogicalKeyboardKey.space);
    expect(_picked(tester), {'Herbs'});
    expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('Tab and Return go on, nothing sent before the review’s', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [_beds()],
    );
    int tab() => tester.widget<QuestionTabs>(find.byType(QuestionTabs)).tab;
    Iterable<AnswerQuestionRequest> sent() =>
        fake.calls.whereType<AnswerQuestionRequest>();
    await _key(tester, LogicalKeyboardKey.arrowDown);
    await _key(tester, LogicalKeyboardKey.space);
    await _key(tester, LogicalKeyboardKey.tab);
    expect(tab(), 1);
    await _key(tester, LogicalKeyboardKey.arrowDown);
    await _key(tester, LogicalKeyboardKey.tab);
    expect(tab(), 2);
    await _key(tester, LogicalKeyboardKey.tab);
    expect(tab(), 2);
    expect(sent(), isEmpty);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.shiftLeft);
    await _key(tester, LogicalKeyboardKey.tab);
    await _key(tester, LogicalKeyboardKey.tab);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.shiftLeft);
    expect(tab(), 0);
    expect(_at(tester), isNull);
    expect(_picked(tester), {'Ferns'});
    await _key(tester, LogicalKeyboardKey.enter);
    await _key(tester, LogicalKeyboardKey.enter);
    expect(tab(), 2);
    expect(sent(), isEmpty);
    await _key(tester, LogicalKeyboardKey.enter);
    expect(
      {for (final a in sent().single.answers) a.fieldId: a.values},
      {
        'question_0': ['ferns'],
        'question_1': ['now'],
      },
    );
    await endPhone(tester, phone);
  });

  for (final (size, scale) in const [
    (Size(390, 844), 1.0),
    (Size(320, 568), 2.0),
  ]) {
    testWidgets('a tab is a finger’s target, however short its title, and '
        'they wrap: ${size.width.round()} at $scale', (tester) async {
      final item = Item(
        id: 'qs',
        kind: ItemKind.ITEM_KIND_QUESTION,
        status: 'pending',
        fields: [
          for (final (i, title) in [
            'A',
            'Go',
            'Beds',
            'What to do with the runs missed while the power was out',
            'B',
          ].indexed)
            Field(
              id: 'question_$i',
              title: title,
              type: FieldType.FIELD_TYPE_CHOICE,
              options: [
                Option(id: 'y', name: 'Yes'),
                Option(id: 'n', name: 'No'),
              ],
            ),
        ],
      );
      final (phone, _) = await openFern(
        tester,
        c: fernChat(status: fernWaits()),
        items: [item],
        size: size,
        scale: scale,
      );
      final tabs = find.descendant(
        of: find.byType(QuestionTabs),
        matching: find.byType(Tap),
      );
      expect(tabs, findsNWidgets(6));
      final rects = [
        for (final e in tabs.evaluate())
          tester.getRect(find.byWidget(e.widget)),
      ];
      for (final r in rects) {
        expect(r.width, greaterThanOrEqualTo(44));
        expect(r.height, greaterThanOrEqualTo(44));
        expect(r.right, lessThanOrEqualTo(size.width));
        for (final o in rects) {
          if (o != r) expect(o.overlaps(r), isFalse);
        }
      }
      expect({for (final r in rects) r.top}.length, greaterThan(1));
      expectTextInside(tester, size.width);
      await render(
        tester,
        find.byType(PhoneApp),
        'chat_question_tabs_${size.width.round()}${scale == 1 ? '' : '_x2.0'}',
      );
      await endPhone(tester, phone);
    });
  }

  testWidgets('Skip after a pick and a note declines, once, with neither', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernWaits()),
      items: [fernQuestion()],
    );
    final asked = <AnswerQuestionRequest>[];
    final gate = Completer<Object?>();
    fake.answer = (r) {
      if (r is! AnswerQuestionRequest) return null;
      asked.add(r);
      return gate.future;
    };
    await tester.tap(_option('Wait for the next run'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.descendant(
        of: find
            .ancestor(of: find.byType(PickFoot), matching: find.byType(Column))
            .first,
        matching: find.byType(EditableText),
      ),
      'Only in winter',
    );
    await tester.pumpAndSettle();
    expect(find.text('With note'), findsOne);
    final skip = find.widgetWithText(Button, 'Skip');
    for (var i = 0; i < 20 && skip.hitTestable().evaluate().isEmpty; i++) {
      await tester.drag(
        find.byType(QuestionOption).hitTestable().first,
        const Offset(0, -90),
      );
      await tester.pumpAndSettle();
    }
    await tester.tap(skip);
    await tester.pump();
    await tester.tap(skip);
    await tester.pump();
    expect(asked.single.decline, isTrue);
    expect(asked.single.answers, isEmpty);
    expect(asked.single.toProto3Json().toString(), isNot(contains('winter')));
    gate.complete(AnswerQuestionResponse());
    await tester.pumpAndSettle();
    expect(asked, hasLength(1));
    await endPhone(tester, phone);
  });
}
