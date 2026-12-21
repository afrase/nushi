import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_row.dart'
    show runNowLabel, runningNowLabel;
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/assistant/two_lines.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Where [row] stands in Coming up: what needs the user first (a missed
/// run, a run going now), then the slots to come in their order, then
/// those with none, off, and those whose file doesn't read.
(int, DateTime?) _rank(ScheduleRow row) => switch (row) {
  _ when row.problem.isNotEmpty => (5, null),
  _ when missedNow(row) => (0, null),
  _ when row.running != null => (1, null),
  _ when !row.on => (4, null),
  _ when row.next == null => (3, null),
  _ => (2, row.next),
};

/// [rows] in Coming up's order, the file name breaking ties.
List<ScheduleRow> comingUpOrder(List<ScheduleRow> rows) =>
    [...rows]..sort((a, b) {
      final (ra, ta) = _rank(a);
      final (rb, tb) = _rank(b);
      if (ra != rb) return ra.compareTo(rb);
      if (ta != null && tb != null && ta != tb) return ta.compareTo(tb);
      return a.file.compareTo(b.file);
    });

/// What Coming up says of [row] when it isn't missed: its run going now,
/// its next slot ("Tonight 03:00", "Tue 08:00 to 10:00"), "Off", or that
/// its file doesn't read.
ScheduleSaid comingUpWords(ScheduleRow row) => switch (row) {
  _ when row.problem.isNotEmpty => (
    words: "Can't read its file",
    tone: ScheduleTone.crashed,
  ),
  ScheduleRow(:final running?) => runningWords(running),
  _ => nextRunWords(row),
};

/// Today's Coming up card (ADR 0168): each schedule's next run, by when,
/// in the details' widget look; a run missed first, saying why with Run
/// now beside it, as its row on Schedules does. The dream is left out: it
/// is the assistant's own upkeep, on Schedules and Memory only. Skeleton
/// lines until the daemon has listed them.
PanelWidget comingUp(Daemon daemon) {
  final rows = comingUpOrder([
    for (final row in daemon.schedules.value)
      if (!row.dream) row,
  ]);
  final missed = rows.where(missedNow).length;
  return PanelWidget(
    title: 'Coming up',
    note: daemon.schedulesListed.value && rows.isEmpty ? 'No schedules' : null,
    summary: missed > 0 ? _Folded('$missed missed') : null,
    rows: [
      if (!daemon.schedulesListed.value)
        (null, const _Loading())
      else
        for (final row in rows)
          if (missedNow(row))
            (null, _Missed(key: ValueKey(row.file), daemon: daemon, row: row))
          else
            (
              null,
              _Line(
                key: ValueKey(row.file),
                name: row.name.isEmpty ? row.file : row.name,
                said: comingUpWords(row),
                note: skippedTodayWords(row),
              ),
            ),
    ],
  );
}

/// The folded card's word for what it holds that needs the user.
class _Folded extends StatelessWidget {
  const new(this.words);

  final String words;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(words, style: theme.ui(theme.t.needs));
  }
}

/// A schedule's row: its name on the left, what it says on the right in
/// its tone's ink, each wrapping to two lines, then cut with the whole in
/// a tooltip; the words take at most a little over half the row. A
/// [note] goes under them, muted, as a missed run's why does: a slot
/// skipped today and why.
class _Line extends StatelessWidget {
  const new({required this.name, required this.said, this.note, super.key});

  final String name;
  final ScheduleSaid said;
  final String? note;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final line = _line(theme);
    final note = this.note;
    if (note == null) return line;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        line,
        Text(note, style: theme.ui(t.textMuted, size: PanelType.detail)),
      ],
    );
  }

  /// The name and the words, side by side.
  Widget _line(NushiTheme theme) {
    final t = theme.t;
    return LayoutBuilder(
      builder: (context, box) => Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: TwoLines(name, style: theme.ui(t.textSecondary))),
          const SizedBox(width: 12),
          ConstrainedBox(
            constraints: BoxConstraints(maxWidth: box.maxWidth * 0.55),
            child: TwoLines(
              said.words,
              align: TextAlign.right,
              style: theme.ui(said.tone.ink(t)),
            ),
          ),
        ],
      ),
    );
  }
}

/// A missed run's row: its name and Run now on one line, why it was
/// missed under them ("Missed 09:00: the Mac was asleep").
class _Missed extends StatelessWidget {
  const new({required this.daemon, required this.row, super.key});

  final Daemon daemon;
  final ScheduleRow row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final label = runNowLabel(row);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: TwoLines(
                row.name.isEmpty ? row.file : row.name,
                style: theme.ui(t.textSecondary),
              ),
            ),
            const SizedBox(width: 12),
            Button(
              label: label,
              runningLabel: runningNowLabel(row),
              onPressed: () => daemon.runScheduleNow(row.file),
            ),
          ],
        ),
        Text(
          missedWords(row.last!),
          style: theme.ui(t.needs, size: PanelType.detail),
        ),
      ],
    );
  }
}

/// Three lines' shapes while the daemon lists the schedules.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => const Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        Skeleton.line(widthFactor: 0.9),
        Skeleton.line(widthFactor: 0.7),
        Skeleton.line(widthFactor: 0.8),
      ],
    ),
  );
}
