import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/completions.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/queue.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart' show Scrollable;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// A tap that moves other buttons: one group's going brings another's under
// the finger, and the second tap of two does nothing there.

const _step = Duration(milliseconds: 20);
const _now = 'Send now: stop the turn and send it';

final Finder _sendNow = find.descendant(
  of: find.byType(QueuePills),
  matching: find.byTooltip(_now),
);
final Finder _remove = find.descendant(
  of: find.byType(DraftCards),
  matching: find.byTooltip('Remove'),
);

/// Collects what [fake] is asked of its queue.
List<UnqueueRequest> _unqueued(FakeDaemon fake) {
  final all = <UnqueueRequest>[];
  fake.answer = (r) {
    if (r is! UnqueueRequest) return null;
    all.add(r);
    return UnqueueResponse(
      message: fernQueue(4).firstWhere((m) => m.id == r.id),
    );
  };
  return all;
}

void main() {
  setUpAll(loadFonts);

  for (final still in [false, true]) {
    final motion = still ? ', with no motion' : '';

    for (final apart in const [80, 160, 240, 340]) {
      testWidgets('a card’s × tapped twice sends no queued message, which '
          'came down under it: $apart ms apart$motion', (tester) async {
        final (phone, fake) = await openFern(
          tester,
          c: fernChat(),
          still: still,
        );
        final unqueued = _unqueued(fake);
        await says(tester, fake, queue: fernQueue(1));
        await write(tester, 'Check this please');
        final files = fernState(phone).draft.files
          ..value = [
            const AttachedFile(name: 'a-walk-round-the-garden.txt', size: 2023),
          ];
        await settled(tester);
        final at = tester.getCenter(_remove);
        await tester.tapAt(at);
        for (var t = 0; t < apart; t += _step.inMilliseconds) {
          await tester.pump(_step);
        }
        await tester.tapAt(at);
        await settled(tester);
        expect(files.value, isEmpty);
        expect(unqueued, isEmpty);
        expect(asked(fake).sent, isEmpty);
        // It is there, and takes a tap that's meant.
        expect(tester.getRect(_sendNow).inflate(12).contains(at), isTrue);
        await tester.tapAt(at);
        await settled(tester);
        expect((unqueued.single.id, unqueued.single.sendNow), ('q0', true));
        await endPhone(tester, phone);
      });
    }

    testWidgets('a card’s × tapped twice leaves the card that came to its '
        'place in the row$motion', (tester) async {
      final (phone, _) = await openFern(tester, still: still);
      final files = fernState(phone).draft.files
        ..value = [
          for (final n in const ['a', 'b', 'c'])
            AttachedFile(name: 'bed-$n.txt', size: 20),
        ];
      await settled(tester);
      Scrollable.of(tester.element(_remove.first)).position.jumpTo(0);
      await settled(tester);
      final at = tester.getCenter(_remove.first);
      await tester.tapAt(at);
      await tester.pump(_step * 8);
      await tester.tapAt(at);
      await settled(tester);
      expect([for (final f in files.value) f.name], ['bed-b.txt', 'bed-c.txt']);
      await tester.tapAt(tester.getCenter(_remove.first));
      await settled(tester);
      expect(files.value, hasLength(1));
      await endPhone(tester, phone);
    });

    testWidgets('a command tapped twice sends no queued message, back in its '
        'place$motion', (tester) async {
      final (phone, fake) = await openFern(tester, still: still);
      final unqueued = _unqueued(fake);
      await says(
        tester,
        fake,
        queue: fernQueue(1),
        commands: [Command(name: 'mist', description: 'For one bed')],
      );
      // Written in, the box is as high as it will be with the command.
      await write(tester, 'a');
      final at = tester.getCenter(_sendNow);
      await write(tester, '/');
      expect(
        tester.getRect(find.byType(ChoiceList)).contains(at),
        isTrue,
        reason: 'the commands are over it',
      );
      await tester.tapAt(at);
      await tester.pump(_step * 6);
      await tester.tapAt(at);
      await settled(tester);
      expect(find.byType(ChoiceList), findsNothing);
      expect(unqueued, isEmpty);
      await tester.tapAt(tester.getCenter(_sendNow));
      await settled(tester);
      expect(unqueued, hasLength(1));
      await endPhone(tester, phone);
    });

    testWidgets('a tap that puts the keyboard away answers no prompt that '
        'comes down under it$motion', (tester) async {
      final (phone, fake) = await openFern(
        tester,
        c: fernChat(status: fernWaits()),
        items: [...fernItems().take(6), fernPermission()],
        still: still,
      );
      fake.answer = (r) =>
          r is AnswerPermissionRequest ? AnswerPermissionResponse() : null;
      await tester.showKeyboard(boxField);
      phone.platform.keyboard.value = 336;
      await settled(tester);
      final yes = find.widgetWithText(Button, 'Yes');
      final before = tester.getRect(yes);
      // Beside the card, where a tap only lets go of the field.
      final chat = tester.getRect(find.byType(Transcript));
      final beside = Offset(chat.left + 6, before.center.dy);
      await tester.tapAt(beside);
      phone.platform.keyboard.value = 0;
      await tester.pump();
      await tester.pump(_step);
      expect(tester.getRect(yes).top, isNot(before.top));
      await tester.tap(yes, warnIfMissed: false);
      await settled(tester);
      expect(fake.calls.whereType<AnswerPermissionRequest>(), isEmpty);
      await tester.tap(yes);
      await settled(tester);
      expect(
        fake.calls.whereType<AnswerPermissionRequest>().single.optionId,
        'y',
      );
      await endPhone(tester, phone);
    });
  }
}
