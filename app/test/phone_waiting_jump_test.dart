import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/questions/question_parts.dart';
import 'package:nushi/transcript/questions/question_pick_bar.dart';
import 'package:nushi/transcript/transcript.dart';
import 'package:nushi/transcript/turn_status.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';

// Jump to latest while a phone's chat waits on an answer: beside "Waiting
// for you", under the transcript, so it never lies on a button of the
// prompt that scrolls under it; over the transcript, as ever, otherwise.

/// [fernQuestion], its first option with code to look at.
Item _withCode() {
  final q = fernQuestion();
  q.fields.first.options.first.preview =
      '```dart\nif (missed > 0) {\n  await water(once: true);\n}\n```';
  return q;
}

final Finder _jump = find.byType(JumpChip);

/// Where the transcript shows.
Rect _list(WidgetTester tester) => tester.getRect(
  find
      .descendant(
        of: find.byType(Transcript),
        matching: find.byType(SingleChildScrollView),
      )
      .first,
);

/// What of the prompt takes a tap, as far as it shows.
List<Rect> _controls(WidgetTester tester) {
  final list = _list(tester);
  return [
    for (final f in [
      find.byType(QuestionOption),
      find.descendant(of: find.byType(PickBar), matching: find.byType(IconTap)),
      find.descendant(
        of: find.byType(Transcript),
        matching: find.byType(Button),
      ),
    ])
      for (final e in f.evaluate())
        if (e.renderObject! as RenderBox case final box)
          if (box.localToGlobal(Offset.zero) & box.size case final r
              when r.overlaps(list))
            r.intersect(list),
  ];
}

Future<void> _scroll(WidgetTester tester, double by) async {
  await tester.dragFrom(_list(tester).center, Offset(0, by));
  await tester.pumpAndSettle();
}

/// That nothing was answered.
void _noAnswer(FakeDaemon fake) {
  expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
  expect(fake.calls.whereType<AnswerPermissionRequest>(), isEmpty);
}

void main() {
  setUpAll(loadFonts);

  for (final (name, size, scale, keyboard) in const [
    ('390', Size(390, 844), 1.0, 0.0),
    ('320, large text', Size(320, 568), 2.0, 0.0),
    ('its side', Size(812, 375), 1.0, 0.0),
    ('its side, typing', Size(812, 375), 1.0, 195.0),
  ]) {
    for (final question in [true, false]) {
      testWidgets('clear of a ${question ? 'question' : 'permission'}’s '
          'controls wherever it’s scrolled, and back to the latest, $name', (
        tester,
      ) async {
        final (phone, fake) = await openFern(
          tester,
          c: fernChat(status: fernWaits()),
          items: [
            ...fernItems().take(6),
            if (question) _withCode() else fernPermission(),
          ],
          size: size,
          scale: scale,
        );
        if (question) {
          final pick = find.widgetWithText(
            QuestionOption,
            'Wait for the next run',
          );
          for (var i = 0; i < 40; i++) {
            if (pick.hitTestable().evaluate().isNotEmpty) break;
            await _scroll(tester, 90);
          }
          await tester.tap(pick);
          await tester.pumpAndSettle();
          await tester.fling(
            find.byType(Transcript),
            const Offset(0, -3000),
            5000,
          );
          await tester.pumpAndSettle();
        }
        phone.platform.keyboard.value = keyboard;
        await tester.pumpAndSettle();
        final line = tester.getRect(find.byType(TurnStatus));
        var shown = 0;
        for (var i = 0; i < 12; i++) {
          await _scroll(tester, 70);
          expect(tester.getRect(find.byType(TurnStatus)), line);
          if (_jump.evaluate().isEmpty) continue;
          shown++;
          final jump = tester.getRect(_jump);
          expect(jump.width, greaterThanOrEqualTo(44));
          expect(jump.height, greaterThanOrEqualTo(44));
          expect(jump.top, greaterThanOrEqualTo(_list(tester).bottom - 0.5));
          for (final c in _controls(tester)) {
            expect(jump.overlaps(c.deflate(0.5)), isFalse, reason: '$c');
          }
          if (i == 1 && keyboard == 0) {
            await render(
              tester,
              find.byType(PhoneApp),
              'chat_jump_${question ? 'question' : 'permission'}_'
              '${size.width.round()}${scale == 1 ? '' : '_x$scale'}',
            );
          }
        }
        expect(shown, greaterThan(8));
        expect(find.byTooltip('Needs you: jump to latest'), findsOne);
        await tester.tap(_jump);
        await tester.pumpAndSettle();
        expect(_jump, findsNothing);
        final position = tester
            .state<ScrollableState>(
              find
                  .descendant(
                    of: find.byType(Transcript),
                    matching: find.byType(Scrollable),
                  )
                  .first,
            )
            .position;
        expect(position.pixels, closeTo(position.maxScrollExtent, 1));
        expect(tester.getRect(find.byType(TurnStatus)), line);
        if (question) expect(find.byType(PickBar), findsOne);
        _noAnswer(fake);
        phone.platform.keyboard.value = 0;
        await tester.pumpAndSettle();
        await endPhone(tester, phone);
      });
    }
  }

  for (final still in [true, false]) {
    for (final asks in [true, false]) {
      testWidgets(
        'as a prompt ${asks ? 'comes it moves to the status' : 'goes '
                  'it floats again'}${still ? ', with no motion' : ''}',
        (tester) async {
          if (still) {
            tester.platformDispatcher.accessibilityFeaturesTestValue =
                const FakeAccessibilityFeatures(disableAnimations: true);
            addTearDown(
              tester.platformDispatcher.clearAccessibilityFeaturesTestValue,
            );
          }
          final (phone, fake) = await openFern(
            tester,
            c: asks ? null : fernChat(status: fernWaits()),
            size: const Size(320, 568),
            still: still,
          );
          Future<void> settle() async {
            for (var i = 0; i < 20; i++) {
              await tester.pump(const Duration(milliseconds: 60));
            }
          }

          /// Beside the status while it [waits], else over the transcript.
          void isWhere({required bool waits}) {
            expect(_jump, findsOne);
            final jump = tester.getRect(_jump);
            final end = _list(tester).bottom;
            if (waits) {
              expect(jump.top, greaterThanOrEqualTo(end - 0.5));
              expect(find.text('Waiting for you'), findsOne);
            } else {
              expect(jump.bottom, lessThan(end));
              expect(find.byTooltip('Jump to latest'), findsOne);
            }
          }

          await tester.dragFrom(_list(tester).center, const Offset(0, 200));
          await settle();
          isWhere(waits: !asks);
          fake.emit(
            EventsResponse(
              chatId: 'fern',
              seq: Int64(1),
              status: asks ? fernWaits() : fernChat().status,
            ),
          );
          await tester.pump();
          await tester.pump();
          expect(_jump, findsOne, reason: 'one, at once');
          await settle();
          isWhere(waits: asks);
          // And back, the list under this screen losing and gaining the
          // chat with it.
          fake.emit(
            EventsResponse(
              chatId: 'fern',
              seq: Int64(2),
              status: asks ? fernChat().status : fernWaits(),
            ),
          );
          await tester.pump();
          await tester.pump();
          await settle();
          isWhere(waits: !asks);
          await tester.tap(_jump);
          await settle();
          expect(_jump, findsNothing);
          _noAnswer(fake);
          await endPhone(tester, phone);
        },
      );
    }
  }
}
