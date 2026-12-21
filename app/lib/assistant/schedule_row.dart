import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings_rows.dart' show SettingsSwitch;
import 'package:nushi/theme/theme.dart';

// A schedule's row on the Schedules page (ADR 0168): its cells in the
// table's columns, or its block of lines where the page is narrow.

/// A row's button: Run now, or Consolidate now on the dream's.
String runNowLabel(ScheduleRow row) =>
    row.dream ? 'Consolidate now' : 'Run now';

/// What that button says while the run it started goes on, the room for
/// it kept so the button stays its size.
String runningNowLabel(ScheduleRow row) =>
    row.dream ? 'Consolidating…' : 'Running…';

/// Opens [row]'s file in the assistant's Files pane beside the place, as
/// its source: a schedule's header lines are what it is.
void openScheduleFile(Daemon daemon, ScheduleRow row) {
  final chat = daemon.assistantChat;
  if (chat == null) return;
  chat.openInFiles('schedules/${row.file}');
  if (chat.files.shown.value case final tab?) {
    chat.files.showSource(tab.path, on: true);
  }
}

/// The table's columns: the share of the room each text column takes,
/// and the fixed widths of the switch's and the button's: [run] holds a
/// compact Consolidate now and Consolidating… whole with the spinner's
/// room (134 at Inter's widths), in a narrow page's row too (12 less).
abstract final class ScheduleCols {
  static const name = 3;
  static const when = 5;
  static const last = 5;
  static const next = 4;
  static const on = 56.0;
  static const run = 150.0;
}

/// A table row's cells in their columns, each [height] high at least.
class ScheduleLine extends StatelessWidget {
  const new({
    required this.name,
    required this.when,
    required this.last,
    required this.next,
    required this.on,
    required this.run,
    super.key,
    this.height = 52,
  });

  final Widget name;
  final Widget when;
  final Widget last;
  final Widget next;
  final Widget on;
  final Widget run;
  final double height;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: BoxConstraints(minHeight: height),
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
      child: Row(
        children: [
          Expanded(flex: ScheduleCols.name, child: name),
          const SizedBox(width: 16),
          Expanded(flex: ScheduleCols.when, child: when),
          const SizedBox(width: 16),
          Expanded(flex: ScheduleCols.last, child: last),
          const SizedBox(width: 16),
          Expanded(flex: ScheduleCols.next, child: next),
          const SizedBox(width: 16),
          SizedBox(
            width: ScheduleCols.on,
            child: Align(alignment: Alignment.centerLeft, child: on),
          ),
          SizedBox(
            width: ScheduleCols.run,
            child: Align(alignment: Alignment.centerRight, child: run),
          ),
        ],
      ),
    ),
  );
}

/// What a cell says, in its tone's ink: two lines at most, the rest in
/// its tooltip.
class _Said extends StatelessWidget {
  const new(this.said);

  final ScheduleSaid said;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return tooltip(
      context,
      said.words,
      Text(
        said.words,
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
        style: theme.ui(said.tone.ink(theme.t)),
      ),
    );
  }
}

/// A schedule's When: its words, or its file's problem; "Runs late if
/// missed" or "Once a day" under it for one that does ([whenNote]).
class _When extends StatelessWidget {
  const new(this.row);

  final ScheduleRow row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final note = whenNote(row);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        _Said(whenWords(row)),
        if (note != null)
          Text(note, maxLines: 1, style: theme.ui(theme.t.textMuted, size: 12)),
      ],
    );
  }
}

/// A schedule's On switch, in its row and its sheet: off and fixed while
/// its file doesn't read, saying why.
class ScheduleOnSwitch extends StatelessWidget {
  const new({required this.daemon, required this.row, super.key});

  final Daemon daemon;
  final ScheduleRow row;

  @override
  Widget build(BuildContext context) {
    final broken = row.problem.isNotEmpty;
    final toggle = SettingsSwitch(
      value: row.on && !broken,
      run: broken
          ? null
          : ({required on}) => daemon.setScheduleOn(row.file, on: on),
    );
    // Disabled, it says why, as Run now beside it does.
    return broken ? tooltip(context, 'Fix its file first', toggle) : toggle;
  }
}

/// A schedule's Run now (Consolidate now on the dream's): where it is in
/// every state, held pressed at full strength with its spinner on itself
/// while its run runs (ADR 0153: the press's effect shows), saying
/// Running… or Consolidating… then, and disabled with why while its file
/// doesn't read. It keeps room for its label and its running words, so it
/// keeps its width as it spins; it sits at the end of a slot of fixed
/// room, so Run now and Consolidate now leave the switch before them in
/// one place down the rows.
class _RunNow extends StatelessWidget {
  const new({required this.daemon, required this.row});

  final Daemon daemon;
  final ScheduleRow row;

  @override
  Widget build(BuildContext context) {
    final label = runNowLabel(row);
    final runs = row.running != null;
    final broken = row.problem.isNotEmpty;
    return Button(
      label: label,
      runningLabel: runningNowLabel(row),
      running: runs,
      held: true,
      tooltip: broken ? 'Fix its file first' : '',
      onPressed: runs || broken ? null : () => daemon.runScheduleNow(row.file),
    );
  }
}

/// One schedule: a table row, or a block of lines where the page is
/// narrow. A press does [onTap] (opens its sheet); [selected] while its
/// sheet shows.
class ScheduleRowView extends StatelessWidget {
  const new({
    required this.daemon,
    required this.row,
    required this.table,
    required this.onTap,
    super.key,
    this.selected = false,
  });

  final Daemon daemon;
  final ScheduleRow row;
  final bool table;
  final VoidCallback onTap;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final name = Text(
      row.name.isEmpty ? row.file : row.name,
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(t.text, weight: FontWeight.w600),
    );
    final on = ScheduleOnSwitch(daemon: daemon, row: row);
    final run = _RunNow(daemon: daemon, row: row);
    final last = _Said(lastRunWords(row));
    final next = _Said(nextRunWords(row));
    return Tap(
      radius: 0,
      selected: selected,
      onTap: onTap,
      child: table
          ? ScheduleLine(
              name: name,
              when: _When(row),
              last: last,
              next: next,
              on: on,
              run: run,
            )
          : Padding(
              padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: 4,
                children: [
                  Row(
                    children: [
                      Expanded(child: name),
                      const SizedBox(width: 12),
                      on,
                      const SizedBox(width: 12),
                      SizedBox(
                        width: ScheduleCols.run - 12,
                        child: Align(
                          alignment: Alignment.centerRight,
                          child: run,
                        ),
                      ),
                    ],
                  ),
                  _When(row),
                  _Labelled('Last run', last),
                  _Labelled('Next run', next),
                ],
              ),
            ),
    );
  }
}

/// A narrow block's line: a muted label and its value.
class _Labelled extends StatelessWidget {
  const new(this.label, this.value);

  final String label;
  final Widget value;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 72,
          child: Text(label, style: theme.ui(theme.t.textMuted)),
        ),
        Expanded(child: value),
      ],
    );
  }
}
