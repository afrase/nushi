import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_menu.dart'
    show offersOffToast, offersOnToast;
import 'package:nushi/assistant/offers_card.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'assistant/u4_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Today's Offers card (ADR 0168, spec 9.3, lean call 14): only while the
// assistant's offers are off, with Turn on, or while its options.json
// doesn't read, with the daemon's words and Restore.

/// The daemon's words for an options.json that doesn't read (invented).
const _problem =
    "Can't read options.json: invalid character 'o' looking for "
    'beginning of value';

/// Chat c and the assistant on, its chat ending with the morning reply.
FakeDaemon _fake() =>
    FakeDaemon([chat('c', 'claude', 'Prune the roses')])..morningWithOffers();

/// The window on Today.
Future<Daemon> _open(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1000),
  Brightness? brightness,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// [f] in Today's column.
Finder _inColumn(Finder f) =>
    find.descendant(of: find.byType(TodayColumn), matching: f);

/// The Offers card, by its title.
Finder _card() => _inColumn(find.text('Offers'));

void main() {
  setUpAll(loadFonts);

  testWidgets('no card while offers are on, nor from a daemon of beta 1', (
    tester,
  ) async {
    final d = await _open(tester, _fake());
    expect(_card(), findsNothing);
    expect(offersCard(d), isNull);
    await closeView(tester, d);
    // Beta 1 knows no offers: even one said off draws nothing.
    final old = _fake()
      ..beforeBeta2()
      ..offers(on: false);
    final again = await _open(tester, old);
    expect(_card(), findsNothing);
    await closeView(tester, again);
  }, variant: onMac);

  testWidgets('off: the card says so first in the column, and Turn on '
      'turns them on, says so, and the card goes', (tester) async {
    final fake = _fake()..offers(on: false);
    final d = await _open(tester, fake);
    expect(_card(), findsOne);
    expect(_inColumn(find.text(offersOffWords)), findsOne);
    // First: above Coming up.
    expect(
      tester.getTopLeft(_card()).dy,
      lessThan(tester.getTopLeft(_inColumn(find.text('Coming up'))).dy),
    );
    await tester.tap(_inColumn(buttonLabeled('Turn on')));
    await tester.pumpAndSettle();
    final set = fake.beta2Calls.whereType<SetAssistantOffersRequest>().single;
    expect(set.on, isTrue);
    expect(find.text(offersOnToast), findsOne);
    expect(_card(), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  for (final on in [true, false]) {
    testWidgets('unreadable with offers ${on ? 'on' : 'off'}: its words and '
        'Restore, which writes back the last good value', (tester) async {
      final fake = _fake()..offers(on: on, problem: _problem);
      final d = await _open(tester, fake);
      expect(_card(), findsOne);
      expect(_inColumn(find.text(_problem)), findsOne);
      expect(_inColumn(find.text(offersOffWords)), findsNothing);
      await tester.tap(_inColumn(buttonLabeled('Restore')));
      await tester.pumpAndSettle();
      final set = fake.beta2Calls.whereType<SetAssistantOffersRequest>().single;
      expect(set.on, on);
      expect(find.text(on ? offersOnToast : offersOffToast), findsOne);
      // Written back, the problem is gone: off keeps the card in its
      // off state, on takes it away.
      expect(_inColumn(find.text(_problem)), findsNothing);
      expect(_card(), on ? findsNothing : findsOne);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('folded, the card still says its state', (tester) async {
    final fake = _fake()..offers(on: false);
    final d = await _open(tester, fake);
    await tester.tap(_card());
    await tester.pumpAndSettle();
    expect(_inColumn(find.text(offersOffWords)), findsNothing);
    expect(
      find.descendant(
        of: find.ancestor(of: _card(), matching: find.byType(PanelWidget)),
        matching: find.text('Off'),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('golden of the card, off and unreadable, ${b.name}', (
      tester,
    ) async {
      for (final (state, problem) in [('off', ''), ('problem', _problem)]) {
        final fake = _fake()..offers(on: false, problem: problem);
        final d = await _open(tester, fake, brightness: b);
        await expectLater(
          find.ancestor(of: _card(), matching: find.byType(PanelWidget)),
          matchesGoldenFile(
            'goldens/assistant_offers_card_${state}_${b.name}.png',
          ),
        );
        await closeView(tester, d);
      }
    }, variant: onMac);
  }

  for (final b in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      renderTest('render, Today with offers off at ${width.round()}, '
          '${b.name}', (tester) async {
        final fake = _fake()..offers(on: false);
        final d = await _open(
          tester,
          fake,
          size: Size(width, 1000),
          brightness: b,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_offers_off_${width.round()}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    renderTest('render, Today with options.json unreadable, ${b.name}', (
      tester,
    ) async {
      final fake = _fake()..offers(on: true, problem: _problem);
      final d = await _open(tester, fake, brightness: b);
      await render(
        tester,
        find.byType(NushiApp),
        'assistant_offers_problem_1700_${b.name}',
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
