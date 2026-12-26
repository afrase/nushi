import 'package:markdown_view/markdown_view.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/transcript_entries.dart';

/// The days' names, Monday first, as `DateTime.weekday` counts.
const _weekdays = [
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
  'Sunday',
];

/// [day] as its line says it: "Monday 14 December", with the year after
/// it when it isn't [now]'s (the [clock]'s unless given).
String dayWords(DateTime day, [DateTime? now]) {
  final words =
      '${_weekdays[day.weekday - 1]} ${day.day} ${months[day.month - 1]}';
  return day.year == (now ?? clock()).year ? words : '$words ${day.year}';
}

/// When entry [e] happened, in Unix milliseconds: its first item's that
/// says (a message's sending, a call's start); 0 when none does (one the
/// agent replayed).
int entryAt(Object e) {
  for (final it in entryItems(e)) {
    final ms = it.sent != 0 ? it.sent : it.started;
    if (ms != 0) return ms.toInt();
  }
  return 0;
}

/// The entries a day line goes above, each with its day (local midnight):
/// the first entry that says when it happened on a day after the last
/// one's. One that doesn't say takes the day before it, so it never
/// starts one.
Map<Object, DateTime> dayLines(List<Object> entries) {
  final out = Map<Object, DateTime>.identity();
  DateTime? last;
  for (final e in entries) {
    final ms = entryAt(e);
    if (ms == 0) continue;
    final at = DateTime.fromMillisecondsSinceEpoch(ms);
    final day = DateTime(at.year, at.month, at.day);
    if (day != last) out[e] = day;
    last = day;
  }
  return out;
}

/// A day's line across the column, its name in the middle (ADR 0168):
/// the assistant's one chat runs for months, so its days are marked
/// where they turn. No part of the transcript's text: neither selected
/// nor looked in.
class DayLine extends StatelessWidget {
  const new(this.day, {super.key});

  final DateTime day;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final rule = Expanded(child: Container(height: 1, color: t.line));
    return Unmarked(
      child: SelectionContainer.disabled(
        child: Row(
          children: [
            rule,
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Text(
                dayWords(day),
                style: theme.ui(
                  t.textSecondary,
                  size: 12,
                  weight: FontWeight.w600,
                ),
              ),
            ),
            rule,
          ],
        ),
      ),
    );
  }
}
