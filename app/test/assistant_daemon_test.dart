import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's state and schedules as the app takes them from the
// daemon (ADR 0168): asked as the events subscription starts, kept by
// its two events, and never asked of a daemon without the calls.

FakeDaemon _fake() => FakeDaemon([chat('c', 'claude', 'Prune the roses')]);

/// Lets the app's calls and the events they bring settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 5; i++) {
    await tester.pump();
  }
}

/// The assistant's calls [fake] was asked.
List<Object> _assistantCalls(FakeDaemon fake) => [
  for (final c in fake.calls)
    if (c is GetAssistantRequest ||
        c is SetAssistantRequest ||
        c is ListSchedulesRequest ||
        c is SetScheduleOnRequest ||
        c is RunScheduleNowRequest)
      c,
];

void main() {
  testWidgets('never turned on: off, with no schedules asked for', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    expect(d.hasAssistant, isTrue);
    expect(d.assistant.value, const AssistantState());
    expect(d.schedules.value, isEmpty);
    expect(d.schedulesListed.value, isFalse);
    expect(fake.calls.whereType<ListSchedulesRequest>(), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('on: its agent, home, instructions and schedules', (
    tester,
  ) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    final a = d.assistant.value!;
    expect(a.on, isTrue);
    expect(a.chatId, assistantChatId);
    expect(a.agent, 'claude');
    expect(a.home, assistantHome);
    expect(a.instructions, fake.instructions);
    final rows = d.schedules.value;
    expect(d.schedulesListed.value, isTrue);
    expect(rows.map((s) => s.file), [
      'dream.md',
      'friday-wrap-up.md',
      'garden-log.md',
      'morning-prep.md',
      'rain-check.md',
      'seed-order.md',
      'shed-key.md',
    ]);
    final byFile = {for (final s in rows) s.file: s};
    expect(byFile['dream.md']!.dream, isTrue);
    expect(byFile['dream.md']!.last!.report, startsWith('Consolidated'));
    expect(byFile['friday-wrap-up.md']!.on, isFalse);
    expect(byFile['friday-wrap-up.md']!.next, isNull);
    expect(byFile['garden-log.md']!.problem, contains("'5am'"));
    expect(
      byFile['morning-prep.md']!.running!.outcome,
      ScheduleOutcome.running,
    );
    expect(byFile['morning-prep.md']!.running!.ended, isNull);
    expect(byFile['morning-prep.md']!.nextEnd, isNotNull);
    expect(byFile['rain-check.md']!.last!.outcome, ScheduleOutcome.quiet);
    expect(byFile['seed-order.md']!.last!.outcome, ScheduleOutcome.missed);
    expect(byFile['seed-order.md']!.last!.started, isNull);
    expect(byFile['shed-key.md']!.running!.outcome, ScheduleOutcome.waiting);
    expect(byFile['rain-check.md']!.late, isTrue);
    await closeView(tester, d);
  });

  testWidgets('a daemon at API 169: no assistant, and nothing asked', (
    tester,
  ) async {
    final fake = withAssistant(_fake())..api = assistantApi - 1;
    final d = await fake.connect(tester);
    expect(d.daemonApi, assistantApi - 1);
    expect(d.hasAssistant, isFalse);
    expect(d.assistant.value, isNull);
    expect(d.schedules.value, isEmpty);
    await d.fetchAssistant();
    await d.fetchSchedules();
    expect(_assistantCalls(fake), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('its event: turned off, the schedules go; on, they come', (
    tester,
  ) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    expect(d.schedules.value, hasLength(7));
    fake
      ..assistantOff()
      ..sendAssistant();
    await _settle(tester);
    expect(d.assistant.value!.on, isFalse);
    // Kept: the event carries none.
    expect(d.assistant.value!.instructions, fake.instructions);
    expect(d.schedules.value, isEmpty);
    expect(d.schedulesListed.value, isFalse);
    fake
      ..assistantOn()
      ..sendAssistant();
    await _settle(tester);
    expect(d.assistant.value!.on, isTrue);
    expect(d.schedules.value, hasLength(7));
    expect(d.schedulesListed.value, isTrue);
    await closeView(tester, d);
  });

  testWidgets('the schedules event lists them again', (tester) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    final asked = fake.calls.whereType<ListSchedulesRequest>().length;
    fake
      ..schedules = schedulesInEveryState().sublist(0, 2)
      ..sendSchedulesChanged();
    await _settle(tester);
    expect(fake.calls.whereType<ListSchedulesRequest>(), hasLength(asked + 1));
    expect(d.schedules.value.map((s) => s.file), [
      'dream.md',
      'friday-wrap-up.md',
    ]);
    await closeView(tester, d);
  });

  testWidgets('Turn on: on, with its instructions and schedules', (
    tester,
  ) async {
    final fake = _fake()..schedules = schedulesInEveryState();
    final d = await fake.connect(tester);
    final now = await d.setAssistant(on: true, about: 'I keep a garden.');
    expect(fake.assistantSets.single.about, 'I keep a garden.');
    expect(fake.assistantSets.single.agent, '');
    expect(now.on, isTrue);
    expect(now.instructions, fake.instructions);
    expect(d.assistant.value, now);
    await _settle(tester);
    expect(d.schedules.value, hasLength(7));
    await closeView(tester, d);
  });

  testWidgets('Turn on that fails: off, with its problem', (tester) async {
    final fake = _fake()
      ..turnOnProblem = 'Nushi needs git to keep the assistant’s history.';
    final d = await fake.connect(tester);
    final now = await d.setAssistant(on: true, agent: 'claude');
    expect(now.on, isFalse);
    expect(now.problem, fake.turnOnProblem);
    expect(d.assistant.value!.problem, fake.turnOnProblem);
    expect(fake.calls.whereType<ListSchedulesRequest>(), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('Turn off: off, its schedules gone', (tester) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    final now = await d.setAssistant(on: false);
    expect(now.on, isFalse);
    expect(d.schedules.value, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('a schedule turned off, and run now: each shows as it ends', (
    tester,
  ) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    await d.setScheduleOn('rain-check.md', on: false);
    expect(fake.schedulesSetOn.single.file, 'rain-check.md');
    expect(fake.schedulesSetOn.single.on, isFalse);
    ScheduleRow row(String file) =>
        d.schedules.value.firstWhere((s) => s.file == file);
    expect(row('rain-check.md').on, isFalse);
    await d.runScheduleNow('seed-order.md');
    expect(fake.runsNow.single.file, 'seed-order.md');
    expect(row('seed-order.md').running, isNotNull);
    await closeView(tester, d);
  });

  testWidgets('a daemon restarted into an older one: no assistant', (
    tester,
  ) async {
    final fake = withAssistant(_fake());
    final d = await fake.connect(tester);
    expect(d.assistant.value!.on, isTrue);
    fake.api = assistantApi - 1;
    await fake.restart(tester);
    await _settle(tester);
    expect(d.assistant.value, isNull);
    expect(d.schedules.value, isEmpty);
    await closeView(tester, d);
  });
}
