import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart' show capital;
import 'package:nushi/theme/theme.dart';

// What the Schedules page and Today's cards say of a schedule (ADR 0168),
// in one place, so a row and its card never word one run two ways.

/// The ink a schedule's words take: a state to see in `needs` (missed,
/// waiting on the user), a failure in `crashed`, small print muted.
enum ScheduleTone {
  plain,
  muted,
  needs,
  crashed;

  /// The tone's ink in [t].
  Color ink(Tokens t) => switch (this) {
    plain => t.text,
    muted => t.textMuted,
    needs => t.needs,
    crashed => t.crashed,
  };
}

/// Words and the ink they take.
typedef ScheduleSaid = ({String words, ScheduleTone tone});

/// The days' short names, Monday first, as `DateTime.weekday` counts.
const _days = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

/// [at]'s time of day: "08:47".
String clockWords(DateTime at) => '${two(at.hour)}:${two(at.minute)}';

/// The days from [now]'s to [at]'s, by the calendar: a day across a
/// clock change is still one.
int _daysBetween(DateTime now, DateTime at) =>
    (DateTime(
              at.year,
              at.month,
              at.day,
            ).difference(DateTime(now.year, now.month, now.day)).inHours /
            24)
        .round();

/// [at]'s date, short: "Fri 4 Dec", with the year when it isn't [now]'s.
String _date(DateTime at, DateTime now) {
  final d =
      '${_days[at.weekday - 1]} ${at.day} '
      '${months[at.month - 1].substring(0, 3)}';
  return at.year == now.year ? d : '$d ${at.year}';
}

/// A moment with its date and time: "Fri 11 Dec 16:12", with the year
/// when it isn't [now]'s.
String dateTimeWords(DateTime at, [DateTime? now]) =>
    '${_date(at, now ?? clock())} ${clockWords(at)}';

/// When a run was, as its row says it: the day's short name and the time
/// within the last week ("Mon 08:47"), the date before it ("Fri 4 Dec").
String pastWords(DateTime at, [DateTime? now]) {
  final n = now ?? clock();
  final days = _daysBetween(at, n);
  return days >= 0 && days < 7
      ? '${_days[at.weekday - 1]} ${clockWords(at)}'
      : _date(at, n);
}

/// A slot that passed, with its time always: "09:00" today, "Mon 09:00"
/// this week, "Fri 4 Dec 09:00" before.
String _slotPast(DateTime at, DateTime now) {
  final days = _daysBetween(at, now);
  return switch (days) {
    0 => clockWords(at),
    _ when days > 0 && days < 7 => '${_days[at.weekday - 1]} ${clockWords(at)}',
    _ => '${_date(at, now)} ${clockWords(at)}',
  };
}

/// When a slot to come is, with its window's [end] for "sometime":
/// "Tonight 03:00" (today from 18:00, or tomorrow before 06:00), "Today
/// 16:00", "Tomorrow 08:00", "Tue 08:00 to 10:00" this week, "Tue 8 Dec
/// 08:00" later.
String slotWords(DateTime at, {DateTime? end, DateTime? now}) {
  final n = now ?? clock();
  final days = _daysBetween(n, at);
  final day = switch (days) {
    0 when at.hour >= 18 => 'Tonight',
    1 when at.hour < 6 => 'Tonight',
    0 => 'Today',
    1 => 'Tomorrow',
    _ when days > 1 && days < 7 => _days[at.weekday - 1],
    _ => _date(at, n),
  };
  final to = end == null ? '' : ' to ${clockWords(end)}';
  return '$day ${clockWords(at)}$to';
}

/// [base] and the run's [note] after a colon, when it has one.
String _with(String base, String note) => note.isEmpty ? base : '$base: $note';

/// What a run going now says: "Waiting for you" while it waits on the
/// user, "Stalled" with no sign of life, "Queued" before its turn starts,
/// else "Running 4 min", or "Consolidating 4 min" for the [dream]'s run.
ScheduleSaid runningWords(
  ScheduleRunRow run, {
  DateTime? now,
  bool dream = false,
}) {
  final started = run.started;
  final minutes = started == null
      ? 0
      : (now ?? clock()).difference(started).inMinutes;
  final doing = dream ? 'Consolidating' : 'Running';
  return switch (run.outcome) {
    ScheduleOutcome.waiting => (
      words: 'Waiting for you',
      tone: ScheduleTone.needs,
    ),
    ScheduleOutcome.stalled => (words: 'Stalled', tone: ScheduleTone.needs),
    _ when started == null => (words: 'Queued', tone: ScheduleTone.plain),
    _ when minutes < 1 => (words: doing, tone: ScheduleTone.plain),
    _ => (words: '$doing $minutes min', tone: ScheduleTone.plain),
  };
}

/// Whether [row]'s latest run is a missed slot and nothing runs now: its
/// row and Today's Coming up offer Run now beside it.
bool missedNow(ScheduleRow row) =>
    row.running == null && row.last?.outcome == ScheduleOutcome.missed;

/// What a missed run says: "Missed 09:00: the Mac was asleep".
String missedWords(ScheduleRunRow run, [DateTime? now]) =>
    _slotWith('Missed', run, now);

/// What a skipped run says: "Skipped 09:00: already ran at 07:12" (a
/// once a day schedule that ran earlier that day), "Skipped Mon 09:00:
/// the previous run was still going".
String skippedWords(ScheduleRunRow run, [DateTime? now]) =>
    _slotWith('Skipped', run, now);

/// [what], the slot [run] was for, and its note: "Missed 09:00: why".
String _slotWith(String what, ScheduleRunRow run, DateTime? now) {
  final due = run.due ?? run.ended;
  final at = due == null ? '' : ' ${_slotPast(due, now ?? clock())}';
  return _with('$what$at', run.note);
}

/// A slot of [row] skipped today and why, for Today's Coming up: its
/// latest run is a slot skipped today, for any reason, and nothing runs
/// now ("Skipped 09:00: already ran at 07:12", "Skipped 09:00: the
/// previous run was still going"). Null otherwise.
String? skippedTodayWords(ScheduleRow row, [DateTime? now]) {
  final last = row.last;
  final due = last?.due;
  if (row.running != null ||
      last == null ||
      due == null ||
      last.outcome != ScheduleOutcome.skipped) {
    return null;
  }
  final n = now ?? clock();
  return _daysBetween(due, n) == 0 ? skippedWords(last, n) : null;
}

/// The Last run cell of [row]: the run going now, else how its last run
/// ended and when ("Mon 08:47", "Fri 4 Dec, stayed quiet", "Missed 09:00:
/// the Mac was asleep").
ScheduleSaid lastRunWords(ScheduleRow row, [DateTime? now]) {
  final n = now ?? clock();
  if (row.running case final run?) {
    return runningWords(run, now: n, dream: row.dream);
  }
  final last = row.last;
  if (last == null) return (words: 'Not run yet', tone: ScheduleTone.muted);
  final at = last.started ?? last.due ?? last.ended;
  final when = at == null ? '' : pastWords(at, n);
  String after(String what) => when.isEmpty ? capital(what) : '$when, $what';
  return switch (last.outcome) {
    ScheduleOutcome.missed => (
      words: missedWords(last, n),
      tone: ScheduleTone.needs,
    ),
    ScheduleOutcome.quiet => (
      words: after('stayed quiet'),
      tone: ScheduleTone.plain,
    ),
    ScheduleOutcome.nothing => (
      words: after('nothing to consolidate'),
      tone: ScheduleTone.plain,
    ),
    ScheduleOutcome.skipped => (
      words: skippedWords(last, n),
      tone: ScheduleTone.muted,
    ),
    ScheduleOutcome.refused => (
      words: _with(after('not run'), last.note),
      tone: ScheduleTone.needs,
    ),
    ScheduleOutcome.interrupted => (
      words: _with(after('interrupted'), last.note),
      tone: ScheduleTone.needs,
    ),
    ScheduleOutcome.failed => (
      words: _with(after('failed'), last.note),
      tone: ScheduleTone.crashed,
    ),
    _ => (words: when, tone: ScheduleTone.plain),
  };
}

/// The Next run cell of [row]: "Off" while off, "None" with no slot to
/// come (a once that passed, a file that doesn't read), else its slot.
ScheduleSaid nextRunWords(ScheduleRow row, [DateTime? now]) {
  final next = row.next;
  if (row.problem.isNotEmpty || (row.on && next == null)) {
    return (words: 'None', tone: ScheduleTone.muted);
  }
  if (!row.on || next == null) return (words: 'Off', tone: ScheduleTone.muted);
  return (
    words: slotWords(next, end: row.nextEnd, now: now),
    tone: ScheduleTone.plain,
  );
}

/// The When cell of [row]: its when in words, or why its file doesn't
/// read in the error's ink.
ScheduleSaid whenWords(ScheduleRow row) => row.problem.isNotEmpty
    ? (words: row.problem, tone: ScheduleTone.crashed)
    : (
        words: row.words.isEmpty ? row.when : row.words,
        tone: ScheduleTone.plain,
      );

/// The line under a When that runs late or once a day: a slot it missed
/// runs once at the first chance, a slot on a day it ran is skipped
/// ("Once a day, runs late if missed"). The dream runs late anyway and
/// keeps its own rules, so it says nothing.
String? whenNote(ScheduleRow row) {
  if (row.dream || row.problem.isNotEmpty) return null;
  return switch ((row.onceADay, row.late)) {
    (true, true) => 'Once a day, runs late if missed',
    (true, false) => 'Once a day',
    (false, true) => 'Runs late if missed',
    (false, false) => null,
  };
}
