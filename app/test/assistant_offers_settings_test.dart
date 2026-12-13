import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings_assistant.dart';
import 'package:nushi/theme/theme.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

// Settings › Assistant's Offers row (spec 9.3): the switch on, off and
// with options.json unreadable, its toast, and Restore.

const ValueKey<String> _switch = ValueKey('assistant-offers-switch');
const ValueKey<String> _problem = ValueKey('assistant-offers-problem');
const ValueKey<String> _restore = ValueKey('assistant-offers-restore');
const _unreadable = "Can't read options.json: line 1 is not JSON";

FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

/// Settings on Assistant over the whole app.
Future<Daemon> _settings(
  WidgetTester tester,
  FakeDaemon fake, {
  bool bundled = false,
  Size size = const Size(1700, 1000),
  Brightness brightness = Brightness.dark,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d
    ..bundled = bundled ? '7-2000' : null
    ..select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  d.openSettings(section: SettingsSection.assistant);
  await tester.pumpAndSettle();
  return d;
}

bool _on(WidgetTester tester) => tester
    .widget<Toggle>(
      find.descendant(of: find.byKey(_switch), matching: find.byType(Toggle)),
    )
    .value;

void main() {
  setUpAll(loadFonts);

  testWidgets('on: the switch on; off writes options.json and says so', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _settings(tester, fake);
    expect(find.text(offersAbout), findsOneWidget);
    expect(_on(tester), isTrue);
    expect(find.byKey(_problem), findsNothing);
    final before = tester.getRect(find.byKey(_switch));
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    final set = fake.beta2Calls.whereType<SetAssistantOffersRequest>();
    expect(set.single.on, isFalse);
    expect(d.assistant.value!.offersOff, isTrue);
    expect(_on(tester), isFalse);
    expect(find.text(offersOffToast), findsOneWidget);
    expect(tester.getRect(find.byKey(_switch)), before);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('off: the switch off; on again says so', (tester) async {
    final fake = _fake()..offers(on: false);
    final d = await _settings(tester, fake);
    expect(_on(tester), isFalse);
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(
      fake.beta2Calls.whereType<SetAssistantOffersRequest>().single.on,
      isTrue,
    );
    expect(_on(tester), isTrue);
    expect(find.text(offersOnToast), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the agent turning them off shows at once', (tester) async {
    final fake = _fake();
    final d = await _settings(tester, fake);
    fake
      ..offers(on: false)
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_on(tester), isFalse);
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('unreadable: why, and Restore writes the last value that '
      'read', (tester) async {
    final fake = _fake()..offers(on: false, problem: _unreadable);
    final d = await _settings(tester, fake);
    expect(find.byKey(_problem), findsOneWidget);
    expect(find.text(_unreadable), findsOneWidget);
    expect(
      find.text(
        'Offers stay off until it reads. Restore writes it again with '
        'them off.',
      ),
      findsOneWidget,
    );
    // The switch keeps the last good value, in its place.
    expect(_on(tester), isFalse);
    final before = tester.getRect(find.byKey(_switch));
    await tester.tap(find.byKey(_restore));
    await tester.pumpAndSettle();
    expect(
      fake.beta2Calls.whereType<SetAssistantOffersRequest>().single.on,
      isFalse,
    );
    expect(find.byKey(_problem), findsNothing);
    expect(d.assistant.value!.offersProblem, isEmpty);
    expect(tester.getRect(find.byKey(_switch)), before);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("Restore's spinner on itself while it writes", (tester) async {
    final fake = _fake()..offers(on: true, problem: _unreadable);
    final held = Completer<void>();
    fake.on(
      (input) => input is SetAssistantOffersRequest
          ? held.future.then((_) => null)
          : null,
    );
    final d = await _settings(tester, fake);
    await tester.tap(find.byKey(_restore));
    await tester.pump();
    // Its label kept while it runs (spec 10.9).
    expect(shownLabel(tester, find.byKey(_restore)), 'Restore');
    held.complete();
    await tester.pumpAndSettle();
    expect(
      fake.beta2Calls.whereType<SetAssistantOffersRequest>().single.on,
      isTrue,
    );
    expect(find.byKey(_problem), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon of beta 1: the switch off, saying why', (tester) async {
    final fake = _fake()..beforeBeta2();
    final d = await _settings(tester, fake, bundled: true);
    expect(find.byKey(const ValueKey('assistant-offers')), findsOneWidget);
    expect(_on(tester), isFalse);
    expect(
      tester
          .widget<Toggle>(
            find.descendant(
              of: find.byKey(_switch),
              matching: find.byType(Toggle),
            ),
          )
          .onChanged,
      isNull,
    );
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('assistant-beta2-older')),
        matching: find.text(assistantBeta2Why),
      ),
      findsOneWidget,
    );
    expect(find.text(assistantBeta2Why), findsOneWidget);
    expect(
      find.text('Nushi will update its daemon when the chats are idle.'),
      findsWidgets,
    );
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  // Component goldens, both themes: the page with options.json
  // unreadable.
  for (final (tokens, name) in [
    (Tokens.dark, 'dark'),
    (Tokens.light, 'light'),
  ]) {
    testWidgets('golden ($name)', (tester) async {
      final fake = _fake()..offers(on: false, problem: _unreadable);
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.assistant,
        tokens: tokens,
        size: const Size(1000, 640),
      );
      await expectLater(
        find.byType(AssistantSection),
        matchesGoldenFile('goldens/assistant_settings_offers_$name.png'),
      );
      await tester.pumpWidget(const SizedBox());
      d.dispose();
    }, variant: onMac);
  }

  // The page over the whole window, wide and narrow: offers off, then
  // options.json unreadable.
  for (final (size, sizeName) in [
    (const Size(1700, 1000), '1700'),
    (const Size(720, 900), '720'),
  ]) {
    for (final brightness in Brightness.values) {
      final theme = brightness.name;
      renderTest('renders $sizeName $theme', (tester) async {
        final fake = withAssistant(settingsFake())..offers(on: false);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: brightness,
        );
        final app = find.byType(NushiApp);
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_offers_off_${sizeName}_$theme');
        fake
          ..offers(on: false, problem: _unreadable)
          ..sendAssistant();
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_offers_unreadable_${sizeName}_$theme',
        );
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('renders beta 1 $sizeName $theme', (tester) async {
        final d = await _settings(
          tester,
          _fake()..beforeBeta2(),
          bundled: true,
          size: size,
          brightness: brightness,
        );
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_settings_beta1_${sizeName}_$theme',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
