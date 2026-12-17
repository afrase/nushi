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
// assistant's options.json doesn't read, with the daemon's words and
// Restore. Offers switched off show in Settings and the ⋯, not here.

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

  testWidgets('no card while options.json reads, offers on or off, nor '
      'from a daemon of beta 1', (tester) async {
    final d = await _open(tester, _fake());
    expect(_card(), findsNothing);
    expect(offersCard(d), isNull);
    await closeView(tester, d);
    // Switched off on purpose: Settings and the ⋯ say so, Today doesn't.
    final off = await _open(tester, _fake()..offers(on: false));
    expect(_card(), findsNothing);
    expect(offersCard(off), isNull);
    await closeView(tester, off);
    // Beta 1 knows no offers: even one said off draws nothing.
    final old = _fake()
      ..beforeBeta2()
      ..offers(on: false);
    final again = await _open(tester, old);
    expect(_card(), findsNothing);
    await closeView(tester, again);
  }, variant: onMac);

  for (final on in [true, false]) {
    testWidgets('unreadable with offers ${on ? 'on' : 'off'}: its words and '
        'Restore, which writes back the last good value', (tester) async {
      final fake = _fake()..offers(on: on, problem: _problem);
      final d = await _open(tester, fake);
      expect(_card(), findsOne);
      expect(_inColumn(find.text(_problem)), findsOne);
      await tester.tap(_inColumn(buttonLabeled('Restore')));
      await tester.pumpAndSettle();
      final set = fake.beta2Calls.whereType<SetAssistantOffersRequest>().single;
      expect(set.on, on);
      expect(find.text(on ? offersOnToast : offersOffToast), findsOne);
      // Written back, the problem is gone, and the card with it.
      expect(_card(), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('folded, the card still says its state', (tester) async {
    final fake = _fake()..offers(on: false, problem: _problem);
    final d = await _open(tester, fake);
    await tester.tap(_card());
    await tester.pumpAndSettle();
    expect(_inColumn(find.text(_problem)), findsNothing);
    expect(
      find.descendant(
        of: find.ancestor(of: _card(), matching: find.byType(PanelWidget)),
        matching: find.text("Can't read"),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('golden of the card, unreadable, ${b.name}', (tester) async {
      final fake = _fake()..offers(on: false, problem: _problem);
      final d = await _open(tester, fake, brightness: b);
      await expectLater(
        find.ancestor(of: _card(), matching: find.byType(PanelWidget)),
        matchesGoldenFile(
          'goldens/assistant_offers_card_problem_${b.name}.png',
        ),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final b in renderThemes) {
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
