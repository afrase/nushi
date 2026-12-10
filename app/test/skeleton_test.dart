import 'dart:math';

import 'package:flutter/rendering.dart';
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
  for (final size in [11.5, 12.0, 13.0]) {
    testWidgets('a line is as tall as text at $size, so the text takes its '
        'place without a move', (tester) async {
      await tester.pumpWidget(
        themed(
          Builder(
            builder: (context) {
              final theme = NushiTheme.of(context);
              final style = theme.ui(theme.t.text, size: size);
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Agile fox', key: const Key('text'), style: style),
                  SizedBox(
                    width: 100,
                    child: Skeleton.line(key: const Key('line'), size: size),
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

  // A band crossed each group at its own speed (2026-12-10): about 1450 a
  // second over a wide list, a step a tick, 130 over a short line.
  testWidgets('its bands lie in the window, one speed for every group: a '
      'wide group and short ones under it light alike, and a tick moves '
      'a band under 18', (tester) async {
    const width = 1400.0;
    addTearDown(() => Shine.stopAt = 0);
    viewport(tester, const Size(width, 100));
    Widget bar(double w) => SizedBox(
      width: w,
      child: Shimmer(
        later: false,
        child: Skeleton.block(width: w, height: 10, radius: 0),
      ),
    );
    await tester.pumpWidget(
      themed(
        RepaintBoundary(
          key: const ValueKey('box'),
          child: Align(
            alignment: Alignment.topLeft,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                bar(width),
                Row(children: [for (var i = 0; i < 14; i++) bar(width / 14)]),
              ],
            ),
          ),
        ),
      ),
    );
    final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const ValueKey('box')),
    );
    // The lightness of each column of a row of pixels.
    Future<List<double>> row(double at, int y) async {
      Shine.stopAt = at;
      for (final e in find.byType(Shimmer).evaluate()) {
        (e as StatelessElement).markNeedsBuild();
      }
      await tester.pump();
      return (await tester.runAsync(() async {
        final image = await boundary.toImage();
        try {
          final bytes = (await image.toByteData())!;
          return [
            for (var x = 0; x < width; x++)
              bytes.getUint8((y * image.width + x) * 4) / 255,
          ];
        } finally {
          image.dispose();
        }
      }))!;
    }

    int brightest(List<double> r) {
      var at = 0;
      for (var x = 1; x < r.length; x++) {
        if (r[x] > r[at]) at = x;
      }
      return at;
    }

    for (final at in [0.3, 0.3 + 1 / (2 * pulseRate)]) {
      final wide = await row(at, 5);
      final short = await row(at, 15);
      for (var x = 0; x < width; x++) {
        expect(short[x], closeTo(wide[x], 1.5 / 255), reason: 'x $x at $at');
      }
    }
    final before = await row(0.3, 5);
    final after = await row(0.3 + 1 / (2 * pulseRate), 5);
    // A band shows, and a tick later it is 700 / 40 further on.
    expect(before.reduce(max) - before.reduce(min), greaterThan(0.02));
    expect(brightest(after) - brightest(before), inInclusiveRange(16, 19));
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
