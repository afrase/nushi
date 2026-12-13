import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_stop.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

// The schedule sheet's pieces (ADR 0168): its head, a file's problem, a
// field's label, its switches' card and its runs' lines.

/// The sheet's head: its schedule's name and × to close it, or where it
/// [covers] the table, a back arrow before the name.
class SheetHead extends StatelessWidget {
  const new({
    required this.title,
    required this.covers,
    required this.onClose,
    super.key,
  });

  final String title;
  final bool covers;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final name = Expanded(
      child: Text(
        title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: theme.ui(theme.t.text, size: 15, weight: FontWeight.w600),
      ),
    );
    return SizedBox(
      height: 48,
      child: Padding(
        padding: EdgeInsets.fromLTRB(covers ? 10 : 20, 0, 12, 0),
        child: Row(
          children: covers
              ? [
                  IconTap.line(
                    LineIcon.back,
                    tooltip: 'Back to Schedules',
                    onTap: onClose,
                  ),
                  const SizedBox(width: 6),
                  name,
                ]
              : [
                  name,
                  IconTap.line(
                    LineIcon.close,
                    tooltip: 'Close',
                    onTap: onClose,
                  ),
                ],
        ),
      ),
    );
  }
}

/// Why a schedule's file doesn't read, over its fields, in the error's
/// ink on its soft fill.
class SheetProblem extends StatelessWidget {
  const new(this.problem, {super.key});

  final String problem;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Container(
      padding: const EdgeInsets.all(11),
      decoration: BoxDecoration(
        color: t.crashedSoft,
        borderRadius: BorderRadius.circular(NushiTheme.control),
      ),
      child: Text(problem, style: theme.ui(t.crashed, size: 12)),
    );
  }
}

/// A field's name over it.
class SheetLabel extends StatelessWidget {
  const new(this.label, {super.key, this.note = ''});

  final String label;

  /// A line under the name, saying what goes in the field.
  final String note;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: theme.ui(t.text, weight: FontWeight.w600)),
          if (note.isNotEmpty)
            Text(note, style: theme.ui(t.textMuted, size: 12)),
        ],
      ),
    );
  }
}

/// A switch's row in [SheetSwitches]: its label, a note under it, and
/// its toggle at the right edge.
typedef SheetSwitch = ({String label, String note, Widget toggle});

/// The sheet's switches in a card, as a settings group: hairlines
/// between the rows.
class SheetSwitches extends StatelessWidget {
  const new(this.rows, {super.key});

  final List<SheetSwitch> rows;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return DecoratedBox(
      decoration: cardBox(t),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final (i, r) in rows.indexed) ...[
            if (i > 0) Divider(height: 1, thickness: 1, color: t.line),
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(r.label, style: theme.ui(t.text)),
                        if (r.note.isNotEmpty)
                          Text(r.note, style: theme.ui(t.textMuted, size: 12)),
                      ],
                    ),
                  ),
                  const SizedBox(width: 12),
                  r.toggle,
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// A run's line: its muted name and what it says.
class SheetLine extends StatelessWidget {
  const new(this.label, this.said, {super.key, this.after});

  final String label;
  final ScheduleSaid said;

  /// What follows the words, on their line's end (Stop).
  final Widget? after;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Row(
      children: [
        SizedBox(width: 72, child: Text(label, style: theme.ui(t.textMuted))),
        Expanded(child: Text(said.words, style: theme.ui(said.tone.ink(t)))),
        ?after,
      ],
    );
  }
}

/// The schedule's last run (or the one going now) with Stop, [underLast]
/// under it, and its next.
class SheetRuns extends StatelessWidget {
  const new(this.daemon, this.row, {super.key, this.underLast});

  final Daemon daemon;
  final ScheduleRow row;
  final Widget? underLast;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    spacing: 6,
    children: [
      LastRunLine(daemon: daemon, row: row),
      ?underLast,
      SheetLine('Next run', nextRunWords(row)),
    ],
  );
}
