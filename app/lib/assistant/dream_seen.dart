import 'dart:math';

import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/dream_card.dart'
    show dreamRowWarnings, notTidied;
import 'package:nushi/assistant/dream_words.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart' show dreamSeen;

// The dream's one upfront sign (ADR 0168's amendment of 2026-12-15): a dot
// on the Memory tab when its newest run failed, stalled, or warns of
// something that wants a look, until the Memory page's Last consolidation
// has shown it (amended 2026-12-17). The runs seen are kept across launches
// in `dreamSeen` (`app.json`), a few of them, so a flag seen before stays
// seen when it is the newest again (a failure seen, then a night with
// nothing to dream, leaves an older warning the newest); the page says it
// saw one in one line (SeesDreams), the header and the Last consolidation's
// entry ask dreamDot.

/// A dream run that wants a look: its key (which run, and why), what
/// the Memory tab's tooltip says of it, and the dot's tone.
typedef DreamFlag = ({String key, String why, ScheduleTone tone});

/// What of the dream wants a look, from its schedule [row] and its newest
/// run kept ([last]): the run going now stalled, the last one failed or
/// stalled, or the newest run's warnings in the needs tone (a large
/// removal, `chat/` changed). New rules are news, not a warning; an
/// ordinary run, an interrupted one (Stop, or Nushi quit) and the dream
/// off give none.
DreamFlag? dreamFlag(ScheduleRow? row, DreamRow? last) {
  final run = row?.running ?? row?.last;
  if (run?.outcome == ScheduleOutcome.stalled) {
    return (
      key: '${run!.id} stalled',
      why: 'The consolidation stalled: no sign of life for a while.',
      tone: ScheduleTone.needs,
    );
  }
  if (run != null &&
      row?.running == null &&
      run.outcome == ScheduleOutcome.failed) {
    return (
      key: '${run.id} failed',
      why: run.note.isEmpty
          ? 'The last consolidation failed.'
          : 'The last consolidation failed: ${run.note}',
      tone: ScheduleTone.crashed,
    );
  }
  if (last == null) return null;
  for (final w in runWarnings(last)) {
    if (w == newRulesWords) continue;
    return (key: 'dream ${last.run}', why: w, tone: ScheduleTone.needs);
  }
  return null;
}

/// [daemon]'s dream flag as it stands.
DreamFlag? dreamFlagOf(Daemon daemon) => dreamFlag(
  daemon.schedules.value.where((r) => r.dream).firstOrNull,
  daemon.dreams.value?.last,
);

/// The Memory tab's dot, and the Last consolidation's: the dream's flag
/// while the Last consolidation hasn't shown it; null for none.
DreamFlag? dreamDot(Daemon daemon) => switch (dreamFlagOf(daemon)) {
  final f? when !dreamSeen.value.contains(f.key) => f,
  _ => null,
};

/// Why the dream doesn't tidy memory, and the tone it is said in: its file
/// turned off (muted: a choice), missing (needs) or not reading (crashed),
/// as the Last consolidation's card warns ([dreamRowWarnings]); null while
/// it runs, and until the schedules are listed. The Last consolidation's
/// entry says "Off" for it: no dot, since the dream off is no flag to see,
/// but the page opens on a file and the card's warning is behind the entry.
({String why, ScheduleTone tone})? dreamOff(Daemon daemon) {
  if (!daemon.schedulesListed.value) return null;
  final row = daemon.schedules.value.where((r) => r.dream).firstOrNull;
  if (row == null) {
    return (
      why: '$notTidied: schedules/dream.md is missing.',
      tone: ScheduleTone.needs,
    );
  }
  if (row.problem.isNotEmpty) {
    return (why: row.problem, tone: ScheduleTone.crashed);
  }
  if (!row.on) {
    return (
      why: '$notTidied: the consolidation is off.',
      tone: ScheduleTone.muted,
    );
  }
  return null;
}

/// Keeps each dream flag seen while the Memory page shows the Last
/// consolidation: made as it is picked, disposed as another pick or the
/// page's going hides it. A run that fails while it shows is seen there
/// too.
final class SeesDreams {
  new(this.daemon) {
    _on.addListener(_see);
    // After the frame: the header that draws the dot builds in it.
    WidgetsBinding.instance.addPostFrameCallback((_) => _see());
  }

  final Daemon daemon;
  late final _on = Listenable.merge([daemon.schedules, daemon.dreams]);
  bool _gone = false;

  void _see() {
    if (_gone) return;
    if (dreamFlagOf(daemon) case final f?
        when !dreamSeen.value.contains(f.key)) {
      final seen = [...dreamSeen.value, f.key];
      dreamSeen.value = seen.sublist(max(0, seen.length - keptSeen));
    }
  }

  /// How many seen runs are kept: more than a run of flags can bring back.
  static const keptSeen = 8;

  void dispose() {
    _gone = true;
    _on.removeListener(_see);
  }
}
