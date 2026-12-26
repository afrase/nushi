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
import 'package:nushi/transcript/transcript.dart' show Transcript;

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

List<String> _pickedNames(WidgetTester tester) => [
  for (final w in tester.widgetList<QuestionOption>(
    find.byType(QuestionOption),
  ))
    if (w.picked) w.option.name,
];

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

  // More options than a phone shows at once, some of several lines.
  for (final many in [true, false]) {
    for (final (name, size, scale, typing) in const [
      ('390', Size(390, 844), 1.0, false),
      ('320, large text', Size(320, 568), 2.0, false),
      ('its side', Size(812, 375), 1.0, false),
      ('320, typing', Size(320, 568), 1.0, true),
    ]) {
      final what = many ? 'option the keys are on' : 'pick the keys move';
      testWidgets('the $what is in sight, a touch scrolls nothing: $name', (
        tester,
      ) async {
        final names = [
          for (var i = 0; i < 14; i++)
            i.isOdd ? 'Bed $i, by the north window past the pots' : 'Bed $i',
        ];
        final (phone, fake) = await openFern(
          tester,
          c: fernChat(status: fernWaits()),
          items: [
            ...fernItems().take(6),
            Item(
              id: 'q',
              kind: ItemKind.ITEM_KIND_QUESTION,
              status: 'pending',
              fields: [
                Field(
                  id: 'question_0',
                  title: 'Beds',
                  description: 'Which beds should the timer water?',
                  type: many
                      ? FieldType.FIELD_TYPE_CHOICES
                      : FieldType.FIELD_TYPE_CHOICE,
                  options: [
                    for (final (i, n) in names.indexed)
                      Option(id: '$i', name: n),
                  ],
                ),
              ],
            ),
          ],
          size: size,
          scale: scale,
        );
        if (typing) {
          phone.platform.keyboard.value = 260;
          await tester.pumpAndSettle();
        }
        final list = find
            .descendant(
              of: find.byType(Transcript),
              matching: find.byType(SingleChildScrollView),
            )
            .first;
        double at() => tester
            .state<ScrollableState>(
              find.descendant(of: list, matching: find.byType(Scrollable)),
            )
            .position
            .pixels;
        void inSight(int i) {
          final row = tester.getRect(_option(names[i]));
          final seen = tester.getRect(list);
          expect(row.top, greaterThanOrEqualTo(seen.top - 0.5), reason: '$i');
          if (row.height < seen.height) {
            expect(row.bottom, lessThanOrEqualTo(seen.bottom + 0.5));
          }
        }

        var still = 0;
        for (final key in [
          for (var i = 0; i < 15; i++) LogicalKeyboardKey.arrowDown,
          for (var i = 0; i < 15; i++) LogicalKeyboardKey.arrowUp,
        ]) {
          final was = at();
          await _key(tester, key);
          final on = tester
              .widgetList<QuestionOption>(find.byType(QuestionOption))
              .toList()
              .indexWhere((w) => w.at);
          expect(on, isNonNegative);
          inSight(on);
          if (at() == was) still++;
        }
        if (name == '390') {
          expect(still, greaterThan(8), reason: 'none in sight scrolls');
        }
        if (many) expect(_pickedNames(tester), isEmpty);

        // The first one showing in part: a finger picks it where it is.
        final row = _option(names[2]);
        await tester.ensureVisible(row);
        final seen = tester.getRect(list);
        await tester.dragFrom(
          seen.center,
          Offset(0, seen.top - tester.getRect(row).center.dy - 20),
        );
        await tester.pumpAndSettle();
        final was = at();
        await tester.tapAt(Offset(tester.getRect(row).center.dx, seen.top + 6));
        await tester.pumpAndSettle();
        expect(at(), was);
        expect(_pickedNames(tester), hasLength(1));
        expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
        phone.platform.keyboard.value = 0;
        await endPhone(tester, phone);
      });
    }
  }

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
