import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/text/clock.dart';

// What the Memory page's dream card and its tab's dot say of a dream run
// ("consolidation" in every word the user reads, ADR 0168's note of
// 2026-12-21)
// (spec 7.6, 10.5; lean call 3), in one place, so the two never word one
// run two ways.

/// The days' short names, Monday first, as `DateTime.weekday` counts.
const _days = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

/// [at]'s date, short: "Mon 14 Dec", with the year when it isn't [now]'s.
String dreamDate(DateTime at, [DateTime? now]) {
  final d =
      '${_days[at.weekday - 1]} ${at.day} '
      '${months[at.month - 1].substring(0, 3)}';
  return at.year == (now ?? clock()).year ? d : '$d ${at.year}';
}

/// When [d] ran: its start, or its end for a record without one.
DateTime? dreamAt(DreamRow d) => d.started ?? d.ended;

/// When a dream ran, as the card's head says it: "Consolidated today at
/// 09:13", "Consolidated yesterday at 03:00", "Consolidated on Sat 12 Dec
/// at 03:00".
/// A run that caught up in the morning says so: never "last night".
String tidiedWords(DateTime at, [DateTime? now]) =>
    _dayAt('Consolidated', at, now);

/// The dream's last run when it ended without tidying (it failed, was
/// interrupted or stalled) and is no older than [last], the newest run
/// kept: then the card's head says that run, not a tidy. Null while one
/// runs.
ScheduleRunRow? untidiedRun(ScheduleRow? row, DreamRow? last) {
  final run = row?.last;
  if (row?.running != null || run == null) return null;
  final at = run.started ?? run.ended;
  final kept = last == null ? null : dreamAt(last);
  return switch (run.outcome) {
    ScheduleOutcome.failed ||
    ScheduleOutcome.interrupted ||
    ScheduleOutcome.stalled
        when at != null && (kept == null || !kept.isAfter(run.ended ?? at)) =>
      run,
    _ => null,
  };
}

/// When [run], which didn't tidy ([untidiedRun]), ran and how it ended:
/// "Failed today at 03:04", "Interrupted yesterday at 03:00".
String untidiedWords(ScheduleRunRow run, [DateTime? now]) => _dayAt(
  switch (run.outcome) {
    ScheduleOutcome.failed => 'Failed',
    ScheduleOutcome.stalled => 'Stalled',
    _ => 'Interrupted',
  },
  (run.started ?? run.ended)!,
  now,
);

/// "[what] today at 09:13", "… yesterday at 03:00", "… on Sat 12 Dec at
/// 03:00".
String _dayAt(String what, DateTime at, DateTime? now) {
  final n = now ?? clock();
  final days =
      (DateTime(
                n.year,
                n.month,
                n.day,
              ).difference(DateTime(at.year, at.month, at.day)).inHours /
              24)
          .round();
  final day = switch (days) {
    0 => 'today',
    1 => 'yesterday',
    _ => 'on ${dreamDate(at, n)}',
  };
  return '$what $day at ${clockWords(at)}';
}

/// [d]'s date and time: "Mon 14 Dec 03:04"; '' unknown.
String dreamWhen(DreamRow d) => switch (dreamAt(d)) {
  final at? => '${dreamDate(at)} ${clockWords(at)}',
  null => '',
};

/// [d]'s count of changed lines, `chat/` left out: "2 added, 1 removed",
/// "1 added", or "nothing changed".
String dreamCounts(DreamRow d) {
  final parts = [
    if (d.added > 0) '${d.added} added',
    if (d.removed > 0) '${d.removed} removed',
  ];
  return parts.isEmpty ? 'nothing changed' : parts.join(', ');
}

/// [s] with its first letter a capital.
String capitalFirst(String s) =>
    s.isEmpty ? s : s[0].toUpperCase() + s.substring(1);

/// The day files [d] took: "From chat, Fri 11 Dec", "From chat, Fri 11
/// Dec to Sat 12 Dec"; '' for none.
String dreamDays(DreamRow d) {
  final days = [for (final s in d.days) ?DateTime.tryParse(s)]..sort();
  return switch (days) {
    [] => '',
    [final one] => 'From chat, ${dreamDate(one)}',
    [final first, ..., final last] when first == last =>
      'From chat, ${dreamDate(first)}',
    [final first, ..., final last] =>
      'From chat, ${dreamDate(first)} to ${dreamDate(last)}',
  };
}

/// Whether [d] removed more than a quarter of the lines every tracked
/// file but `chat/` had before it (spec 7.6). Nothing is refused for it.
bool largeRemoval(DreamRow d) =>
    d.removed > 0 && d.removed * 4 > d.trackedBefore;

/// The large removal's line.
String largeRemovalWords(DreamRow d) =>
    'The consolidation removed ${d.removed} of ${d.trackedBefore} lines.';

/// The line for a dream that changed `chat/` beyond Nushi's own appends,
/// with Restore beside it.
const chatChangedWords =
    'The consolidation changed the conversation record in chat/.';

/// The line for the first dream after `dream.md`'s rules changed.
const newRulesWords = 'First consolidation with your new rules';

/// What a dream run warns of, each a line: a large removal and new rules
/// while it is in place, `chat/` changed whether or not (Undo leaves
/// `chat/` to Restore).
List<String> runWarnings(DreamRow d) => [
  if (d.undone == null && largeRemoval(d)) largeRemovalWords(d),
  if (d.chatChanged) chatChangedWords,
  if (d.undone == null && d.newRules) newRulesWords,
];

/// The toast after Undo stepped [d] back, naming the files it added that
/// stay, [kept], as they changed since.
String undidWords(DreamRow d, {List<String> kept = const []}) {
  final at = dreamAt(d);
  final undid = at == null
      ? 'Undid the consolidation.'
      : 'Undid the consolidation of ${dreamDate(at)}. Memory is back to '
            'how it was at ${clockWords(at)}.';
  if (kept.isEmpty) return undid;
  final files = kept.length == 1
      ? kept.single
      : '${kept.sublist(0, kept.length - 1).join(', ')} and ${kept.last}';
  final stays = kept.length == 1 ? 'it stays' : 'they stay';
  return '$undid $files changed since the consolidation, so $stays.';
}

/// The line for an Undo that clashed, its files from before the dream
/// kept aside in [restored] ("restored/2026-12-14-3f9a0c1e").
String clashWords(String restored) =>
    'Memory changed since this consolidation. Its earlier files are in '
    '$restored.';

/// Why Undo can't step back now: nothing to undo, the dream running, or
/// the next run refused for good ([DreamRow.noUndo]); null when it can.
String? undoRefused(DreamsState dreams, {required bool dreaming}) {
  if (dreaming) return 'The consolidation is running.';
  final next = dreams.list.where((d) => d.run == dreams.next).firstOrNull;
  if (next != null && next.noUndo) {
    return "A chat took a turn while this consolidation ran, so Undo can't "
        'tell its changes apart. The files it added stay.';
  }
  if (dreams.next.isNotEmpty) return null;
  return dreams.list.any((d) => d.undone != null)
      ? 'No earlier consolidation to undo.'
      : 'No consolidation with changes to undo.';
}

/// What the card says the next Undo steps back, when it isn't the dream
/// the card shows: "Pressing it again undoes the consolidation of Sun 13
/// Dec."
/// once a newer one is undone. Null when it's the dream shown, or none.
String? nextUndoWords(DreamsState dreams) {
  final next = dreams.list.where((d) => d.run == dreams.next).firstOrNull;
  final last = dreams.last;
  if (next == null || last == null || next.run == last.run) return null;
  final at = dreamAt(next);
  final of = at == null
      ? 'an earlier consolidation'
      : 'the consolidation of ${dreamDate(at)}';
  final again = dreams.list
      .takeWhile((d) => d.run != next.run)
      .any((d) => d.undone != null);
  return again ? 'Pressing it again undoes $of.' : 'It undoes $of.';
}

/// The run whose Undo clashed and is still the next to step back: its
/// files from before it are in its [DreamRow.restored]. Null for none.
DreamRow? clashed(DreamsState dreams) => dreams.list
    .where(
      (d) => d.run == dreams.next && d.undone == null && d.restored.isNotEmpty,
    )
    .firstOrNull;

/// "No consolidation yet." and when the first runs, from the dream's row:
/// "The first runs tonight at 03:00."
String noDreamWords(ScheduleRow? row) {
  final next = row?.next;
  if (row == null || !row.on || row.problem.isNotEmpty || next == null) {
    return 'No consolidation yet.';
  }
  final slot = slotWords(next);
  final cut = slot.lastIndexOf(' ');
  final day = slot.substring(0, cut);
  final lower = const {'Tonight', 'Today', 'Tomorrow'}.contains(day)
      ? day.toLowerCase()
      : day;
  return 'No consolidation yet. The first runs $lower at '
      '${slot.substring(cut + 1)}.';
}
