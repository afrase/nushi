import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/assistant_memory.dart' show showLastDream;
import 'package:nushi/assistant/dreams.dart' show RestoreWhat;
import 'package:nushi/assistant/schedule_row.dart'
    show runNowLabel, runningNowLabel;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/theme/theme.dart';

// The dream's own parts of its schedule sheet (spec 10.4, 7.8, ADR
// 0168): its built-in steps, Consolidate now and Restore, and the way to
// its runs in Memory.

/// The words under the dream's On.
const dreamOnNote = 'Tidies memory each night.';

/// The words under Your consolidation rules.
const dreamRulesNote = 'Plain words. They win over the built-in steps.';

/// Why Restore is off while the dream's file reads.
const restoreWhy = 'Nothing to restore. This file reads fine.';

/// Show built-in steps: a row that folds out the dream's built-in steps
/// as the daemon says them (GetAssistant's dream steps), to read, not
/// edit. Its label stays as it opens; its chevron turns.
class DreamSteps extends StatefulWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  @override
  State<DreamSteps> createState() => _DreamStepsState();
}

class _DreamStepsState extends State<DreamSteps> {
  var _open = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final steps = widget.daemon.assistant.value?.dreamSteps ?? '';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: Alignment.centerLeft,
          child: Tap(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
            onTap: () => setState(() => _open = !_open),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: 4,
              children: [
                TurnChevron(open: _open),
                Text(
                  'Show built-in steps',
                  style: theme.ui(t.textSecondary, weight: FontWeight.w500),
                ),
              ],
            ),
          ),
        ),
        Disclosure(
          open: _open,
          child: Container(
            margin: const EdgeInsets.only(top: 6),
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: t.codeBlock,
              borderRadius: BorderRadius.circular(NushiTheme.control),
            ),
            child: SelectableText(
              steps.trim(),
              key: const ValueKey('dream-steps'),
              style: theme.ui(t.textSecondary, size: 12),
            ),
          ),
        ),
      ],
    );
  }
}

/// Consolidate now and Restore. Consolidate now is held pressed, saying
/// Consolidating… with its spinner, while the dream runs, as its row's;
/// Restore writes back the newest version of `schedules/dream.md` that read
/// (or the default) and is off, saying why, while the file reads.
class DreamButtons extends StatelessWidget {
  const new({required this.daemon, required this.row, super.key});

  final Daemon daemon;
  final ScheduleRow row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final runs = row.running != null;
    final broken = row.problem.isNotEmpty;
    final label = runNowLabel(row);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 6,
      children: [
        Row(
          spacing: 8,
          children: [
            Button(
              label: label,
              runningLabel: runningNowLabel(row),
              running: runs,
              held: true,
              tooltip: broken ? 'Fix its file first' : '',
              onPressed: runs || broken
                  ? null
                  : () => daemon.runScheduleNow(row.file),
            ),
            Button(
              label: 'Restore',
              runningLabel: 'Restore',
              tooltip: broken ? '' : restoreWhy,
              onPressed: broken
                  ? () => daemon.restoreAssistantFile(RestoreWhat.dream, '')
                  : null,
            ),
          ],
        ),
        if (!broken)
          Text(restoreWhy, style: theme.ui(theme.t.textMuted, size: 12)),
      ],
    );
  }
}

/// See or undo in Memory: the dream's runs, each with Undo, on the
/// assistant's Memory page, opened on the Last consolidation.
class MemoryLink extends StatelessWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.centerLeft,
    child: LinkText(
      'See or undo in Memory',
      onTap: () => showLastDream(daemon),
    ),
  );
}
