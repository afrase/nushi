import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';

// Settled by itself: what makes a button deaf to a finger, for how long,
// and what doesn't.

const _step = Duration(milliseconds: 20);

void main() {
  var taps = 0;
  setUp(() => taps = 0);

  Widget button({bool came = false}) => Settled(
    came: came,
    child: GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => taps++,
      child: const SizedBox(width: 200, height: 60, child: Text('Go')),
    ),
  );
  final go = find.text('Go');

  /// The button [over] a gap that [high] gives.
  Widget under(ValueNotifier<double> high) => MaterialApp(
    home: Align(
      alignment: Alignment.topLeft,
      child: ValueListenableBuilder(
        valueListenable: high,
        builder: (context, h, child) => Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox(height: h),
            child!,
          ],
        ),
        child: button(),
      ),
    ),
  );

  testWidgets('moved by what’s around it, it waits after the last of it', (
    tester,
  ) async {
    final high = ValueNotifier<double>(0);
    addTearDown(high.dispose);
    await tester.pumpWidget(under(high));
    await tester.tap(go);
    expect(taps, 1, reason: 'there from the first: no wait');

    for (final h in [20.0, 40.0]) {
      high.value = h;
      await tester.pump();
      var waited = Duration.zero;
      while (waited + _step < Settled.wait - const Duration(milliseconds: 80)) {
        await tester.tap(go, warnIfMissed: false);
        await tester.pump(_step);
        waited += _step;
      }
    }
    expect(taps, 1);
    await tester.pump(Settled.wait);
    await tester.tap(go);
    expect(taps, 2);
  });

  testWidgets('a slow move adds up', (tester) async {
    final high = ValueNotifier<double>(0);
    addTearDown(high.dispose);
    await tester.pumpWidget(under(high));
    for (var i = 0; i < 5; i++) {
      high.value += 0.4;
      await tester.pump(_step);
    }
    await tester.tap(go, warnIfMissed: false);
    expect(taps, 0);
    await tester.pump(Settled.wait);
  });

  testWidgets('moves without end don’t keep it from a finger', (tester) async {
    final high = ValueNotifier<double>(0);
    addTearDown(high.dispose);
    await tester.pumpWidget(under(high));
    Future<void> moving(Duration time) async {
      for (var t = Duration.zero; t < time; t += _step * 5) {
        high.value = high.value == 0 ? 30 : 0;
        await tester.pump(_step * 5);
      }
    }

    await moving(Settled.most - _step * 5);
    await tester.tap(go, warnIfMissed: false);
    expect(taps, 0);
    await moving(Settled.wait + _step * 10);
    await tester.tap(go);
    expect(taps, 1);
    await tester.pump(Settled.wait);
  });

  testWidgets('come to a page that was there, it waits', (tester) async {
    await tester.pumpWidget(
      MaterialApp(home: Center(child: button(came: true))),
    );
    await tester.tap(go, warnIfMissed: false);
    expect(taps, 0);
    await tester.pump(Settled.wait);
    await tester.tap(go);
    expect(taps, 1);
  });

  testWidgets('a finger’s own scroll is no reason to wait, but a jump is', (
    tester,
  ) async {
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    await tester.pumpWidget(
      MaterialApp(
        home: ListView(
          controller: scroll,
          children: [
            const SizedBox(height: 300),
            button(),
            const SizedBox(height: 2000),
          ],
        ),
      ),
    );
    await tester.drag(go, const Offset(0, -100));
    await tester.pump();
    expect(scroll.offset, greaterThan(50));
    await tester.tap(go);
    expect(taps, 1);
    await tester.fling(go, const Offset(0, -60), 300);
    await tester.pumpAndSettle();
    await tester.tap(go);
    expect(taps, 2);
    scroll.jumpTo(0);
    await tester.pump();
    await tester.tap(go, warnIfMissed: false);
    expect(taps, 2);
    await tester.pump(Settled.wait);
  });

  testWidgets('a page sliding in moves nothing on it', (tester) async {
    final nav = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      MaterialApp(navigatorKey: nav, home: const SizedBox()),
    );
    nav.currentState!
        .push(MaterialPageRoute<void>(builder: (_) => Center(child: button())))
        .ignore();
    await tester.pumpAndSettle();
    await tester.tap(go);
    expect(taps, 1);
  });
}
