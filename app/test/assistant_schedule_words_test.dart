import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_words.dart';

// What a schedule's row and Today's Coming up say of a skipped run and of
// a schedule that runs once a day (ADR 0168's amendment of 2026-12-16).

void main() {
  final now = DateTime(2026, 10, 29, 12);

  /// A skipped run of shed-key.md for the slot at [due].
  ScheduleRunRow skipped(DateTime due, String note) => ScheduleRunRow(
    id: 'r1',
    file: 'shed-key.md',
    name: 'Shed key',
    due: due,
    ended: due,
    outcome: ScheduleOutcome.skipped,
    note: note,
  );

  test('a skipped run says its slot and why, as a missed one does', () {
    final today = skipped(DateTime(2026, 10, 29, 11), 'already ran at 07:12');
    expect(skippedWords(today, now), 'Skipped 11:00: already ran at 07:12');
    final row = ScheduleRow(file: 'shed-key.md', on: true, last: today);
    expect(lastRunWords(row, now), (
      words: 'Skipped 11:00: already ran at 07:12',
      tone: ScheduleTone.muted,
    ));
    final earlier = skipped(
      DateTime(2026, 10, 26, 11),
      'the previous run was still going',
    );
    expect(
      skippedWords(earlier, now),
      'Skipped Mon 11:00: the previous run was still going',
    );
  });

  test('Coming up explains a slot skipped today, and only today’s', () {
    final today = skipped(DateTime(2026, 10, 29, 11), 'already ran at 07:12');
    final row = ScheduleRow(
      file: 'shed-key.md',
      on: true,
      onceADay: true,
      last: today,
      next: DateTime(2026, 10, 30, 11),
    );
    expect(skippedTodayWords(row, now), 'Skipped 11:00: already ran at 07:12');
    expect(nextRunWords(row, now).words, 'Tomorrow 11:00');
    final yesterday = ScheduleRow(
      file: 'shed-key.md',
      on: true,
      last: skipped(DateTime(2026, 10, 28, 11), 'already ran at 07:12'),
    );
    expect(skippedTodayWords(yesterday, now), isNull);
    final running = ScheduleRow(
      file: 'shed-key.md',
      on: true,
      last: today,
      running: const ScheduleRunRow(id: 'r2', file: 'shed-key.md', name: ''),
    );
    expect(skippedTodayWords(running, now), isNull);
    final done = ScheduleRow(
      file: 'shed-key.md',
      on: true,
      last: ScheduleRunRow(
        id: 'r3',
        file: 'shed-key.md',
        name: 'Shed key',
        due: DateTime(2026, 10, 29, 11),
        started: DateTime(2026, 10, 29, 11),
        ended: DateTime(2026, 10, 29, 11, 5),
        outcome: ScheduleOutcome.done,
      ),
    );
    expect(skippedTodayWords(done, now), isNull);
  });

  test('the line under When: once a day, late, both, or none', () {
    ScheduleRow row({
      bool once = false,
      bool late = false,
      bool dream = false,
      String problem = '',
    }) => ScheduleRow(
      file: 'shed-key.md',
      onceADay: once,
      late: late,
      dream: dream,
      problem: problem,
    );
    expect(whenNote(row(once: true)), 'Once a day');
    expect(whenNote(row(late: true)), 'Runs late if missed');
    expect(
      whenNote(row(once: true, late: true)),
      'Once a day, runs late if missed',
    );
    expect(whenNote(row()), isNull);
    expect(whenNote(row(once: true, late: true, dream: true)), isNull);
    expect(whenNote(row(once: true, problem: "Can't read it")), isNull);
  });
}
