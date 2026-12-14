import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/last_night.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Today's column (ADR 0168): its Coming up and Last night cards.

const _today = AssistantPlace(AssistantPage.today);

/// Chat c and the assistant on, its schedules in every state.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

/// The window at [size] on Today.
Future<Daemon> _open(
  WidgetTester tester, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
  FakeDaemon? fake,
  bool settle = true,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  d
    ..select('c')
    ..go(_today);
  await tester.pumpWidget(NushiApp(daemon: d));
  if (settle) await tester.pumpAndSettle();
  return d;
}

/// [text] in Today's column.
Finder _inColumn(Finder text) =>
    find.descendant(of: find.byType(TodayColumn), matching: text);

/// The top of [text] in Today's column.
double _top(WidgetTester tester, String text) =>
    tester.getTopLeft(_inColumn(find.text(text))).dy;

void main() {
  setUpAll(loadFonts);

  testWidgets('Coming up: a missed run first with Run now, then what runs, '
      'then each next slot by when, off, and a file that doesn’t read', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(_inColumn(find.text('Coming up')), findsOne);
    expect(_inColumn(find.text('Missed 07:00: the Mac was asleep')), findsOne);
    expect(_inColumn(buttonLabeled('Run now')), findsOne);
    expect(_inColumn(find.text('Running 4 min')), findsOne);
    expect(_inColumn(find.text('Waiting for you')), findsOne);
    expect(_inColumn(find.text('Today 13:00')), findsOne);
    expect(_inColumn(find.text('Tonight 03:00')), findsOne);
    expect(_inColumn(find.text('Tomorrow 11:00')), findsNothing);
    expect(_inColumn(find.text("Can't read its file")), findsOne);
    final order = [
      'Seed order',
      'Morning prep',
      'Shed key',
      'Rain check',
      'Dream',
      'Friday wrap-up',
      'Garden log',
    ];
    for (final (i, name) in order.indexed.skip(1)) {
      expect(
        _top(tester, name),
        greaterThan(_top(tester, order[i - 1])),
        reason: '$name after ${order[i - 1]}',
      );
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Coming up: a long name wraps to two lines at the column’s '
      'least, then is cut with the whole in a tooltip', (tester) async {
    paneWidths.value = {todayColumn.name: todayColumn.min};
    const long =
        'Water the raised beds, the herb boxes by the shop door and the '
        'new apple trees along the back fence';
    final fake = _fake();
    final rain = fake.schedules.indexWhere((s) => s.file == 'rain-check.md');
    fake.schedules[rain] = fake.schedules[rain].deepCopy()..name = long;
    final d = await _open(tester, fake: fake);
    final name = _inColumn(find.text(long));
    final text = tester.widget<Text>(name);
    expect(text.maxLines, 2);
    expect(text.overflow, TextOverflow.ellipsis);
    // Two lines high, and the whole in its tooltip, as it's cut.
    final line = tester.getSize(_inColumn(find.text('Shed key'))).height;
    expect(tester.getSize(name).height, closeTo(line * 2, 1));
    expect(find.ancestor(of: name, matching: find.byTooltip(long)), findsOne);
    // A short one has no tooltip of its own.
    expect(
      find.ancestor(
        of: _inColumn(find.text('Shed key')),
        matching: find.byTooltip('Shed key'),
      ),
      findsNothing,
    );
    expect(_inColumn(find.text('Today 13:00')), findsOne);
    expect(tester.takeException(), isNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Coming up’s Run now runs the missed one', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    await tester.tap(_inColumn(buttonLabeled('Run now')));
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'seed-order.md');
    // Its effect: the run goes, and the missed line with it.
    expect(_inColumn(find.textContaining('Missed')), findsNothing);
    expect(_inColumn(find.text('Running')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a dream started with Dream now says Dreaming, in Coming up '
      'and Last night', (tester) async {
    final d = await _open(tester);
    await d.runScheduleNow('dream.md');
    await tester.pumpAndSettle();
    expect(_inColumn(find.text('Dreaming')), findsNWidgets(2));
    expect(_inColumn(find.text('Running')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Coming up: skeletons until listed, and none said', (
    tester,
  ) async {
    final fake = _fake();
    final listed = Completer<ListSchedulesResponse>();
    fake.on((i) => i is ListSchedulesRequest ? listed.future : null);
    final d = await _open(tester, fake: fake, settle: false);
    await tester.pump(Waits.loading * 2);
    expect(_inColumn(find.text('Coming up')), findsOne);
    expect(_inColumn(find.byType(Skeleton)), findsWidgets);
    listed.complete(ListSchedulesResponse());
    await tester.pumpAndSettle();
    expect(_inColumn(find.byType(Skeleton)), findsNothing);
    expect(_inColumn(find.text('No schedules')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Last night: the last dream’s time and its report', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(_inColumn(find.text('Last night')), findsOne);
    expect(_inColumn(find.text('The dream ran at 05:59.')), findsOne);
    expect(
      _inColumn(
        find.text('Tidied memory/garden.md and moved two old items to done.'),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Last night: the dream off, or its file gone, tidies nothing', (
    tester,
  ) async {
    final fake = _fake();
    fake.schedules.first.on = false;
    final d = await _open(tester, fake: fake);
    expect(_inColumn(find.text(notTidied)), findsOne);
    expect(_inColumn(find.textContaining('The dream ran')), findsNothing);
    // Off, it turns on from here.
    await tester.tap(_inColumn(buttonLabeled('Turn on')));
    await tester.pumpAndSettle();
    final asked = fake.schedulesSetOn.single;
    expect((asked.file, asked.on), ('dream.md', true));
    expect(_inColumn(find.text('The dream ran at 05:59.')), findsOne);
    // Gone: nothing to turn on.
    fake
      ..schedules = fake.schedules.skip(1).toList()
      ..sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(_inColumn(find.text(notTidied)), findsOne);
    expect(_inColumn(buttonLabeled('Turn on')), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Last night: skeletons until listed', (tester) async {
    final fake = _fake();
    final listed = Completer<ListSchedulesResponse>();
    fake.on((i) => i is ListSchedulesRequest ? listed.future : null);
    final d = await _open(tester, fake: fake, settle: false);
    await tester.pump(Waits.loading * 2);
    final card = find.ancestor(
      of: _inColumn(find.text('Last night')),
      matching: find.byType(PanelWidget),
    );
    expect(
      find.descendant(of: card, matching: find.byType(Skeleton)),
      findsWidgets,
    );
    listed.complete(ListSchedulesResponse(schedules: fake.schedules));
    await tester.pumpAndSettle();
    expect(_inColumn(find.text('The dream ran at 05:59.')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  group('Last night’s words', () {
    final now = DateTime(2026, 10, 29, 9);
    ScheduleRow dream({
      bool on = true,
      String problem = '',
      ScheduleRunRow? last,
      ScheduleRunRow? running,
    }) => ScheduleRow(
      file: 'dream.md',
      name: 'Dream',
      dream: true,
      on: on,
      problem: problem,
      last: last,
      running: running,
    );
    ScheduleRunRow run(
      DateTime started, {
      ScheduleOutcome outcome = ScheduleOutcome.done,
      String note = '',
      bool ended = true,
    }) => ScheduleRunRow(
      id: 'r',
      file: 'dream.md',
      name: 'Dream',
      due: started,
      started: started,
      ended: ended ? started.add(const Duration(minutes: 4)) : null,
      outcome: outcome,
      note: note,
    );
    String? words(ScheduleRow row) => lastNightWords([row], now)?.words;
    ScheduleTone? tone(ScheduleRow row) => lastNightWords([row], now)?.tone;
    final tonight = DateTime(2026, 10, 29, 3, 4);

    test('done, at its time; days ago, on its day', () {
      expect(words(dream(last: run(tonight))), 'The dream ran at 03:04.');
      expect(
        words(dream(last: run(DateTime(2026, 10, 26, 3)))),
        'The dream ran on Mon 03:00.',
      );
    });

    test('nothing to dream', () {
      expect(
        words(dream(last: run(tonight, outcome: ScheduleOutcome.nothing))),
        'The dream ran at 03:04: nothing to dream.',
      );
    });

    test('failed, with its error, in the error’s ink', () {
      final row = dream(
        last: run(
          tonight,
          outcome: ScheduleOutcome.failed,
          note: 'the agent quit',
        ),
      );
      expect(words(row), 'Failed: the agent quit');
      expect(tone(row), ScheduleTone.crashed);
    });

    test('going now: dreaming, or stalled', () {
      final going = run(
        now.subtract(const Duration(minutes: 6)),
        outcome: ScheduleOutcome.running,
        ended: false,
      );
      expect(words(dream(running: going)), 'Dreaming 6 min');
      final stalled = run(
        now.subtract(const Duration(minutes: 30)),
        outcome: ScheduleOutcome.stalled,
        ended: false,
      );
      expect(words(dream(running: stalled)), 'Stalled');
      expect(tone(dream(running: stalled)), ScheduleTone.needs);
    });

    test('off, gone or broken: memory is not tidied', () {
      expect(words(dream(on: false, last: run(tonight))), notTidied);
      expect(words(dream(problem: "Can't read it")), notTidied);
      expect(lastNightWords(const [], now)?.words, notTidied);
    });

    test('never ran: nothing to say', () {
      expect(lastNightWords([dream()], now), isNull);
    });
  });

  for (final b in Brightness.values) {
    testWidgets('the column, ${b.name}', (tester) async {
      final d = await _open(tester, brightness: b);
      await expectLater(
        find.byType(TodayColumn),
        matchesGoldenFile('goldens/assistant_today_column_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  group('renders', () {
    for (final b in renderThemes) {
      renderTest('Today’s cards with the dream off, ${b.name}', (tester) async {
        sidebarHidden.value = true;
        final fake = _fake();
        fake.schedules.first.on = false;
        final d = await _open(tester, fake: fake, brightness: b);
        await render(
          tester,
          find.byType(TodayColumn),
          'assistant_today_cards_dream_off_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }

    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        for (final hidden in [false, true]) {
          final w = width.toInt();
          final side = hidden ? 'hidden' : 'sidebar';
          renderTest('Today’s cards, $w wide, sidebar $side, ${b.name}', (
            tester,
          ) async {
            sidebarHidden.value = hidden;
            final d = await _open(
              tester,
              size: Size(width, 900),
              brightness: b,
            );
            await render(
              tester,
              find.byType(NushiApp),
              'assistant_today_cards_${w}_${side}_${b.name}',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
      }
    }
  });
}
