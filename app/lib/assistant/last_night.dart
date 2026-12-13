import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dream_words.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// What Last night says while the dream doesn't run: its file is off,
/// missing or doesn't read.
const notTidied = 'Memory is not tidied';

/// The most of a dream's report the card shows; the rest is in the chat's
/// home and its history.
const _reportLines = 8;

/// When the dream ran, after "The dream ran": "at 03:04" since yesterday,
/// else "on Mon 03:04" or "on Fri 4 Dec".
String dreamedWhen(DateTime at, [DateTime? now]) {
  final n = now ?? clock();
  return n.difference(at) < const Duration(hours: 24)
      ? 'at ${clockWords(at)}'
      : 'on ${pastWords(at, n)}';
}

/// What Last night says of the dream in [rows]: its run going now, how
/// its last one ended and when, or that memory isn't tidied; null for a
/// dream that hasn't run yet.
ScheduleSaid? lastNightWords(List<ScheduleRow> rows, [DateTime? now]) {
  final dream = rows.where((r) => r.dream).firstOrNull;
  if (dream == null || !dream.on || dream.problem.isNotEmpty) {
    return (words: notTidied, tone: ScheduleTone.muted);
  }
  if (dream.running case final run?) {
    return runningWords(run, now: now, dream: true);
  }
  final last = dream.last;
  if (last == null) return null;
  final at = last.started ?? last.due ?? last.ended;
  final when = at == null ? '' : ' ${dreamedWhen(at, now)}';
  String why(String base) => last.note.isEmpty ? base : '$base: ${last.note}';
  return switch (last.outcome) {
    ScheduleOutcome.failed => (
      words: why('Failed'),
      tone: ScheduleTone.crashed,
    ),
    ScheduleOutcome.interrupted => (
      words: why('Interrupted'),
      tone: ScheduleTone.needs,
    ),
    ScheduleOutcome.stalled => (words: 'Stalled', tone: ScheduleTone.needs),
    ScheduleOutcome.nothing => (
      words: 'The dream ran$when: nothing to dream.',
      tone: ScheduleTone.plain,
    ),
    _ => (words: 'The dream ran$when.', tone: ScheduleTone.plain),
  };
}

/// Today's Last night card (ADR 0168): the last dream's time and its
/// report, the dream going now, "Stalled" or "Failed:" and its error; "Memory
/// is not tidied" while the dream is off (with Turn on) or its file is
/// missing or doesn't read. From beta 2 the newest run's counts and its
/// warnings (spec 7.6), a line each, and **See or undo in Memory**.
/// Skeleton lines until the daemon has listed the schedules.
PanelWidget lastNight(Daemon daemon) {
  const title = 'Last night';
  if (!daemon.schedulesListed.value) {
    return const PanelWidget(title: title, rows: [(null, _Loading())]);
  }
  final rows = daemon.schedules.value;
  final said = lastNightWords(rows);
  if (said == null) {
    return const PanelWidget(title: title, rows: [], note: 'No dream yet');
  }
  final dream = rows.where((r) => r.dream).firstOrNull;
  if (said.words == notTidied) {
    // Off, it turns on here (spec 3.5); a missing or broken file is the
    // assistant's or the user's to put back.
    if (dream == null || dream.problem.isNotEmpty) {
      return const PanelWidget(title: title, rows: [], note: notTidied);
    }
    return PanelWidget(
      title: title,
      rows: [(null, _TurnOn(daemon: daemon, dream: dream))],
    );
  }
  if (dream == null) return const PanelWidget(title: title, rows: []);
  final report = dream.running == null ? dream.last?.report.trim() ?? '' : '';
  // Beta 2's dream runs: the newest one's counts and warnings, and the
  // way to its lines and Undo, once the run has ended.
  final run = dream.running == null
      ? runOfLast(daemon.dreams.value?.last, dream.last)
      : null;
  return PanelWidget(
    title: title,
    rows: [
      (null, _Line(said)),
      if (run != null) ...[
        (null, _Counts(run)),
        for (final w in runWarnings(run))
          (null, _Line((words: w, tone: _toneOf(w)))),
      ],
      if (report.isNotEmpty) (null, _Report(report)),
      if (run != null) (null, _ToMemory(daemon: daemon)),
    ],
  );
}

/// [run], the newest dream run kept, when it is the dream row's [last]
/// run's own: its last turn ended once that run had started. A night
/// with nothing to dream, or one that failed before changing anything,
/// keeps no run, so the one before it would show as its; null then.
DreamRow? runOfLast(DreamRow? run, ScheduleRunRow? last) {
  final ran = run?.ended ?? run?.started;
  final began = last?.started ?? last?.due;
  if (ran == null || began == null) return null;
  return ran.isBefore(began) ? null : run;
}

/// A run warning's ink: new rules are news, the rest want a look.
ScheduleTone _toneOf(String warning) =>
    warning == newRulesWords ? ScheduleTone.plain : ScheduleTone.needs;

/// The run's counts: "2 added, 1 removed", "Nothing changed", and
/// "undone" once Undo stepped it back.
class _Counts extends StatelessWidget {
  const new(this.run);

  final DreamRow run;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final words = [
      capitalFirst(dreamCounts(run)),
      if (run.undone != null) 'undone',
    ].join(', ');
    return Text(words, style: theme.ui(theme.t.textSecondary));
  }
}

/// **See or undo in Memory**: the Memory page, with the run's lines and
/// Undo.
class _ToMemory extends StatelessWidget {
  const new({required this.daemon});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.centerLeft,
    child: LinkText(
      seeInMemory,
      onTap: () => daemon.go(const AssistantPlace(AssistantPage.memory)),
    ),
  );
}

/// Last night's link to the Memory page.
const seeInMemory = 'See or undo in Memory';

/// "Memory is not tidied" and Turn on, for a dream that's off.
class _TurnOn extends StatelessWidget {
  const new({required this.daemon, required this.dream});

  final Daemon daemon;
  final ScheduleRow dream;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Row(
      children: [
        Expanded(child: Text(notTidied, style: theme.ui(theme.t.textMuted))),
        const SizedBox(width: 12),
        Button(
          label: 'Turn on',
          runningLabel: 'Turn on',
          onPressed: () => daemon.setScheduleOn(dream.file, on: true),
        ),
      ],
    );
  }
}

/// The card's first line, in its tone's ink.
class _Line extends StatelessWidget {
  const new(this.said);

  final ScheduleSaid said;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(said.words, style: theme.ui(said.tone.ink(theme.t)));
  }
}

/// The dream's own last reply, as it said it.
class _Report extends StatelessWidget {
  const new(this.report);

  final String report;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(
      report,
      maxLines: _reportLines,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(theme.t.textSecondary, size: PanelType.detail),
    );
  }
}

/// Two lines' shapes while the daemon lists the schedules.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => const Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        Skeleton.line(widthFactor: 0.8),
        Skeleton.line(widthFactor: 0.6),
      ],
    ),
  );
}
