import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/dream_seen.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/chats/phase_pill.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'assistant/u2_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The dream's one upfront sign (ADR 0168's amendment of 2026-12-15): a
// dot on the Memory tab for a dream that failed, stalled or warns, its
// tooltip saying why, gone once Memory's Last dream has shown it (the
// amendment of 2026-12-17); none for an ordinary run.

const _today = AssistantPlace(AssistantPage.today);
const _memory = AssistantPlace(AssistantPage.memory);

/// The assistant on with its schedules, its dream runs [runs], and the
/// dream's last run's [outcome] and [note].
FakeDaemon _fake({
  List<Dream>? runs,
  String outcome = 'done',
  String note = '',
}) {
  final fake = withAssistant(FakeDaemon([chat('c', 'claude', 'Prune roses')]))
    ..memoryHome()
    ..dreamsAre(runs ?? [lastNightRun(), nightBeforeRun()]);
  fake.schedules = [
    for (final s in fake.schedules)
      if (s.dream)
        s.deepCopy()
          ..last = (s.last.deepCopy()
            ..outcome = outcome
            ..note = note)
      else
        s,
  ];
  return fake;
}

Future<Daemon> _open(
  WidgetTester tester,
  FakeDaemon fake, {
  Place at = _today,
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d
    ..select('c')
    ..go(at);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// The dot in the assistant's header.
Finder get _dot => find.descendant(
  of: find.byType(AssistantHeader),
  matching: find.byType(TabDot),
);

/// The Memory tab, as the header's tabs draw it.
Finder get _memoryTab => find.descendant(
  of: find.byType(PlainTabs<AssistantPage>),
  matching: find.text('Memory'),
);

void main() {
  setUpAll(loadFonts);

  group('what wants a look', () {
    final when = DateTime(2026, 12, 15, 3);
    ScheduleRow row({
      ScheduleOutcome last = ScheduleOutcome.done,
      ScheduleOutcome? going,
      String note = '',
    }) => ScheduleRow(
      file: 'dream.md',
      name: 'Memory consolidation',
      dream: true,
      on: true,
      last: ScheduleRunRow(
        id: 'r1',
        file: 'dream.md',
        name: 'Memory consolidation',
        started: when,
        ended: when,
        outcome: last,
        note: note,
      ),
      running: going == null
          ? null
          : ScheduleRunRow(
              id: 'r2',
              file: 'dream.md',
              name: 'Memory consolidation',
              started: when,
              outcome: going,
            ),
    );
    DreamRow run({int removed = 1, bool newRules = false}) => DreamRow(
      run: 'dream-9',
      started: when,
      added: 2,
      removed: removed,
      trackedBefore: 40,
      newRules: newRules,
    );

    test('an ordinary run, new rules, or an interrupted one: none', () {
      expect(dreamFlag(row(), run()), isNull);
      expect(dreamFlag(row(), run(newRules: true)), isNull);
      expect(dreamFlag(row(last: ScheduleOutcome.interrupted), run()), isNull);
      expect(dreamFlag(row(last: ScheduleOutcome.nothing), null), isNull);
      expect(dreamFlag(null, null), isNull);
    });

    test('failed, with why, in the error tone', () {
      final f = dreamFlag(
        row(last: ScheduleOutcome.failed, note: 'the agent quit'),
        run(),
      );
      expect(f?.why, 'The last consolidation failed: the agent quit');
      expect(f?.tone, ScheduleTone.crashed);
      expect(f?.key, 'r1 failed');
    });

    test('failed, but running again: none until it ends', () {
      expect(
        dreamFlag(
          row(last: ScheduleOutcome.failed, going: ScheduleOutcome.running),
          run(),
        ),
        isNull,
      );
    });

    test('stalled now', () {
      final f = dreamFlag(row(going: ScheduleOutcome.stalled), run());
      expect(f?.tone, ScheduleTone.needs);
      expect(f?.key, 'r2 stalled');
    });

    test('a large removal: its warning', () {
      final f = dreamFlag(row(), run(removed: 20));
      expect(f?.why, 'The consolidation removed 20 of 40 lines.');
      expect(f?.tone, ScheduleTone.needs);
      expect(f?.key, 'dream dream-9');
    });
  });

  testWidgets('an ordinary run: no dot on any page', (tester) async {
    final d = await _open(tester, _fake());
    expect(_dot, findsNothing);
    d.go(const AssistantPlace(AssistantPage.schedules));
    await tester.pumpAndSettle();
    expect(_dot, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a large removal: the dot and why, kept while Memory shows a '
      'file, gone once Last dream shows, and not back after a relaunch', (
    tester,
  ) async {
    final fake = _fake(runs: [lastNightRun(removed: 20), nightBeforeRun()]);
    final d = await _open(tester, fake);
    expect(_dot, findsOne);
    final t = NushiTheme.of(tester.element(_dot)).t;
    expect(tester.widget<TabDot>(_dot).color, t.needs);
    expect(
      find.ancestor(
        of: _memoryTab,
        matching: find.byTooltip('The consolidation removed 20 of 44 lines.'),
      ),
      findsOne,
    );
    // The dot takes no room: the tabs stay where they were.
    final tab = tester.getRect(_memoryTab);
    d.go(_memory);
    await tester.pumpAndSettle();
    // Memory opens on MEMORY.md: the dream isn't seen yet.
    expect(_dot, findsOne);
    expect(dreamSeen.value, isEmpty);
    await pickLastDream(tester);
    expect(_dot, findsNothing);
    expect(tester.getRect(_memoryTab), tab);
    expect(dreamSeen.value, ['dream dream-3']);
    d.go(_today);
    await tester.pumpAndSettle();
    expect(_dot, findsNothing);
    await closeView(tester, d);
    // Seen is kept: a window made afresh shows none.
    final again = await _open(
      tester,
      _fake(runs: [lastNightRun(removed: 20), nightBeforeRun()]),
    );
    expect(_dot, findsNothing);
    await closeView(tester, again);
  }, variant: onMac);

  testWidgets('a failed run: the dot in the error ink, why in its tooltip; '
      'the next failure shows it again', (tester) async {
    final fake = _fake(outcome: 'failed', note: 'the agent quit');
    final d = await _open(tester, fake);
    expect(_dot, findsOne);
    final t = NushiTheme.of(tester.element(_dot)).t;
    expect(tester.widget<TabDot>(_dot).color, t.crashed);
    expect(
      find.ancestor(
        of: _memoryTab,
        matching: find.byTooltip(
          'The last consolidation failed: the agent quit',
        ),
      ),
      findsOne,
    );
    d.go(_memory);
    await tester.pumpAndSettle();
    await pickLastDream(tester);
    d.go(_today);
    await tester.pumpAndSettle();
    expect(_dot, findsNothing);
    // Another night's failure is news again.
    final dream = fake.schedules.firstWhere((s) => s.dream);
    fake
      ..schedules = [
        for (final s in fake.schedules)
          if (s == dream)
            s.deepCopy()..last = (s.last.deepCopy()..id = 'next')
          else
            s,
      ]
      ..sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(_dot, findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a run that fails while Last dream shows is seen there', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake, at: _memory);
    await pickLastDream(tester);
    final dream = fake.schedules.firstWhere((s) => s.dream);
    fake
      ..schedules = [
        for (final s in fake.schedules)
          if (s == dream)
            s.deepCopy()
              ..last = (s.last.deepCopy()
                ..id = 'later'
                ..outcome = 'failed')
          else
            s,
      ]
      ..sendSchedulesChanged();
    await tester.pumpAndSettle();
    d.go(_today);
    await tester.pumpAndSettle();
    expect(_dot, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a run that fails while Memory shows a file is not seen: the '
      'dot stays on the tab and on Last dream', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake, at: _memory);
    await pickLastDream(tester);
    await tester.tap(find.text('SOUL.md'));
    await tester.pumpAndSettle();
    final dream = fake.schedules.firstWhere((s) => s.dream);
    fake
      ..schedules = [
        for (final s in fake.schedules)
          if (s == dream)
            s.deepCopy()
              ..last = (s.last.deepCopy()
                ..id = 'later'
                ..outcome = 'failed')
          else
            s,
      ]
      ..sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(_dot, findsOne);
    expect(
      find.descendant(
        of: find.byType(MemoryFileList),
        matching: find.byType(TabDot),
      ),
      findsOne,
    );
    expect(dreamSeen.value, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a warning seen, then a failure seen, then a night with '
      'nothing to dream: the warning stays seen', (tester) async {
    final fake = _fake(runs: [lastNightRun(removed: 20), nightBeforeRun()]);
    final d = await _open(tester, fake);
    Future<void> lookAtMemory() async {
      d.go(_memory);
      await tester.pumpAndSettle();
      await pickLastDream(tester);
      d.go(_today);
      await tester.pumpAndSettle();
    }

    Future<void> lastRun(String id, String outcome) async {
      fake
        ..schedules = [
          for (final s in fake.schedules)
            if (s.dream)
              s.deepCopy()
                ..last = (s.last.deepCopy()
                  ..id = id
                  ..outcome = outcome
                  ..started = s.last.started + 3600000
                  ..ended = s.last.ended + 3600000)
            else
              s,
        ]
        ..sendSchedulesChanged();
      await tester.pumpAndSettle();
    }

    expect(_dot, findsOne);
    await lookAtMemory();
    expect(_dot, findsNothing);
    // The next night fails before it keeps a record.
    await lastRun('r2', 'failed');
    expect(_dot, findsOne);
    await lookAtMemory();
    expect(_dot, findsNothing);
    // The night after has nothing to dream: the large removal is the
    // newest flag again, and was seen.
    await lastRun('r3', 'nothing');
    expect(_dot, findsNothing);
    expect(dreamSeen.value, ['dream dream-3', 'r2 failed']);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('only the last few seen runs are kept', (tester) async {
    dreamSeen.value = [for (var i = 0; i < 8; i++) 'r$i failed'];
    final d = await _open(tester, _fake(outcome: 'failed'), at: _memory);
    await pickLastDream(tester);
    expect(dreamSeen.value, hasLength(SeesDreams.keptSeen));
    expect(dreamSeen.value.first, 'r1 failed');
    expect(dreamSeen.value.last, endsWith(' failed'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('720 with the sidebar hidden: the pages field, its dot clear '
      'of the caret', (tester) async {
    sidebarHidden.value = true;
    final d = await _open(
      tester,
      _fake(outcome: 'failed', note: 'the agent quit'),
      size: const Size(720, 900),
    );
    expect(find.byType(PlainTabs<AssistantPage>), findsNothing);
    expect(_dot, findsOne);
    final dot = tester.getRect(_dot);
    final caret = tester.getRect(
      find.descendant(
        of: find.byType(AssistantHeader),
        matching: find.byIcon(Icons.keyboard_arrow_down),
      ),
    );
    // keyboard_arrow_down's glyph starts about a third down its box.
    expect(dot.bottom, lessThanOrEqualTo(caret.top + caret.height / 3));
    await closeView(tester, d);
  }, variant: onMac);

  for (final hidden in [true, false]) {
    testWidgets('the tabs shown, sidebar hidden $hidden: Memory and its dot '
        'end before the pill', (tester) async {
      sidebarHidden.value = hidden;
      final d = await _open(
        tester,
        _fake(outcome: 'failed', note: 'the agent quit'),
        size: Size(hidden ? 840 : 920, 900),
      );
      expect(_memoryTab, findsOne);
      final pill = tester.getRect(
        find.descendant(
          of: find.byType(AssistantHeader),
          matching: find.byType(PhasePill),
        ),
      );
      expect(tester.getRect(_dot).right, lessThan(pill.left));
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('narrow: the dot on the pages field, why in its tooltip', (
    tester,
  ) async {
    final d = await _open(
      tester,
      _fake(outcome: 'failed', note: 'the agent quit'),
      size: const Size(720, 900),
    );
    expect(_dot, findsOne);
    expect(
      find.byTooltip('Pages. The last consolidation failed: the agent quit'),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  group('renders', () {
    for (final b in renderThemes) {
      renderTest('the pages field with the dot, ${b.name}', (tester) async {
        sidebarHidden.value = true;
        final d = await _open(
          tester,
          _fake(outcome: 'failed', note: 'the agent quit'),
          size: const Size(720, 900),
          brightness: b,
        );
        await render(
          tester,
          find.byType(AssistantHeader),
          'assistant_tabs_narrow_dot_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
      for (final (name, fake) in [
        ('plain', _fake),
        ('dot', () => _fake(outcome: 'failed', note: 'the agent quit')),
      ]) {
        renderTest('the tab strip, $name, ${b.name}', (tester) async {
          sidebarHidden.value = true;
          final d = await _open(tester, fake(), brightness: b);
          await render(
            tester,
            find.byType(AssistantHeader),
            'assistant_tabs_${name}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}
