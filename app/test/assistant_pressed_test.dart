import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show Button;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings_rows.dart' show SettingsPage;

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'one_spinner.dart';
import 'settings_harness.dart';

// Settings › Assistant's Turn on and Turn off while their call runs (ADR
// 0153, docs/design.md's Button): the button keeps its words and its
// place, a spinner on it, never renamed to what it's doing.

const ValueKey<String> _turnOnOpen = ValueKey('assistant-turn-on-open');
const ValueKey<String> _turnOn = ValueKey('assistant-turn-on');
const ValueKey<String> _turnOff = ValueKey('assistant-turn-off');

/// Holds the fake's SetAssistant until the returned gate completes, then
/// answers it as the fake does.
Completer<void> _holdSet(FakeDaemon fake) {
  final gate = Completer<void>();
  fake.on(
    (i) => i is SetAssistantRequest
        ? gate.future.then((_) => fake.answerAssistant(i))
        : null,
  );
  return gate;
}

/// [button]'s spinner beside its words [label], not over them in their
/// place as a busy button's with no running words.
void _expectSpinnerBeside(WidgetTester tester, Finder button, String label) {
  final spinner = find.descendant(of: button, matching: find.byType(Spinner));
  expect(spinner, findsOne);
  final words = find.descendant(of: button, matching: find.text(label));
  expect(
    tester.getRect(spinner).right,
    lessThanOrEqualTo(tester.getRect(words).left),
  );
}

/// The Turn on sheet open over Settings › Assistant, Turn on pressed and
/// its call running past [Waits.loading]; Turn on's place before.
Future<Rect> _pressTurnOn(WidgetTester tester) async {
  await tester.tap(find.byKey(_turnOnOpen));
  await tester.pumpAndSettle();
  final before = tester.getRect(find.byKey(_turnOn));
  await tester.tap(find.byKey(_turnOn));
  await tester.pump(Waits.loading * 2);
  return before;
}

/// Turn off… pressed on Settings › Assistant, its confirm answered and
/// its call running past [Waits.loading]; Turn off…'s place before.
Future<Rect> _pressTurnOff(WidgetTester tester) async {
  final before = tester.getRect(find.byKey(_turnOff));
  await tester.tap(find.byKey(_turnOff));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Turn off').last);
  await tester.pump(Waits.loading * 2);
  // The confirm's exit, its call still running.
  await tester.pumpAndSettle();
  expect(find.text('Turn off the assistant?'), findsNothing);
  return before;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('Turn on keeps its words and place while it runs, a spinner '
      'on it', (tester) async {
    final fake = settingsFake();
    final gate = _holdSet(fake);
    final d = await pumpSettingsApp(tester, fake, SettingsSection.assistant);
    final before = await _pressTurnOn(tester);
    final button = find.byKey(_turnOn);
    expect(shownLabel(tester, button), 'Turn on');
    expect(find.textContaining('Turning'), findsNothing);
    _expectSpinnerBeside(tester, button, 'Turn on');
    expect(tester.getRect(button), before);
    expectOneSpinner(tester, find.byType(Dialog), reason: 'Turn on runs');
    gate.complete();
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.on, isTrue);
    expect(find.byKey(_turnOn), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Turn off… keeps its words and place while it runs, a '
      'spinner on it', (tester) async {
    final fake = withAssistant(settingsFake());
    final gate = _holdSet(fake);
    final d = await pumpSettingsApp(tester, fake, SettingsSection.assistant);
    final before = await _pressTurnOff(tester);
    final button = find.byKey(_turnOff);
    expect(shownLabel(tester, button), 'Turn off…');
    expect(find.textContaining('Turning'), findsNothing);
    _expectSpinnerBeside(tester, button, 'Turn off…');
    expect(tester.getRect(button), before);
    expectOneSpinner(tester, find.byType(SettingsPage), reason: 'Turn off');
    gate.complete();
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.on, isFalse);
    expect(find.byKey(_turnOnOpen), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  // The page with Turn on, then Turn off…, pressed and running, wide and
  // narrow, dark and light.
  for (final (size, sizeName) in [
    (const Size(1700, 1000), '1700'),
    (const Size(720, 900), '720'),
  ]) {
    for (final brightness in Brightness.values) {
      final theme = brightness.name;
      renderTest('renders pressed $sizeName $theme', (tester) async {
        final fake = settingsFake();
        var gate = _holdSet(fake);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: brightness,
        );
        final app = find.byType(NushiApp);
        await _pressTurnOn(tester);
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_turn_on_pressed_${sizeName}_$theme',
        );
        gate.complete();
        await tester.pumpAndSettle();
        d.openSettings(section: SettingsSection.assistant);
        await tester.pumpAndSettle();
        gate = _holdSet(fake);
        await _pressTurnOff(tester);
        expect(find.byType(Button), findsWidgets);
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_turn_off_pressed_${sizeName}_$theme',
        );
        gate.complete();
        await tester.pumpAndSettle();
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
