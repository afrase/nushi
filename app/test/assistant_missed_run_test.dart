import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/theme/tokens.dart';
import 'package:nushi/transcript/missed_run.dart';
import 'package:nushi/transcript/transcript.dart';

import 'assistant/u4_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// A schedule's missed run, offered in the assistant's chat (ADR 0168,
// spec 6.4): one notice per schedule, a chip with Run now on the Mac,
// pressed once a later run of it shows; the chip alone on the phone.

/// The assistant on, its chat ending with the morning reply and Friday
/// wrap-up's missed run.
FakeDaemon _fake() => FakeDaemon([chat('c', 'claude', 'Prune the roses')])
  ..morningWithOffers()
  ..missedOffered();

/// The window on the assistant's Today.
Future<Daemon> _window(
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

/// The offer's Run now, in the transcript (Coming up has its own).
Finder _runNow() => find.descendant(
  of: find.byType(MissedRunOffer),
  matching: find.widgetWithText(PillButton, 'Run now'),
);

/// Whether its Run now shows pressed.
bool _ran(WidgetTester tester) =>
    tester.widget<PillButton>(_runNow()).done ?? false;

/// The chip's tone.
NoteTone _tone(WidgetTester tester) => tester
    .widget<NotePill>(
      find.descendant(
        of: find.byType(MissedRunOffer),
        matching: find.byType(NotePill),
      ),
    )
    .tone;

void main() {
  setUpAll(loadFonts);

  testWidgets('a chip with the clock, its words and Run now, which runs '
      'the schedule and then shows pressed', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    expect(
      find.descendant(
        of: find.byType(MissedRunOffer),
        matching: find.widgetWithIcon(NotePill, Icons.schedule),
      ),
      findsOne,
    );
    expect(find.text(missedText), findsOne);
    expect(_tone(tester), NoteTone.needs);
    expect(_ran(tester), isFalse);
    final before = tester.getRect(_runNow());
    await tester.tap(_runNow());
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'friday-wrap-up.md');
    expect(_ran(tester), isTrue);
    expect(_tone(tester), NoteTone.quiet);
    // Pressed, it keeps its place and size, and takes no press again.
    expect(tester.getRect(_runNow()), before);
    await tester.tap(_runNow(), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(fake.runsNow, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('pressed is derived: a later run of the schedule shows it '
      'pressed after a relaunch; a run of another schedule does not', (
    tester,
  ) async {
    final other = _fake();
    final d = await _window(tester, other);
    // The morning run before it is another schedule's, and earlier.
    expect(_ran(tester), isFalse);
    await closeView(tester, d);
    final ran = _fake()..missedRan();
    final again = await _window(tester, ran);
    expect(_ran(tester), isTrue);
    await closeView(tester, again);
  }, variant: onMac);

  for (final size in [const Size(390, 844), const Size(375, 667)]) {
    testWidgets('on the phone at ${size.width.round()} its words show whole, '
        'without Run now', (tester) async {
      final phone = await startPhone(tester, _fake(), size: size);
      phone.opening.value = assistantChatId;
      await tester.pumpAndSettle();
      expect(find.text(missedText), findsOne);
      expect(find.byType(MissedRunOffer), findsOne);
      expect(_runNow(), findsNothing);
      // Never cut: it wraps.
      final words = tester.widget<Text>(find.text(missedText));
      expect((words.maxLines, words.overflow), (null, null));
      expectTextInside(tester, size.width);
      await endPhone(tester, phone);
    });
  }

  testWidgets('golden of the offer, both themes', (tester) async {
    for (final (b, tokens) in [
      (Brightness.dark, Tokens.dark),
      (Brightness.light, Tokens.light),
    ]) {
      final d = await _window(tester, _fake(), brightness: b);
      viewport(tester, const Size(720, 300), brightness: b);
      await tester.pumpWidget(
        themed(
          Transcript(chat: d.assistantChat!, daemon: d, onReply: null),
          tokens: tokens,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(Scaffold),
        matchesGoldenFile('goldens/assistant_missed_run_${b.name}.png'),
      );
      await closeView(tester, d);
    }
  }, variant: onMac);

  for (final brightness in renderThemes) {
    final name = brightness.name;
    for (final width in [1700.0, 720.0]) {
      renderTest('render, a missed run at ${width.round()}, $name', (
        tester,
      ) async {
        final fake = _fake();
        final d = await _window(
          tester,
          fake,
          size: Size(width, 1000),
          brightness: brightness,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_missed_run_${width.round()}_$name',
        );
        await tester.tap(_runNow());
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_missed_run_ran_${width.round()}_$name',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    renderTest('render, a missed run on the phone, $name', (tester) async {
      final phone = await startPhone(
        tester,
        _fake(),
        ratio: 3,
        brightness: brightness,
      );
      phone.opening.value = assistantChatId;
      await tester.pumpAndSettle();
      await render(
        tester,
        find.byType(PhoneApp),
        'assistant_missed_run_phone_390_$name',
      );
      await endPhone(tester, phone);
    });
  }
}
