import 'package:nushi/assistant/schedule_row.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// The words over the Schedules table.
const schedulesLead = 'Ask the assistant to add one, or change a row here.';

/// The words under it.
const schedulesFoot =
    'Each schedule is a file in schedules/. A run that finds nothing to '
    'say stays quiet.';

/// The assistant's Schedules page (ADR 0168): its schedules in a table,
/// each row's name, when, last run, next run, its On switch and Run now
/// (Dream now on the dream's); a row's press opens its file in the
/// Files pane. Narrower than [tableFrom] each row is a block of lines.
/// Until the daemon has listed them, skeleton rows in their place.
class AssistantSchedules extends StatelessWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  /// The page's width from which its rows are a table's.
  static const tableFrom = 760.0;

  /// The table's widest.
  static const _widest = 1100.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ColoredBox(
      color: t.base,
      child: LayoutBuilder(
        builder: (context, box) {
          final table = box.maxWidth >= tableFrom;
          return SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(
              NushiTheme.gutter,
              20,
              NushiTheme.gutter,
              NushiTheme.gutter,
            ),
            child: Align(
              alignment: Alignment.topLeft,
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: _widest),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _Title(inLine: table),
                    const SizedBox(height: 16),
                    // Its running times tick by the minute.
                    ListenableBuilder(
                      listenable: Listenable.merge([
                        daemon.schedules,
                        daemon.schedulesListed,
                        minuteClock,
                      ]),
                      builder: (context, _) =>
                          _Table(daemon: daemon, table: table),
                    ),
                    const SizedBox(height: 10),
                    Text(schedulesFoot, style: theme.ui(t.textMuted, size: 12)),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

/// "Schedules" and the line beside it, or under it where the page is
/// narrow.
class _Title extends StatelessWidget {
  const new({required this.inLine});

  final bool inLine;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final title = Text(
      'Schedules',
      style: theme.ui(t.text, size: 20, weight: FontWeight.w600),
    );
    final lead = Text(schedulesLead, style: theme.ui(t.textSecondary));
    if (!inLine) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 4,
        children: [title, lead],
      );
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.baseline,
      textBaseline: TextBaseline.alphabetic,
      children: [
        title,
        const SizedBox(width: 12),
        Expanded(child: lead),
      ],
    );
  }
}

/// The card of rows: a header and a row per schedule as a table, or a
/// block per schedule; skeletons until listed; "No schedules" for none.
class _Table extends StatelessWidget {
  const new({required this.daemon, required this.table});

  final Daemon daemon;
  final bool table;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final listed = daemon.schedulesListed.value;
    final rows = daemon.schedules.value;
    final line = Divider(height: 1, thickness: 1, color: t.line);
    return Container(
      decoration: cardBox(t),
      clipBehavior: Clip.antiAlias,
      // Its rows are dense: compact controls (ADR 0122).
      child: ControlScale.compact(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (table) ...[const _Head(), line],
            if (!listed)
              _Loading(table: table)
            else if (rows.isEmpty)
              const _Empty()
            else
              for (final (i, row) in rows.indexed) ...[
                if (i > 0) line,
                ScheduleRowView(
                  key: ValueKey(row.file),
                  daemon: daemon,
                  row: row,
                  table: table,
                ),
              ],
          ],
        ),
      ),
    );
  }
}

/// The table's column names.
class _Head extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    Widget name(String s) =>
        Text(s, maxLines: 1, style: theme.ui(theme.t.textMuted, size: 12));
    return ScheduleLine(
      height: 36,
      name: name('Name'),
      when: name('When'),
      last: name('Last run'),
      next: name('Next run'),
      on: name('On'),
      run: const SizedBox.shrink(),
    );
  }
}

/// "No schedules", in the rows' place.
class _Empty extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 16),
      child: Text('No schedules', style: theme.ui(theme.t.textMuted)),
    );
  }
}

/// Three rows' shapes while the daemon lists them, in the rows' height.
class _Loading extends StatelessWidget {
  const new({required this.table});

  final bool table;

  /// How many rows show: the dream and a couple of others.
  static const _rows = 3;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final line = Divider(height: 1, thickness: 1, color: t.line);
    const on = Skeleton.block(width: 36, height: 20, radius: NushiTheme.pill);
    const run = Skeleton.block(
      width: 80,
      height: 26,
      radius: NushiTheme.control,
    );
    return Shimmer(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (var i = 0; i < _rows; i++) ...[
            if (i > 0) line,
            if (table)
              const ScheduleLine(
                name: Skeleton.line(widthFactor: 0.7),
                when: Skeleton.line(widthFactor: 0.8),
                last: Skeleton.line(widthFactor: 0.6),
                next: Skeleton.line(widthFactor: 0.5),
                on: on,
                run: run,
              )
            else
              const Padding(
                padding: EdgeInsets.fromLTRB(14, 10, 14, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: 4,
                  children: [
                    Row(
                      children: [
                        Expanded(child: Skeleton.line(widthFactor: 0.5)),
                        SizedBox(width: 12),
                        on,
                        SizedBox(width: 12),
                        run,
                      ],
                    ),
                    Skeleton.line(widthFactor: 0.6),
                    Skeleton.line(widthFactor: 0.4),
                    Skeleton.line(widthFactor: 0.4),
                  ],
                ),
              ),
          ],
        ],
      ),
    );
  }
}
