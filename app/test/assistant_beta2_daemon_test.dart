import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's beta 2 calls as the app makes them (API 171): each one
// ends once what it changed shows, the dreams are listed only once a page
// asks and again as schedules change, and a daemon at 170 is asked none.

FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]))
      ..dreams = _twoDreams();

/// Two dream runs, the newer still in place: the next Undo's.
List<Dream> _twoDreams() => [
  Dream(
    run: 'run-2',
    commit: 'c2',
    before: 'c1',
    started: msAgo(const Duration(hours: 6)),
    ended: msAgo(const Duration(hours: 6) - const Duration(minutes: 3)),
    days: ['2026-12-12', '2026-12-13'],
    files: [
      DreamFile(
        path: 'MEMORY.md',
        added: ['Ben is on call from 14 to 18 December.'],
        removed: ['Ben is on call next week.'],
      ),
    ],
    added: 1,
    removed: 1,
    trackedBefore: 40,
  ),
  Dream(run: 'run-1', commit: 'c1', before: 'c0', added: 2, trackedBefore: 38),
];

/// Lets the app's calls and the events they bring settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 5; i++) {
    await tester.pump();
  }
}

/// The calls of [type] [fake] was asked.
int _asked<T>(FakeDaemon fake) => fake.calls.whereType<T>().length;

void main() {
  testWidgets('a daemon at 170: the assistant, but none of beta 2', (
    tester,
  ) async {
    final fake = _fake()
      ..beforeBeta2()
      ..offers(on: false);
    final d = await fake.connect(tester);
    expect(d.hasAssistant, isTrue);
    expect(d.hasAssistantBeta2, isFalse);
    expect(d.assistant.value!.on, isTrue);
    expect(d.assistant.value!.dreamSteps, isEmpty);
    d.askDreams();
    await d.fetchDreams();
    expect(d.dreams.value, isNull);
    const edit = ScheduleEdit(file: 'rain-check.md', name: 'Rain check');
    for (final call in <Future<Object?> Function()>[
      () => d.setAssistantAgent('codex'),
      () => d.setAssistantOffers(on: true),
      () => d.undoDream('run-2'),
      () => d.restoreAssistantFile(RestoreWhat.dream, 'run-2'),
      () => d.saveSchedule(edit, checkOnly: true),
      () => d.deleteSchedule('rain-check.md'),
      () => d.stopScheduleRun('morning-prep.md'),
    ]) {
      await expectLater(
        call(),
        throwsA(
          isA<ConnectException>()
              .having((e) => e.code, 'code', Code.unimplemented)
              .having((e) => e.message, 'message', assistantBeta2Why),
        ),
      );
    }
    expect(_asked<ListDreamsRequest>(fake), 0);
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('offers and dream steps come with the assistant', (tester) async {
    final fake = _fake()
      ..offers(
        on: false,
        problem: "Can't read options.json: a comma is missing",
      );
    final d = await fake.connect(tester);
    final a = d.assistant.value!;
    expect(a.offersOff, isTrue);
    expect(a.offersProblem, startsWith("Can't read options.json"));
    expect(a.dreamSteps, fake.dreamSteps);
    // Its event carries no steps: the last ones stay.
    fake
      ..assistant.offersProblem = ''
      ..sendAssistant();
    await _settle(tester);
    expect(d.assistant.value!.offersProblem, isEmpty);
    expect(d.assistant.value!.dreamSteps, fake.dreamSteps);
    await closeView(tester, d);
  });

  testWidgets('the agent switch and offers end once the assistant shows', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    final gets = _asked<GetAssistantRequest>(fake);
    final switched = await d.setAssistantAgent('codex');
    expect(fake.beta2Calls.single, SetAssistantAgentRequest(agent: 'codex'));
    expect(switched.agent, 'codex');
    expect(d.assistant.value!.agent, 'codex');
    // Asked again for the new agent's instructions.
    expect(_asked<GetAssistantRequest>(fake), gets + 1);
    final off = await d.setAssistantOffers(on: false);
    expect(fake.beta2Calls.last, SetAssistantOffersRequest(on: false));
    expect(off.offersOff, isTrue);
    expect(d.assistant.value!.offersOff, isTrue);
    await d.setAssistantOffers(on: true);
    expect(d.assistant.value!.offersOff, isFalse);
    await closeView(tester, d);
  });

  testWidgets('dreams: listed once asked, again as schedules change', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    expect(d.dreams.value, isNull);
    // Not asked: a schedules event lists none.
    fake.sendSchedulesChanged();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 0);
    fake.nextDream = 'run-2';
    d.askDreams();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 1);
    final dreams = d.dreams.value!;
    expect(dreams.next, 'run-2');
    expect(dreams.list.map((r) => r.run), ['run-2', 'run-1']);
    final last = dreams.last!;
    expect(last.days, ['2026-12-12', '2026-12-13']);
    expect(last.files.single.path, 'MEMORY.md');
    expect(last.files.single.removed, ['Ben is on call next week.']);
    expect((last.added, last.removed, last.trackedBefore), (1, 1, 40));
    expect(last.undone, isNull);
    expect(last.started, isNotNull);
    // Asked again: listed already, nothing more asked.
    d.askDreams();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 1);
    fake
      ..dreams = _twoDreams().sublist(1)
      ..sendSchedulesChanged();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 2);
    expect(d.dreams.value!.list.map((r) => r.run), ['run-1']);
    await closeView(tester, d);
  });

  testWidgets('dreams: another schedule’s run lists none, the dream’s does', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d.askDreams();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 1);
    void ran(String file) {
      final at = fake.schedules.indexWhere((s) => s.file == file);
      final s = fake.schedules[at].deepCopy();
      s.last.ended = Int64(s.last.ended.toInt() + 60000);
      fake
        ..schedules[at] = s
        ..sendSchedulesChanged();
    }

    // Rain check ran: its row changed, dream.md's didn't.
    ran('rain-check.md');
    await _settle(tester);
    expect(_asked<ListSchedulesRequest>(fake), greaterThan(1));
    expect(_asked<ListDreamsRequest>(fake), 1);
    // The dream ended.
    ran('dream.md');
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), 2);
    await closeView(tester, d);
  });

  testWidgets('Undo and Restore end once the dreams show them', (tester) async {
    final fake = _fake()..nextDream = 'run-2';
    final d = await fake.connect(tester);
    d.askDreams();
    await _settle(tester);
    final undone = await d.undoDream('run-2');
    expect(fake.beta2Calls.single, UndoDreamRequest(run: 'run-2'));
    expect(undone.run, 'run-2');
    expect(undone.undone, fixtureNow);
    expect(d.dreams.value!.last!.undone, fixtureNow);
    expect(d.dreams.value!.next, 'run-1');
    final schedules = _asked<ListSchedulesRequest>(fake);
    await d.restoreAssistantFile(RestoreWhat.chat, 'run-2');
    expect(
      fake.beta2Calls.last,
      RestoreAssistantFileRequest(what: 'chat', run: 'run-2'),
    );
    expect(_asked<ListSchedulesRequest>(fake), greaterThan(schedules));
    await d.restoreAssistantFile(RestoreWhat.dream, 'run-2');
    expect(
      fake.beta2Calls.last,
      RestoreAssistantFileRequest(what: 'dream', run: 'run-2'),
    );
    await closeView(tester, d);
  });

  testWidgets('the sheet: a check writes nothing; Save, Delete, Stop show', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    ScheduleRow? row(String file) =>
        d.schedules.value.where((s) => s.file == file).firstOrNull;
    const edit = ScheduleEdit(
      file: 'rain-check.md',
      name: 'Rain gauge',
      when: 'daily 07:00',
      task: 'Check the rain gauge log.',
      on: true,
      late: true,
    );
    final lists = _asked<ListSchedulesRequest>(fake);
    final checked = await d.saveSchedule(edit, checkOnly: true);
    expect(fake.beta2Calls.single, edit.request(checkOnly: true));
    expect((fake.beta2Calls.single as SaveScheduleRequest).checkOnly, isTrue);
    expect(checked.name, 'Rain gauge');
    expect(row('rain-check.md')!.name, isNot('Rain gauge'));
    expect(_asked<ListSchedulesRequest>(fake), lists);
    final saved = await d.saveSchedule(edit);
    expect(
      fake.beta2Calls.last,
      SaveScheduleRequest(
        file: 'rain-check.md',
        name: 'Rain gauge',
        when: 'daily 07:00',
        task: 'Check the rain gauge log.',
        on: true,
        late: true,
        // Always sent, so the daemon never keeps a line the sheet unset.
        onceADay: false,
      ),
    );
    expect(saved.when, 'daily 07:00');
    expect(row('rain-check.md')!.name, 'Rain gauge');
    await d.deleteSchedule('rain-check.md');
    expect(fake.beta2Calls.last, DeleteScheduleRequest(file: 'rain-check.md'));
    expect(row('rain-check.md'), isNull);
    expect(row('morning-prep.md')!.running, isNotNull);
    await d.stopScheduleRun('morning-prep.md');
    expect(
      fake.beta2Calls.last,
      StopScheduleRunRequest(file: 'morning-prep.md'),
    );
    expect(row('morning-prep.md')!.running, isNull);
    expect(row('morning-prep.md')!.last!.outcome, ScheduleOutcome.interrupted);
    await closeView(tester, d);
  });

  testWidgets('turned off: the dreams go, and a page asks again', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d.askDreams();
    await _settle(tester);
    expect(d.dreams.value, isNotNull);
    fake
      ..assistantOff()
      ..sendAssistant();
    await _settle(tester);
    expect(d.dreams.value, isNull);
    expect(d.dreamsAsked, isFalse);
    // On again: nothing listed until a page asks.
    final asked = _asked<ListDreamsRequest>(fake);
    fake
      ..assistantOn()
      ..sendAssistant()
      ..sendSchedulesChanged();
    await _settle(tester);
    expect(_asked<ListDreamsRequest>(fake), asked);
    await closeView(tester, d);
  });

  testWidgets('a daemon restarted: the dreams are listed again', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d.askDreams();
    await _settle(tester);
    fake.dreams.first.undone = Int64(fixtureNow.millisecondsSinceEpoch);
    await fake.restart(tester);
    await _settle(tester);
    expect(d.dreams.value!.last!.undone, fixtureNow);
    await closeView(tester, d);
  });

  testWidgets('a daemon restarted: the schedules are listed again', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    ScheduleRow? row(String file) =>
        d.schedules.value.where((r) => r.file == file).firstOrNull;
    expect(row('morning-prep.md')!.running, isNotNull);
    // Down, its run was marked interrupted and a schedule was deleted.
    final prep = fake.schedules.indexWhere((s) => s.file == 'morning-prep.md');
    fake.schedules[prep] = fake.schedules[prep].deepCopy()..clearRunning();
    fake.schedules.removeWhere((s) => s.file == 'rain-check.md');
    await fake.restart(tester);
    await _settle(tester);
    expect(row('morning-prep.md')!.running, isNull);
    expect(row('rain-check.md'), isNull);
    await closeView(tester, d);
  });
}
