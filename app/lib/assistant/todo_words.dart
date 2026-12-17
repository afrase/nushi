import 'package:nushi/assistant/dream_words.dart' show dreamDate;
import 'package:nushi/assistant/schedule_words.dart' show clockWords;
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/text/clock.dart';

// What the To do page says of an item's dates, where it came from, and its
// refusals, in one place (the page and Today's card word them alike).
// Days are the list's: YYYY-MM-DD, starting at 04:00, as the daemon
// answers them.

/// What a refusal because the list changed says, as the list is shown
/// again.
const todoChangedWords = 'The list changed. Here it is again.';

/// Why an item's notes or its chat can't be used here while it is gone
/// from the list (its box still open).
const todoGoneWords = 'This item is gone from the list. Copy your notes first.';

/// Why notes that aren't a note file of the home's todo/ folder aren't
/// edited here.
const notesOutsideWords =
    "These notes aren't a .md file directly in todo/. Open them in Files.";

/// Whether [e]'s note is no note file of todo/ (an agent pointed note:
/// at another file): the daemon neither shows nor writes it.
bool notesOutside(TodoEntry e) => e.note.isNotEmpty && !validNote(e.note);

/// Whether [name] is a note's name the daemon reads: one file directly
/// in todo/ ending .md, no dot file (validNote in the daemon).
bool validNote(String name) {
  if (!name.startsWith('todo/')) return false;
  final file = name.substring('todo/'.length);
  return file.isNotEmpty &&
      !file.contains('/') &&
      !file.contains(r'\') &&
      !file.startsWith('.') &&
      file.endsWith('.md');
}

/// The day [ymd] (YYYY-MM-DD) names; null for none.
DateTime? todoDay(String ymd) {
  if (ymd.length != 10) return null;
  final d = DateTime.tryParse(ymd);
  return d == null ? null : DateTime(d.year, d.month, d.day);
}

/// [d] as YYYY-MM-DD.
String ymdOf(DateTime d) => '${d.year}-${two(d.month)}-${two(d.day)}';

/// The days from [from] to [to], counted by the calendar.
int daysFrom(DateTime from, DateTime to) => DateTime.utc(
  to.year,
  to.month,
  to.day,
).difference(DateTime.utc(from.year, from.month, from.day)).inDays;

/// [ymd] as a short date: "Mon 14 Dec"; [ymd] as it is when it's no date.
String shortDate(String ymd) => switch (todoDay(ymd)) {
  final d? => dreamDate(d),
  null => ymd,
};

/// What a row says of its due date [due] on the list's [day]: "Today",
/// "Tomorrow", a weekday ("Thu") within 6 days, else "Thu 17 Dec"; late,
/// "1 day late" or "3 days late". Empty for none.
String dueWords(String due, String day) {
  final d = todoDay(due);
  final today = todoDay(day);
  if (d == null) return due;
  if (today == null) return dreamDate(d);
  final n = daysFrom(today, d);
  return switch (n) {
    < -1 => '${-n} days late',
    -1 => '1 day late',
    0 => 'Today',
    1 => 'Tomorrow',
    <= 6 => dreamDate(d).split(' ').first,
    _ => dreamDate(d),
  };
}

/// What an item says of its due date [due] on the list's [day], so it
/// reads as a due date: "Due today", "Due tomorrow", "Due Thu", "Due Thu
/// 17 Dec"; late, "2 days late". Empty for none.
String dueLabel(String due, String day) {
  if (due.isEmpty) return '';
  final words = dueWords(due, day);
  if (words.endsWith(' late')) return words;
  final near = words == 'Today' || words == 'Tomorrow';
  return 'Due ${near ? words.toLowerCase() : words}';
}

/// "Done Mon 14 Dec", or with [at] (ticked on this visit) "Done 09:31".
String doneWords(String doneOn, {DateTime? at}) =>
    at != null ? 'Done ${clockWords(at)}' : 'Done ${shortDate(doneOn)}';

/// The date a row shows: done, or due; empty for none.
String rowDate(TodoEntry e, String day) {
  if (e.done) return e.doneOn.isEmpty ? '' : doneWords(e.doneOn);
  return dueLabel(e.due, day);
}

/// Where [e] came from, for its detail: "From you, Mon 12 Oct", "From the
/// main chat", "From the assistant", "From the schedule Morning prep";
/// a project chat's is "From the chat" (its title a link after it). Empty
/// for none.
String fromWords(TodoEntry e) {
  final parts = e.from.trim().split(' ');
  final date = todoDay(parts.last);
  final words = [...parts];
  if (date != null) words.removeLast();
  final who = switch (words) {
    ['me', ...] => 'From you',
    ['assistant', ...] => 'From the assistant',
    ['chat'] => 'From the main chat',
    ['chat', ...] => 'From the chat',
    ['schedule', ...final name] when name.isNotEmpty =>
      'From the schedule ${name.join(' ')}',
    _ => '',
  };
  if (who.isEmpty) return '';
  if (e.fromChat.isNotEmpty || who == 'From the chat') return who;
  return date == null ? who : '$who, ${dreamDate(date)}';
}

/// The days the Due date menu offers, from the list's [day]: tomorrow
/// and the coming Monday.
({String tomorrow, String monday}) dueDays(String day) {
  final d = todoDay(day) ?? clock();
  DateTime on(int n) => DateTime(d.year, d.month, d.day + n);
  final toMonday = (DateTime.monday - d.weekday + 7) % 7;
  return (
    tomorrow: ymdOf(on(1)),
    monday: ymdOf(on(toMonday == 0 ? 7 : toMonday)),
  );
}
