import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

import 'harness.dart';

/// The box [find]'s one [Spinner] is laid out in, and the arc it paints.
Size _spinnerBox(WidgetTester tester) => tester.getSize(
  find.descendant(of: find.byType(Spinner), matching: find.byType(CustomPaint)),
);

Widget _spinner({bool still = false, Tokens tokens = Tokens.dark}) => themed(
  const Center(child: SizedBox.square(dimension: 14, child: Spinner())),
  tokens: tokens,
  still: still,
);

void main() {
  testWidgets('it turns at the pulse rate, not every frame', (tester) async {
    Shine.stopAt = null; // as in the app
    addTearDown(() => Shine.stopAt = 0);
    await tester.pumpWidget(_spinner());
    var frames = 0;
    var counting = true;
    tester.binding.addPersistentFrameCallback((_) {
      if (counting) frames++;
    });
    // A second of a 60 Hz display.
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(microseconds: 16667));
    }
    counting = false;
    expect(frames, inInclusiveRange(pulseRate - 1, pulseRate + 1));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('rebuilt every frame (a command printing fast), it turns '
      'all the same', (tester) async {
    Shine.stopAt = null;
    addTearDown(() => Shine.stopAt = 0);
    final lines = ValueNotifier(0);
    addTearDown(lines.dispose);
    // Each build a new painter, which RenderCustomPaint swaps in: the old
    // one leaves the clock and the new one comes, in the same frame.
    await tester.pumpWidget(
      themed(
        ValueListenableBuilder(
          valueListenable: lines,
          // A Spinner built anew, as RunnableBlock builds one.
          // ignore: prefer_const_constructors
          builder: (context, n, _) => Center(child: Spinner()),
        ),
      ),
    );
    const period = Duration(seconds: 10);
    final from = pulseClock.phase(period);
    for (var i = 0; i < 60; i++) {
      lines.value++;
      await tester.pump(const Duration(microseconds: 16667));
    }
    // A second on, within a tick.
    expect(pulseClock.phase(period), closeTo(from + 0.1, 0.006));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('while Nushi is not in front, it is the still frame, drawn '
      'once', (tester) async {
    Shine.stopAt = null;
    addTearDown(() => Shine.stopAt = 0);
    viewport(tester, const Size(40, 40), ratio: 3);
    await tester.pumpWidget(_spinner());
    await tester.pump(const Duration(milliseconds: 730)); // mid-turn
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    addTearDown(
      () => tester.binding.handleAppLifecycleStateChanged(
        AppLifecycleState.resumed,
      ),
    );
    expect(tester.binding.hasScheduledFrame, isTrue);
    await tester.pump();
    await expectLater(
      find.byType(Scaffold),
      matchesGoldenFile('goldens/spinner_dark.png'),
    );
    await tester.pump(const Duration(seconds: 1));
    expect(tester.binding.hasScheduledFrame, isFalse);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('with Reduce Motion it stands still', (tester) async {
    Shine.stopAt = null;
    addTearDown(() => Shine.stopAt = 0);
    await tester.pumpWidget(_spinner(still: true));
    await tester.pump();
    expect(tester.binding.hasScheduledFrame, isFalse);
  });

  // The Worktrees widget's oval (2026-12-10): a BusySpinner in an
  // Expanded was laid out the row's width and drew a flat ellipse.
  testWidgets('a spinner its parent stretches wide stays square', (
    tester,
  ) async {
    for (final spinner in [
      const BusySpinner(size: 10.5),
      const BusyWords('', size: 11.5),
    ]) {
      await tester.pumpWidget(
        themed(
          Center(
            child: ConstrainedBox(
              constraints: BoxConstraints.tight(const Size(300, 40)),
              child: spinner,
            ),
          ),
        ),
      );
      final box = _spinnerBox(tester);
      expect(box.width, box.height, reason: '$spinner');
      // In an Expanded, as the Worktrees row had it.
      await tester.pumpWidget(
        themed(
          SizedBox(
            width: 300,
            child: Row(children: [Expanded(child: spinner)]),
          ),
        ),
      );
      final inRow = _spinnerBox(tester);
      expect(inRow.width, inRow.height, reason: '$spinner in an Expanded');
    }
  });

  testWidgets('a raw spinner in a box wider than tall draws a round ring '
      'in its middle', (tester) async {
    await tester.pumpWidget(
      themed(
        const Center(child: SizedBox(width: 300, height: 10, child: Spinner())),
      ),
    );
    final paint = tester.renderObject(
      find.descendant(
        of: find.byType(Spinner),
        matching: find.byType(CustomPaint),
      ),
    );
    expect(
      paint,
      paints..arc(
        rect: Rect.fromCenter(
          center: const Offset(150, 5),
          width: 10,
          height: 10,
        ).deflate(0.75),
      ),
    );
  });

  for (final (name, tokens) in [
    ('light', Tokens.light),
    ('dark', Tokens.dark),
  ]) {
    testWidgets('golden, a still frame, $name', (tester) async {
      viewport(tester, const Size(40, 40), ratio: 3);
      await tester.pumpWidget(_spinner(tokens: tokens));
      await expectLater(
        find.byType(Scaffold),
        matchesGoldenFile('goldens/spinner_$name.png'),
      );
    });
  }
}
