import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dream_lines.dart';
import 'package:nushi/assistant/dream_report.dart';
import 'package:nushi/assistant/dream_words.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// What the card says while the dream doesn't run: its file is off,
/// missing or doesn't read.
const notTidied = 'Memory is not consolidated';

/// A line the card warns with, in its tone's ink, and what can be done
/// about it beside it.
typedef DreamWarning = ({String words, ScheduleTone tone, Widget? action});

/// What the dream's own row warns of (spec 3.5, 7.6): its last run
/// stalled, failed, or was interrupted (Stop, or Nushi quit during it);
/// its file off ("Memory is not consolidated" with Turn on), missing (with
/// Restore) or not reading (its words, with Restore).
List<DreamWarning> dreamRowWarnings(Daemon daemon, ScheduleRow? row) {
  Widget restore() => Button(
    label: 'Restore',
    runningLabel: 'Restore',
    onPressed: () => daemon.restoreAssistantFile(RestoreWhat.dream, ''),
  );
  if (row == null) {
    return [(words: notTidied, tone: ScheduleTone.needs, action: restore())];
  }
  if (row.problem.isNotEmpty) {
    return [
      (words: row.problem, tone: ScheduleTone.crashed, action: restore()),
    ];
  }
  final last = row.last;
  return [
    if (!row.on)
      (
        words: notTidied,
        tone: ScheduleTone.needs,
        action: Button(
          label: 'Turn on',
          runningLabel: 'Turn on',
          onPressed: () => daemon.setScheduleOn(row.file, on: true),
        ),
      ),
    if (row.running == null && last != null)
      ?switch (last.outcome) {
        ScheduleOutcome.failed => (
          words: last.note.isEmpty ? 'Failed' : 'Failed: ${last.note}',
          tone: ScheduleTone.crashed,
          action: null,
        ),
        ScheduleOutcome.interrupted => (
          words: last.note.isEmpty
              ? 'Interrupted'
              : 'Interrupted: ${last.note}',
          tone: ScheduleTone.needs,
          action: null,
        ),
        ScheduleOutcome.stalled => (
          words: 'Stalled',
          tone: ScheduleTone.needs,
          action: null,
        ),
        _ => null,
      },
  ];
}

/// The Memory page's last dream card (spec 2.9, 2.10, 7.6, 7.7, 10.5):
/// the newest dream run's time ("Consolidated today at 09:13") and counts, the
/// day files it took, **Undo last consolidation** and **Consolidate
/// now**, each line it added or removed under its file's name, its
/// warnings, its report as Markdown, folded to a few lines
/// ([DreamReport]), then the earlier dreams. Undone, it says so in a
/// chip and strikes its lines. Skeletons while the dreams are listed, and
/// in its lines' place while the dream runs; why, with Try again, when
/// they couldn't be listed.
class DreamCard extends StatelessWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;

  /// The assistant's chat, in whose Files pane `restored/` opens.
  final ChatState chat;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([
      daemon.dreams,
      daemon.dreamsError,
      daemon.schedules,
      daemon.schedulesListed,
      minuteClock,
    ]),
    builder: (context, _) {
      final dreams = daemon.dreams.value;
      final t = NushiTheme.of(context).t;
      final row = daemon.schedules.value.where((r) => r.dream).firstOrNull;
      final error = daemon.dreamsError.value;
      return Container(
        decoration: cardBox(t),
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 16),
        child: switch (dreams) {
          null when error.isNotEmpty => _NotListed(
            daemon: daemon,
            why: error,
            row: row,
          ),
          null => const DreamCardLoading(),
          _ when !daemon.schedulesListed.value => const DreamCardLoading(),
          final dreams => _Card(
            daemon: daemon,
            chat: chat,
            dreams: dreams,
            row: row,
          ),
        },
      );
    },
  );
}

/// The card's place when the dreams couldn't be listed: why, and Try
/// again, which lists them again; then what the dream's own [row] warns
/// of (a failure, the dream off), which the schedules still tell.
class _NotListed extends StatelessWidget {
  const new({required this.daemon, required this.why, required this.row});

  final Daemon daemon;
  final String why;
  final ScheduleRow? row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          "The consolidations didn't load: $why",
          style: theme.ui(theme.t.crashed),
        ),
        const SizedBox(height: 8),
        Align(
          alignment: Alignment.centerLeft,
          child: LinkText('Try again', onTap: daemon.fetchDreams),
        ),
        if (daemon.schedulesListed.value)
          for (final w in dreamRowWarnings(daemon, row)) _Warning(w),
      ],
    );
  }
}

class _Card extends StatelessWidget {
  const new({
    required this.daemon,
    required this.chat,
    required this.dreams,
    required this.row,
  });

  final Daemon daemon;
  final ChatState chat;
  final DreamsState dreams;
  final ScheduleRow? row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final last = dreams.last;
    final dreaming = row?.running != null;
    final warnings = <DreamWarning>[
      if (last != null)
        for (final w in runWarnings(last))
          (
            words: w,
            tone: w == newRulesWords ? ScheduleTone.plain : ScheduleTone.needs,
            action: w == chatChangedWords
                ? Button(
                    label: 'Restore',
                    runningLabel: 'Restore',
                    onPressed: () =>
                        daemon.restoreAssistantFile(RestoreWhat.chat, last.run),
                  )
                : null,
          ),
      ...dreamRowWarnings(daemon, row),
    ];
    final secondary = theme.ui(t.textSecondary);
    final untidied = untidiedRun(row, last);
    // Counts of an earlier tidy than the run the head names say when.
    final at = last == null ? null : dreamAt(last);
    final earlier =
        untidied != null &&
        at != null &&
        at.isBefore((untidied.started ?? untidied.ended)!);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Head(last: last, untidied: untidied),
        // Its counts, then the days it took in a quieter ink.
        if (last != null)
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Wrap(
              spacing: 10,
              children: [
                Text(
                  earlier
                      ? '${tidiedWords(at)}: ${dreamCounts(last)}'
                      : capitalFirst(dreamCounts(last)),
                  style: secondary,
                ),
                if (dreamDays(last).isNotEmpty)
                  Text(dreamDays(last), style: theme.ui(t.textMuted)),
              ],
            ),
          ),
        // The buttons and the line under them come before the lines, so
        // nothing a press changes (the lines struck, a skeleton while the
        // dream runs) moves them.
        const SizedBox(height: 12),
        _Buttons(daemon: daemon, dreams: dreams, row: row),
        ?_underButtons(context),
        const SizedBox(height: 10),
        if (dreaming)
          const DreamLinesLoading()
        else if (last == null)
          Text(noDreamWords(row), style: secondary)
        else if (last.files.isNotEmpty)
          DreamLines(last),
        for (final w in warnings) _Warning(w),
        if (last != null && last.report.trim().isNotEmpty)
          DreamReport(last.report.trim()),
        if (dreams.list.length > 1) EarlierDreams(dreams.list.skip(1).toList()),
      ],
    );
  }

  /// The line under Undo: where a clash put the files, or which dream the
  /// next press steps back when it isn't the one shown.
  Widget? _underButtons(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.textSecondary);
    if (clashed(dreams) case final c?) {
      return Padding(
        padding: const EdgeInsets.only(top: 8),
        child: Wrap(
          spacing: 10,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(clashWords(c.restored), style: theme.ui(theme.t.needs)),
            LinkText(
              'Open in Files',
              onTap: () => showInFiles(chat, c.restored),
            ),
          ],
        ),
      );
    }
    final words =
        nextUndoWords(dreams) ??
        (dreams.last?.undone != null || (dreams.last?.noUndo ?? false)
            ? undoRefused(dreams, dreaming: false)
            : null);
    if (words == null) return null;
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Text(words, style: style),
    );
  }
}

/// "Last consolidation", the Undone chip once it is undone, and at the
/// right when it ran, as it was: "Consolidated today at 09:13" for a run that
/// caught up in the morning, never "last night" ([tidiedWords]); "Failed
/// today at 03:04" when the newest run is [untidied] ([untidiedWords]).
class _Head extends StatelessWidget {
  const new({required this.last, required this.untidied});

  final DreamRow? last;
  final ScheduleRunRow? untidied;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final last = this.last;
    final at = last == null ? null : dreamAt(last);
    final when = switch (untidied) {
      final run? => untidiedWords(run),
      null when at != null => tidiedWords(at),
      null => '',
    };
    // As high as the Undone chip, which comes and goes.
    return SizedBox(
      height: 24,
      child: Row(
        children: [
          Text(
            'Last consolidation',
            style: theme.ui(t.text, size: 14, weight: FontWeight.w600),
          ),
          if (last?.undone != null) ...[
            const SizedBox(width: 8),
            const NotePill('Undone', tone: NoteTone.done),
          ],
          const SizedBox(width: 12),
          if (when.isNotEmpty)
            Expanded(
              child: Text(
                when,
                textAlign: TextAlign.end,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.textSecondary),
              ),
            ),
        ],
      ),
    );
  }
}

/// One warning: its words in its tone's ink, its action at the end.
class _Warning extends StatelessWidget {
  const new(this.w);

  final DreamWarning w;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final mark = switch (w.tone) {
      ScheduleTone.crashed => Icons.error_outline,
      ScheduleTone.needs => Icons.warning_amber_rounded,
      _ => Icons.info_outline,
    };
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Row(
        children: [
          Icon(mark, size: 15, color: w.tone.ink(t)),
          const SizedBox(width: 8),
          Expanded(child: Text(w.words, style: theme.ui(w.tone.ink(t)))),
          if (w.action case final a?) ...[const SizedBox(width: 12), a],
        ],
      ),
    );
  }
}

/// Undo last consolidation and Consolidate now, where they are in every
/// state: Undo disabled with why while nothing can be undone or the dream
/// runs; Consolidate now held, saying Consolidating… with its spinner,
/// while the dream runs, disabled while its file doesn't read.
class _Buttons extends StatelessWidget {
  const new({required this.daemon, required this.dreams, required this.row});

  final Daemon daemon;
  final DreamsState dreams;
  final ScheduleRow? row;

  Future<void> _undo(BuildContext context) async {
    final toasts = Toasts.maybeOf(context);
    final before = dreams.list.where((d) => d.run == dreams.next).firstOrNull;
    final after = await daemon.undoDream(dreams.next);
    // A clash says so on the card, under the button.
    if (after.undone != null && before != null) {
      showToast(toasts, undidWords(before, kept: after.kept), icon: Icons.undo);
    }
  }

  @override
  Widget build(BuildContext context) {
    final row = this.row;
    final dreaming = row?.running != null;
    final refused = undoRefused(dreams, dreaming: dreaming);
    final broken = row == null || row.problem.isNotEmpty;
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        Button(
          label: 'Undo last consolidation',
          runningLabel: 'Undo last consolidation',
          icon: Icons.undo,
          tooltip: refused ?? '',
          onPressed: refused != null ? null : () => _undo(context),
        ),
        Button(
          label: 'Consolidate now',
          runningLabel: 'Consolidating…',
          running: dreaming,
          held: true,
          tooltip: broken ? 'Fix schedules/dream.md first' : '',
          onPressed: dreaming || broken
              ? null
              : () => daemon.runScheduleNow(row.file),
        ),
      ],
    );
  }
}
