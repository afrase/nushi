import 'dart:async';

import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_form.dart';
import 'package:nushi/assistant/schedule_row.dart';
import 'package:nushi/assistant/schedule_sheet.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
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
/// (Consolidate now on the dream's). A row's press opens its sheet
/// ([ScheduleSheet]) at the page's right, or over the table where the
/// page is narrower than [sheetBesideFrom]; from a daemon without the
/// sheet's calls (below API 171) it opens the row's file in the Files
/// pane, as before them. Narrower than [tableFrom] each row is a block
/// of lines. Until the daemon has listed them, skeleton rows in their
/// place.
class AssistantSchedules extends StatefulWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  /// The page's width from which its rows are a table's: where the name
  /// column holds "consolidation" whole beside Consolidate now's column.
  static const tableFrom = 840.0;

  /// The page's width from which a row's sheet shows beside the rows,
  /// not over them.
  static const sheetBesideFrom = 1000.0;

  @override
  State<AssistantSchedules> createState() => _AssistantSchedulesState();
}

class _AssistantSchedulesState extends State<AssistantSchedules> {
  /// The open sheet's fields, kept here so a close or another row's
  /// press asks before typed edits go; null for no sheet.
  ScheduleForm? _form;

  /// The file whose sheet shows; null for none.
  String? get _open => _form?.file;

  Daemon get _daemon => widget.daemon;

  @override
  void initState() {
    super.initState();
    _daemon.schedules.addListener(_gone);
  }

  @override
  void dispose() {
    _daemon.schedules.removeListener(_gone);
    _form?.dispose();
    super.dispose();
  }

  /// Shows [file]'s sheet, fresh, or none. The old fields end after the
  /// frame that drops their sheet, which still listens to them until then.
  void _show(String? file) {
    final old = _form;
    _form = file == null ? null : ScheduleForm(_daemon, file);
    if (old != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => old.dispose());
    }
  }

  /// Closes the sheet of a schedule no longer listed (deleted).
  void _gone() {
    final open = _open;
    if (open == null || !_daemon.schedulesListed.value) return;
    if (_daemon.schedules.value.any((r) => r.file == open)) return;
    setState(() => _show(null));
  }

  /// A row's press: its sheet, or its file before the sheet's calls.
  void _pressed(ScheduleRow row) {
    if (!_daemon.hasAssistantBeta2) return openScheduleFile(_daemon, row);
    if (row.file == _open) return;
    // design: waits on the user's answer, not on work
    unawaited(_leave(then: row.file));
  }

  /// × or the back arrow.
  // design: waits on the user's answer, not on work
  void _close() => unawaited(_leave());

  /// Shows [then]'s sheet, or none, once the open one's typed edits may
  /// go: at once when it has none, else when the user says so.
  Future<void> _leave({String? then}) async {
    final f = _form;
    if (f != null && f.dirty) {
      final row = f.row;
      final name = row == null || row.name.isEmpty ? f.file : row.name;
      final sure = await confirm(
        context,
        discardQuestion(name),
        discardNote,
        'Discard',
        destructive: true,
      );
      if (!sure || !mounted || _form != f) return;
    }
    setState(() => _show(then));
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ColoredBox(
      color: t.base,
      child: LayoutBuilder(
        builder: (context, box) {
          final open = _open;
          if (open == null) return _rows();
          if (box.maxWidth < AssistantSchedules.sheetBesideFrom) {
            return RepaintBoundary(
              child: ScheduleSheet(
                key: ValueKey(open),
                daemon: _daemon,
                form: _form!,
                onClose: _close,
                covers: true,
              ),
            );
          }
          return Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(child: _rows()),
              VerticalDivider(width: 1, thickness: 1, color: t.line),
              // The sheet repaints on its own as its fields are typed in.
              SizedBox(
                width: scheduleSheetWidth,
                child: RepaintBoundary(
                  child: ScheduleSheet(
                    key: ValueKey(open),
                    daemon: _daemon,
                    form: _form!,
                    onClose: _close,
                  ),
                ),
              ),
            ],
          );
        },
      ),
    );
  }

  /// The title, the table and the line under it.
  Widget _rows() => _Rows(daemon: _daemon, open: _open, onPressed: _pressed);
}

/// The page's title, its table of rows and the line under it, the row
/// [open] shows as selected.
class _Rows extends StatelessWidget {
  const new({
    required this.daemon,
    required this.open,
    required this.onPressed,
  });

  final Daemon daemon;
  final String? open;
  final ValueChanged<ScheduleRow> onPressed;

  /// The table's widest.
  static const _widest = 1100.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return LayoutBuilder(
      builder: (context, box) {
        final table = box.maxWidth >= AssistantSchedules.tableFrom;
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
                    builder: (context, _) => _Table(
                      daemon: daemon,
                      table: table,
                      open: open,
                      onPressed: onPressed,
                    ),
                  ),
                  const SizedBox(height: 10),
                  Text(schedulesFoot, style: theme.ui(t.textMuted, size: 12)),
                ],
              ),
            ),
          ),
        );
      },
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
  const new({
    required this.daemon,
    required this.table,
    required this.open,
    required this.onPressed,
  });

  final Daemon daemon;
  final bool table;
  final String? open;
  final ValueChanged<ScheduleRow> onPressed;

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
                  selected: row.file == open,
                  onTap: () => onPressed(row),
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
