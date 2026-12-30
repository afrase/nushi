import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/header_mark.dart';
import 'package:nushi/chats/phase_pill.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';

import 'fake_daemon.dart';
import 'harness.dart';

void main() {
  setUpAll(loadFonts);
  for (final still in [false, true]) {
    testWidgets('only a send wakes the header moon, still: $still', (
      tester,
    ) async {
      final chat = ChatState('wave', '/garden')..asleep = true;
      addTearDown(chat.dispose);
      Future<void> show() => tester.pumpWidget(
        themed(
          Center(child: PhasePill(chat.phase, lead: HeaderMark(chat))),
          still: still,
        ),
      );
      final sunrise = find.descendant(
        of: find.byType(HeaderMark),
        matching: find.byWidgetPredicate(
          (w) => w is CustomPaint && w.foregroundPainter != null,
        ),
      );
      await show();
      expect(find.byType(SleepMark), findsOne);
      chat
        ..asleep = false
        ..busy = true;
      await show();
      expect(sunrise, findsNothing); // a reopen
      chat
        ..busy = false
        ..asleep = true;
      await show();
      chat.outbox.answer(null);
      await show();
      chat
        ..asleep = false
        ..busy = true;
      await show();
      expect(find.text('Working'), findsOne);
      await tester.pump();
      await tester.pump(Motion.enter ~/ 2);
      expect(sunrise, still ? findsNothing : findsOne);
      if (!still) {
        expect(
          sunrise,
          paints
            ..path()
            ..circle()
            ..line(),
        );
        await render(tester, find.byType(PhasePill), 'wake-ripple');
      }
      await tester.pump(Motion.enter);
      expect(sunrise, findsNothing);
      expect(find.byType(ChatDot), findsOne);
      chat.busy = false;
      await show();
      chat.outbox.answer('next');
      chat.busy = true;
      await show();
      expect(sunrise, findsNothing);
    });
  }
}
