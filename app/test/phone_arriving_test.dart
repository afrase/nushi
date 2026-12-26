import 'package:fixnum/fixnum.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// A prompt that comes while the chat is being read: its answers come under
// a finger that meant something else (a scroll, a link, the prompt before),
// and take none for a moment. One the chat opened with takes it at once.

const _step = Duration(milliseconds: 20);

final Finder _yes = find.widgetWithText(Button, 'Yes');
final Finder _skip = find.widgetWithText(Button, 'Skip');

Item _prompt(String id) => fernPermission()..id = id;

/// What was answered, to what.
List<(String, String)> _answers(FakeDaemon fake) => [
  for (final r in fake.calls.whereType<AnswerPermissionRequest>())
    (r.itemId, r.optionId),
];

void _expectUnanswered(FakeDaemon fake) {
  expect(_answers(fake), isEmpty);
  expect(fake.calls.whereType<AnswerQuestionRequest>(), isEmpty);
}

var _seq = 100;

/// The chat's items the tests open it with.
const _before = 6;

/// [item] said as the chat's next one, or the [nth] after that.
void _say(FakeDaemon fake, Item item, [int nth = 0]) => fake.emit(
  EventsResponse(
    chatId: 'fern',
    seq: Int64(++_seq),
    item: ItemEvent(index: _before + nth, item: item),
  ),
);

/// The daemon says [item], and it's drawn.
Future<void> _comes(
  WidgetTester tester,
  FakeDaemon fake,
  Item item, [
  int nth = 0,
]) async {
  _say(fake, item, nth);
  await tester.pump();
  await tester.pump();
}

/// Fresh taps on [button], wherever it is, till its wait is nearly over.
Future<void> _taps(WidgetTester tester, Finder button) async {
  for (var t = _step * 2; t < Settled.wait - _step; t += _step) {
    await tester.tapAt(tester.getCenter(button));
    await tester.pump(_step);
  }
}

void main() {
  setUpAll(loadFonts);

  for (final still in [false, true]) {
    final motion = still ? ', with no motion' : '';

    Future<(FakeDaemon, Future<void> Function())> open(
      WidgetTester tester, {
      List<Item>? items,
      ChatStatus? status,
    }) async {
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: status),
        items: items ?? fernItems().take(_before).toList(),
        still: still,
      );
      fake.answer = (r) => switch (r) {
        AnswerPermissionRequest() => AnswerPermissionResponse(),
        AnswerQuestionRequest() => AnswerQuestionResponse(),
        _ => null,
      };
      return (fake, () => endPhone(tester, phone));
    }

    testWidgets('a permission that comes takes no tap for a moment, then the '
        'one meant$motion', (tester) async {
      final (fake, end) = await open(tester);
      await _comes(tester, fake, _prompt('p1'));
      await _taps(tester, _yes);
      _expectUnanswered(fake);
      await settled(tester);
      await tester.tap(_yes);
      await settled(tester);
      expect(_answers(fake), [('p1', 'y')]);
      await end();
    });

    testWidgets('one that comes as another is answered is not answered by '
        'the same taps$motion', (tester) async {
      final (fake, end) = await open(tester);
      await _comes(tester, fake, _prompt('p1'));
      await settled(tester);
      final at = tester.getCenter(_yes);
      await tester.tapAt(at);
      await tester.pump(_step);
      _say(
        fake,
        _prompt('p1')
          ..status = 'answered'
          ..answer = 'y',
      );
      await _comes(tester, fake, _prompt('p2'), 1);
      expect(_yes, findsOne);
      for (var t = _step * 2; t < Settled.wait - _step; t += _step) {
        await tester.tapAt(at);
        await tester.tapAt(tester.getCenter(_yes));
        await tester.pump(_step);
      }
      expect(_answers(fake), [('p1', 'y')]);
      await settled(tester);
      await tester.tap(_yes);
      await settled(tester);
      expect(_answers(fake), [('p1', 'y'), ('p2', 'y')]);
      await end();
    });

    for (final (name, item) in [
      ('a question', fernQuestion()),
      ('several questions', fernQuestions()),
    ]) {
      testWidgets('$name: Skip takes no tap as it comes, then one meant'
          '$motion', (tester) async {
        final (fake, end) = await open(tester);
        await _comes(tester, fake, item);
        await _taps(tester, _skip);
        _expectUnanswered(fake);
        await settled(tester);
        await tester.ensureVisible(_skip);
        await settled(tester);
        await tester.tap(_skip);
        await settled(tester);
        expect(
          fake.calls.whereType<AnswerQuestionRequest>().single.decline,
          isTrue,
        );
        await end();
      });
    }

    testWidgets('a screen reader can answer as it comes$motion', (
      tester,
    ) async {
      final semantics = tester.ensureSemantics();
      final (fake, end) = await open(tester);
      await _comes(tester, fake, _prompt('p1'));
      await tester.pump(_step);
      final node = tester.getSemantics(_yes);
      expect(node.getSemanticsData().hasAction(SemanticsAction.tap), isTrue);
      tester.binding.performSemanticsAction(
        SemanticsActionEvent(
          type: SemanticsAction.tap,
          viewId: tester.view.viewId,
          nodeId: node.id,
        ),
      );
      await tester.pump();
      expect(_answers(fake), [('p1', 'y')]);
      await settled(tester);
      semantics.dispose();
      await end();
    });

    testWidgets('one the chat opened with takes a tap at once, and after a '
        'scroll of the finger’s$motion', (tester) async {
      final fake = FakeDaemon([fernChat(status: fernWaits())])
        ..chatItems['fern'] = [...fernItems(), _prompt('p1')]
        ..answer = (r) =>
            r is AnswerPermissionRequest ? AnswerPermissionResponse() : null;
      final phone = await startPhone(tester, fake, still: still);
      phone.opening.value = 'fern';
      while (_yes.evaluate().isEmpty) {
        await tester.pump(_step);
      }
      await tester.pumpAndSettle(); // the screen in, no wait on top
      await tester.drag(find.byType(Transcript), const Offset(0, 80));
      await tester.pump();
      await tester.drag(find.byType(Transcript), const Offset(0, -80));
      await tester.pump();
      await tester.tap(_yes);
      await settled(tester);
      expect(_answers(fake), [('p1', 'y')]);
      await endPhone(tester, phone);
    });
  }
}
