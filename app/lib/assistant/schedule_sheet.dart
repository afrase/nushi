import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dream_sheet_parts.dart';
import 'package:nushi/assistant/schedule_form.dart';
import 'package:nushi/assistant/schedule_row.dart';
import 'package:nushi/assistant/schedule_sheet_parts.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings_rows.dart' show SettingsSwitch;
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// The sheet's width beside the Schedules table.
const scheduleSheetWidth = 420.0;

/// The words under Run late if missed.
const lateNote =
    'Runs once when possible if the computer was asleep or Nushi was closed';

/// The words under Once a day.
const onceNote = 'Skips the scheduled run if it already ran today';

/// What closing a sheet with typed edits asks, and the line under it.
String discardQuestion(String name) => 'Discard your changes to $name?';
const discardNote = 'You’ll lose your edits. The saved schedule won’t change.';

/// What Delete… asks, and the line under it.
String deleteQuestion(String name) => 'Delete $name?';
const deleteNote =
    'Nushi deletes the schedule file. A copy stays in the assistant’s history.';

/// A schedule's sheet on the Schedules page (spec 10.4, ADR 0168): its
/// file's header and task as fields ([ScheduleForm]), saved whole by Save
/// (the daemon's SaveSchedule, which writes only a when that reads), its On
/// switch, which acts at once as its row's does, Run late if missed and
/// Once a day, which write at once too, its last and next run, Delete… and
/// Open in Files. The dream's has no name, no late or once a day switch and
/// no Delete…: its task is the user's consolidation rules, with its
/// built-in steps to read, Consolidate now, Restore and its runs in Memory.
/// A file that doesn't read shows why over the fields, filled from what it
/// holds, so a save can mend it. [covers]: it lies over the table where the
/// page is too narrow for both, a back arrow in place of its ×. Keyed by
/// its file: another schedule's sheet is another sheet. The page keeps its
/// [form], so a close or another row's press asks before typed edits go.
class ScheduleSheet extends StatefulWidget {
  const new({
    required this.daemon,
    required this.form,
    required this.onClose,
    super.key,
    this.covers = false,
  });

  final Daemon daemon;

  /// Its fields, which the page keeps and ends.
  final ScheduleForm form;
  final VoidCallback onClose;
  final bool covers;

  @override
  State<ScheduleSheet> createState() => _ScheduleSheetState();
}

class _ScheduleSheetState extends State<ScheduleSheet> {
  ScheduleForm get _form => widget.form;

  Daemon get _daemon => widget.daemon;

  /// Asks, then deletes its file; the sheet goes with its row.
  Future<void> _delete(ScheduleRow row) async {
    final name = row.name.isEmpty ? row.file : row.name;
    final sure = await confirm(
      context,
      deleteQuestion(name),
      deleteNote,
      'Delete',
      destructive: true,
    );
    if (sure) await _daemon.deleteSchedule(row.file);
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ColoredBox(
      color: t.base,
      // Its run's minutes tick by the minute.
      child: ListenableBuilder(
        listenable: Listenable.merge([_form, _daemon.schedules, minuteClock]),
        builder: (context, _) {
          final row = _form.row;
          if (row == null) return const SizedBox.shrink();
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SheetHead(
                title: row.name.isEmpty ? row.file : row.name,
                covers: widget.covers,
                onClose: widget.onClose,
              ),
              Divider(height: 1, thickness: 1, color: t.line),
              Expanded(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: _parts(row),
                  ),
                ),
              ),
            ],
          );
        },
      ),
    );
  }

  /// The sheet's parts, top to bottom.
  List<Widget> _parts(ScheduleRow row) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final small = theme.ui(t.textMuted, size: 12);
    final f = _form;
    return [
      if (row.problem.isNotEmpty) ...[
        SheetProblem(row.problem),
        const SizedBox(height: 16),
      ],
      if (!row.dream) ...[
        const SheetLabel('Name'),
        TextField(
          key: const ValueKey('schedule-name'),
          controller: f.name,
          style: theme.ui(t.text),
          onChanged: (_) => f.edited(),
        ),
        const SizedBox(height: 14),
      ],
      const SheetLabel('When'),
      TextField(
        key: const ValueKey('schedule-when'),
        controller: f.when,
        style: theme.ui(t.text),
        decoration: const InputDecoration(hintText: 'weekdays 08:00'),
        onChanged: (_) => f.whenEdited(),
      ),
      if (f.whenSaid case final said?)
        Padding(
          padding: const EdgeInsets.only(top: 4),
          child: Text(
            said.words,
            key: const ValueKey('schedule-when-words'),
            style: theme.ui(said.tone.ink(t), size: 12),
          ),
        ),
      const SizedBox(height: 14),
      SheetSwitches([
        (
          label: 'On',
          note: row.dream ? dreamOnNote : '',
          toggle: ScheduleOnSwitch(daemon: _daemon, row: row),
        ),
        if (!row.dream)
          (
            label: 'Run late if missed',
            note: lateNote,
            toggle: _lateSwitch(row),
          ),
        if (!row.dream)
          (label: 'Once a day', note: onceNote, toggle: _onceSwitch()),
      ]),
      const SizedBox(height: 16),
      if (row.dream)
        const SheetLabel('Your consolidation rules', note: dreamRulesNote)
      else
        const SheetLabel('Task'),
      _taskField(),
      if (row.dream) ...[
        const SizedBox(height: 8),
        DreamSteps(daemon: _daemon),
      ],
      if (row.added case final added?)
        Padding(
          padding: const EdgeInsets.only(top: 10),
          child: Text('Added ${dateTimeWords(added)}', style: small),
        ),
      const SizedBox(height: 16),
      _saveRow(row),
      if (f.saveError.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 6),
          child: Text(f.saveError, style: theme.ui(t.crashed, size: 12)),
        ),
      if (row.dream) ...[
        const SizedBox(height: 16),
        DreamButtons(daemon: _daemon, row: row),
      ],
      const SizedBox(height: 16),
      Divider(height: 1, thickness: 1, color: t.line),
      const SizedBox(height: 14),
      SheetRuns(
        _daemon,
        row,
        underLast: row.dream ? MemoryLink(daemon: _daemon) : null,
      ),
      const SizedBox(height: 12),
      Align(
        alignment: Alignment.centerLeft,
        child: LinkText(
          'Open in Files',
          onTap: () => openScheduleFile(_daemon, row),
        ),
      ),
    ];
  }

  /// Run late if missed, which writes at once as On does; off, saying
  /// why, while its file is read, or doesn't read.
  Widget _lateSwitch(ScheduleRow row) {
    final f = _form;
    final toggle = SettingsSwitch(
      key: const ValueKey('schedule-late'),
      value: f.late,
      run: f.lateSwitches ? f.lateTo : null,
    );
    if (f.lateSwitches || f.base == null) return toggle;
    return tooltip(context, 'Fix its file first', toggle);
  }

  /// Once a day, which writes at once as On does; off, saying why, while
  /// its file is read, or doesn't read, or the daemon running is older
  /// than the line.
  Widget _onceSwitch() {
    final f = _form;
    final toggle = SettingsSwitch(
      key: const ValueKey('schedule-once'),
      value: f.onceADay,
      run: f.onceSwitches ? f.onceTo : null,
    );
    if (f.onceSwitches || f.base == null) return toggle;
    final why = _daemon.hasOnceADay ? 'Fix its file first' : assistantBeta2Why;
    return tooltip(context, why, toggle);
  }

  /// The task's field, skeleton while its file is read, or why it
  /// couldn't be.
  Widget _taskField() {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    if (_form.base == null) {
      return const Shimmer(
        child: Skeleton.block(
          width: double.infinity,
          height: 96,
          radius: NushiTheme.control,
        ),
      );
    }
    if (_form.readError.isNotEmpty) {
      return Text(_form.readError, style: theme.ui(t.crashed, size: 12));
    }
    return TextField(
      key: const ValueKey('schedule-task'),
      controller: _form.task,
      minLines: 4,
      maxLines: 14,
      style: theme.ui(t.text),
      onChanged: (_) => _form.edited(),
    );
  }

  /// Save, "Saved" beside it once written, and Delete… at the end for a
  /// prompt schedule.
  Widget _saveRow(ScheduleRow row) {
    final theme = NushiTheme.of(context);
    final why = _form.saveWhy;
    return Row(
      children: [
        Button(
          label: 'Save',
          runningLabel: 'Save',
          kind: ButtonKind.primary,
          tooltip: why ?? '',
          onPressed: why == null ? _form.save : null,
        ),
        const SizedBox(width: 10),
        if (_form.saved) ...[
          Icon(Icons.check, size: 14, color: theme.t.textMuted),
          const SizedBox(width: 4),
          Text('Saved', style: theme.ui(theme.t.textMuted)),
        ],
        const Spacer(),
        if (!row.dream)
          Button(
            label: 'Delete…',
            runningLabel: 'Delete…',
            kind: ButtonKind.destructive,
            onPressed: () => _delete(row),
          ),
      ],
    );
  }
}
