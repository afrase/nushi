import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

import 'harness.dart';

/// Two lines and a dot, as a widget's rows show while they load.
Widget _rows({bool later = false}) => Center(
  child: SizedBox(
    width: 240,
    child: Shimmer(
      later: later,
      child: const Column(
        children: [
          Skeleton.line(size: 12),
          Row(
            children: [
              Skeleton.block(width: 7, height: 7),
              SizedBox(width: 6),
              Expanded(child: Skeleton.line(widthFactor: 0.6)),
            ],
          ),
        ],
      ),
    ),
  ),
);

/// Every loop running, as in the app.
void _moving() {
  Shine.stopAt = null;
  addTearDown(() => Shine.stopAt = 0);
}

void main() {
  for (final (size, code) in [
    (11.5, false),
    (12.0, false),
    (13.0, false),
    (11.5, true),
  ]) {
    testWidgets('a line is as tall as text at $size${code ? ' in code' : ''}, '
        'so the text takes its place without a move', (tester) async {
      await tester.pumpWidget(
        themed(
          Builder(
            builder: (context) {
              final theme = NushiTheme.of(context);
              final style = code
                  ? theme.code(theme.t.text, size: size)
                  : theme.ui(theme.t.text, size: size);
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Agile fox', key: const Key('text'), style: style),
                  SizedBox(
                    width: 100,
                    child: Skeleton.line(
                      key: const Key('line'),
                      size: size,
                      code: code,
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      );
      expect(
        tester.getSize(find.byKey(const Key('line'))).height,
        tester.getSize(find.byKey(const Key('text'))).height,
      );
    });
  }

  testWidgets('a line takes its width, or its share of what it is given', (
    tester,
  ) async {
    await tester.pumpWidget(
      themed(
        const Center(
          child: SizedBox(
            width: 200,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Skeleton.line(key: Key('fixed'), width: 96),
                Skeleton.line(key: Key('share'), widthFactor: 0.5),
                Skeleton.line(key: Key('all')),
              ],
            ),
          ),
        ),
      ),
    );
    double width(String k) => tester.getSize(find.byKey(Key(k))).width;
    expect([width('fixed'), width('share'), width('all')], [96, 100, 200]);
  });

  testWidgets('a short wait shows nothing, its room kept; past the wait it '
      'shows', (tester) async {
    await tester.pumpWidget(themed(_rows(later: true)));
    final room = tester.getSize(find.byType(Shimmer));
    expect(find.byType(Skeleton).hitTestable(), findsNothing);
    bool shown() => tester.widget<Visibility>(find.byType(Visibility)).visible;
    expect(shown(), isFalse);
    await tester.pump(Waits.loading - const Duration(milliseconds: 1));
    expect(shown(), isFalse);
    await tester.pump(const Duration(milliseconds: 1));
    expect(shown(), isTrue);
    expect(find.byType(Skeleton).hitTestable(), findsWidgets);
    expect(tester.getSize(find.byType(Shimmer)), room);
  });

  testWidgets('it sweeps on the shared clock, and once the last skeleton '
      'goes nothing ticks', (tester) async {
    _moving();
    await tester.pumpWidget(themed(_rows()));
    expect(pulseClock.running, isTrue);
    var frames = 0;
    var counting = true;
    tester.binding.addPersistentFrameCallback((_) {
      if (counting) frames++;
    });
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(microseconds: 16667));
    }
    counting = false;
    expect(frames, inInclusiveRange(pulseRate - 1, pulseRate + 1));
    await tester.pumpWidget(themed(const SizedBox()));
    await tester.pump();
    expect(pulseClock.running, isFalse);
    await tester.pump(const Duration(seconds: 1));
    expect(tester.binding.hasScheduledFrame, isFalse);
  });

  testWidgets('with Reduce Motion it is a still fill', (tester) async {
    _moving();
    await tester.pumpWidget(themed(_rows(), still: true));
    await tester.pump();
    expect(find.byType(ShaderMask), findsNothing);
    expect(pulseClock.running, isFalse);
    expect(tester.binding.hasScheduledFrame, isFalse);
  });

  testWidgets('while Nushi is not in front it stands still', (tester) async {
    _moving();
    await tester.pumpWidget(themed(_rows()));
    await tester.pump(const Duration(milliseconds: 500));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    addTearDown(
      () => tester.binding.handleAppLifecycleStateChanged(
        AppLifecycleState.resumed,
      ),
    );
    await tester.pump();
    expect(pulseClock.running, isFalse);
    await tester.pump(const Duration(seconds: 1));
    expect(tester.binding.hasScheduledFrame, isFalse);
    // The mask lets the fill through as it is.
    expect(
      tester.widget<ShaderMask>(find.byType(ShaderMask)).blendMode,
      BlendMode.dst,
    );
    await tester.pumpWidget(themed(const SizedBox()));
  });

  testWidgets('where tickers are off (a tucked pane) it hears no clock', (
    tester,
  ) async {
    _moving();
    await tester.pumpWidget(themed(TickerMode(enabled: false, child: _rows())));
    expect(pulseClock.running, isFalse);
    expect(find.byType(ShaderMask), findsNothing);
  });

  testWidgets('a screen reader hears one Loading, not its pieces', (
    tester,
  ) async {
    final semantics = tester.ensureSemantics();
    await tester.pumpWidget(themed(_rows()));
    expect(find.bySemanticsLabel('Loading'), findsOneWidget);
    semantics.dispose();
  });
}
