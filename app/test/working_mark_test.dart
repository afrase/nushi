import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/chats/working_mark.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/sidebar/sidebar_groups.dart';
import 'package:nushi/theme/theme.dart';

import 'harness.dart';

final Finder _ripple = find.byWidgetPredicate(
  (w) => w is CustomPaint && w.painter is WorkingMark,
);

void main() {
  testWidgets('the dot and ripple swell together, then return', (tester) async {
    Shine.stopAt = null;
    addTearDown(() => Shine.stopAt = 0);
    await tester.pumpWidget(themed(const Center(child: PhaseDot(.working))));

    (double, double) radii() {
      late double dot;
      late double ringScale;
      expect(
        _ripple,
        paints..everything((method, args) {
          if (method == #drawCircle) dot = args[1] as double;
          if (method == #scale) ringScale = args.first as double;
          return true;
        }),
      );
      return (dot, ringScale);
    }

    final start = radii();
    final quarter = WorkingMark.period ~/ 4;
    await tester.pump(quarter);
    final (dot, ring) = radii();
    expect(dot, greaterThan(start.$1));
    expect(ring, greaterThan(start.$2));
    await tester.pump(quarter * 3);
    expect(radii(), start);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('with Reduce Motion, a starting chat, working chat and group '
      'keep the ripple without running the clock', (tester) async {
    Shine.stopAt = null;
    addTearDown(() => Shine.stopAt = 0);
    final chat = ChatState('a', '/garden')..busy = true;
    addTearDown(chat.dispose);
    await tester.pumpWidget(
      themed(
        Column(
          children: [
            const StartingRow(agent: ''),
            ChatDot(chat: chat),
            const PhaseDot(.working),
          ],
        ),
        still: true,
      ),
    );
    await tester.pump();
    expect(_ripple, findsNWidgets(3));
    for (final mark in _ripple.evaluate()) {
      expect(
        mark.renderObject,
        paints
          ..circle(color: Tokens.dark.running)
          ..path(style: PaintingStyle.stroke),
      );
    }
    expect(pulseClock.running, isFalse);
    expect(tester.binding.hasScheduledFrame, isFalse);
  });
}
