import 'package:fixnum/fixnum.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// A fresh tap on the phone's box just after the daemon changed what is
// under it: a button that took another's place takes no finger for a
// moment. A press already held as they change: phone_composer_taps_test.dart.

final Finder _queue = find.widgetWithText(Button, 'Queue');
final Finder _instead = find.widgetWithText(Button, 'Send instead');
final Finder _stopAndSend = find.widgetWithText(Button, 'Stop and send');

const _step = Duration(milliseconds: 20);

/// The agent asking through its tool, which a message takes back.
final List<Item> _asks = [
  call('t1', 'other', 'Ask', status: 'in_progress')
    ..mcpServer = 'nushi'
    ..mcpTool = 'ask',
  fernQuestion()..questionCall = 't1',
];

var _seq = 100;

void _emit(FakeDaemon fake, ChatStatus status) => fake.emit(
  EventsResponse(chatId: 'fern', seq: Int64(++_seq), status: status),
);

/// The daemon says [status], and it's drawn.
Future<void> _becomes(
  WidgetTester tester,
  FakeDaemon fake,
  ChatStatus status,
) async {
  _emit(fake, status);
  await tester.pump();
  await tester.pump();
}

/// Fresh taps at [at] for all of the wait but its last step.
Future<void> _tapsAllTheWait(WidgetTester tester, Offset at) async {
  for (var t = _step; t < Settled.wait - _step; t += _step) {
    await tester.tapAt(at);
    await tester.pump(_step);
  }
}

void main() {
  setUpAll(loadFonts);

  for (final still in [false, true]) {
    final motion = still ? ', with no motion' : '';
    for (final (name, size) in const [
      ('390', Size(390, 844)),
      ('its side', Size(844, 390)),
    ]) {
      for (final (from, to, on, over) in [
        (fernChat().status, fernWaits(), _queue, _instead),
        (fernWaits(), fernChat().status, _instead, _queue),
        (ChatStatus(busy: true), fernChat().status, _queue, _stopAndSend),
      ]) {
        // On its side it comes beside Queue, which stays where it was.
        if (over == _stopAndSend && size.width > size.height) continue;
        final change = over == _instead
            ? 'a question come'
            : over == _queue
            ? 'a question gone'
            : 'the turn is yours';
        testWidgets('$change: the button in the old one’s place takes a tap '
            'only once it has been there a moment: $name$motion', (
          tester,
        ) async {
          final (phone, fake) = await openFern(
            tester,
            c: fernChat(status: from),
            items: _asks,
            size: size,
            still: still,
          );
          await write(tester, 'Go on');
          final old = tester.getRect(on);
          final at = over == _stopAndSend
              ? old.centerLeft + const Offset(20, 0)
              : old.center;
          await _becomes(tester, fake, to);
          await _tapsAllTheWait(tester, at);
          expect(asked(fake).sent, isEmpty);
          expect(asked(fake).stopped, isEmpty);
          await settled(tester);
          expect(tester.getRect(over).contains(at), isTrue);
          await tester.tapAt(at); // meant
          await settled(tester);
          expect(asked(fake).sent.single.text, 'Go on');
          expect(asked(fake).sent.single.now, over == _stopAndSend);
          await endPhone(tester, phone);
        });
      }

      testWidgets('a turn begun: neither way takes a tap meant for what was '
          'there: $name$motion', (tester) async {
        for (final way in [_queue, _stopAndSend]) {
          final (phone, fake) = await openFern(
            tester,
            c: fernChat(status: fernIdle()),
            size: size,
            still: still,
          );
          await write(tester, 'Go on');
          await _becomes(tester, fake, fernChat().status);
          await tester.pump(_step);
          for (var t = _step * 2; t < Settled.wait - _step; t += _step) {
            await tester.tapAt(tester.getCenter(way));
            await tester.pump(_step);
          }
          expect(asked(fake).sent, isEmpty);
          await settled(tester);
          await tester.tap(way);
          await settled(tester);
          expect(asked(fake).sent.single.now, way == _stopAndSend);
          await endPhone(tester, phone);
        }
      });
    }

    testWidgets('a screen reader has the new button at once, on its side'
        '$motion', (tester) async {
      final semantics = tester.ensureSemantics();
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(),
        items: _asks,
        size: const Size(844, 390),
        still: still,
      );
      await write(tester, 'Go on');
      await _becomes(tester, fake, fernWaits());
      await tester.pump(_step);
      final node = tester.getSemantics(_instead);
      expect(node.getSemanticsData().hasAction(SemanticsAction.tap), isTrue);
      tester.binding.performSemanticsAction(
        SemanticsActionEvent(
          type: SemanticsAction.tap,
          viewId: tester.view.viewId,
          nodeId: node.id,
        ),
      );
      await settled(tester);
      expect(asked(fake).sent.single.text, 'Go on');
      semantics.dispose();
      await endPhone(tester, phone);
    });

    testWidgets('a box opened with something written takes a tap at once, on '
        'its side$motion', (tester) async {
      final (phone, fake) = await openFern(
        tester,
        size: const Size(844, 390),
        still: still,
      );
      await write(tester, 'Go on');
      await tester.tap(_queue);
      await settled(tester);
      expect(asked(fake).sent.single.queue, isTrue);
      await endPhone(tester, phone);
    });
  }

  testWidgets('a tap before the question is drawn does not send in its place', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(),
      items: _asks,
      size: const Size(844, 390),
    );
    await write(tester, 'Go on');
    _emit(fake, fernWaits());
    await tester.idle();
    expect(fernState(phone).waiting, isTrue, reason: 'heard');
    expect(_queue, findsOne, reason: 'not drawn');
    await tester.tapAt(tester.getCenter(_queue));
    await settled(tester);
    expect(asked(fake).sent, isEmpty);
    await endPhone(tester, phone);
  });
}
