import 'package:flutter/foundation.dart' show immutable, listEquals;

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The assistant's dream runs as the daemon lists them (`ListDreams`, API
/// 171), for the Memory page and its tab's dot: newest first, and the
/// run the next Undo steps back. `Daemon.dreams` holds it.
@immutable
final class DreamsState {
  const new({this.list = const [], this.next = ''});

  /// [r] as the daemon sends it.
  factory of(ListDreamsResponse r) => DreamsState(
    list: [for (final d in r.dreams) DreamRow.of(d)],
    next: r.next,
  );

  /// The runs, newest first.
  final List<DreamRow> list;

  /// The run the next Undo steps back; empty when none can be.
  final String next;

  /// The newest run, null before the first dream.
  DreamRow? get last => list.firstOrNull;

  @override
  bool operator ==(Object other) =>
      other is DreamsState &&
      other.next == next &&
      listEquals(other.list, list);

  @override
  int get hashCode => Object.hash(next, Object.hashAll(list));
}

/// One dream run, however many turns it took (the daemon's `Dream`).
@immutable
final class DreamRow {
  const new({
    required this.run,
    this.commit = '',
    this.before = '',
    this.started,
    this.ended,
    this.report = '',
    this.days = const [],
    this.files = const [],
    this.added = 0,
    this.removed = 0,
    this.trackedBefore = 0,
    this.chatChanged = false,
    this.newRules = false,
    this.undone,
    this.restored = '',
    this.kept = const [],
    this.noUndo = false,
  });

  /// [d] as the daemon sends it.
  factory of(Dream d) => DreamRow(
    run: d.run,
    commit: d.commit,
    before: d.before,
    started: _time(d.started.toInt()),
    ended: _time(d.ended.toInt()),
    report: d.report,
    days: [...d.days],
    files: [for (final f in d.files) DreamFileRow.of(f)],
    added: d.added,
    removed: d.removed,
    trackedBefore: d.trackedBefore,
    chatChanged: d.chatChanged,
    newRules: d.newRules,
    undone: _time(d.undone.toInt()),
    restored: d.restored,
    kept: [...d.kept],
    noUndo: d.noUndo,
  );

  /// The run's id, what Undo and Restore name.
  final String run;

  /// Its last turn's commit, and the commit before its first.
  final String commit;
  final String before;
  final DateTime? started;
  final DateTime? ended;

  /// Its turns' reports, joined.
  final String report;

  /// The day files it took, by date ("2026-12-13").
  final List<String> days;

  /// The files it changed, `chat/` left out: the newest run's only.
  final List<DreamFileRow> files;

  /// Its changed lines over every tracked file but `chat/`, and those
  /// files' lines before it.
  final int added;
  final int removed;
  final int trackedBefore;

  /// It changed a file of `chat/` beyond Nushi's own appends.
  final bool chatChanged;

  /// It is the first run after the dream's rules changed.
  final bool newRules;

  /// When Undo stepped it back; null while it is in place.
  final DateTime? undone;

  /// The folder a clashing Undo put the files from before it in
  /// ("restored/2026-12-14-3f9a0c1e"); empty when none.
  final String restored;

  /// The files it added that changed since, which its Undo left in
  /// place ("memory/garden.md"): only in Undo's answer.
  final List<String> kept;

  /// Undo was refused for it: a chat took a turn while it ran and it only
  /// added files, which stay. Undo isn't offered for it again.
  final bool noUndo;

  @override
  bool operator ==(Object other) =>
      other is DreamRow &&
      other.run == run &&
      other.commit == commit &&
      other.before == before &&
      other.started == started &&
      other.ended == ended &&
      other.report == report &&
      listEquals(other.days, days) &&
      listEquals(other.files, files) &&
      other.added == added &&
      other.removed == removed &&
      other.trackedBefore == trackedBefore &&
      other.chatChanged == chatChanged &&
      other.newRules == newRules &&
      other.undone == undone &&
      other.restored == restored &&
      listEquals(other.kept, kept) &&
      other.noUndo == noUndo;

  @override
  int get hashCode => Object.hash(
    run,
    commit,
    before,
    started,
    ended,
    report,
    Object.hashAll(days),
    Object.hashAll(files),
    added,
    removed,
    trackedBefore,
    chatChanged,
    newRules,
    undone,
    restored,
    Object.hashAll(kept),
    noUndo,
  );
}

/// One file a dream run changed, with its diff's lines (the daemon's
/// `DreamFile`): at most 200 a run, each cut to 400 bytes.
@immutable
final class DreamFileRow {
  const new({
    required this.path,
    this.added = const [],
    this.removed = const [],
    this.more = 0,
  });

  /// [f] as the daemon sends it.
  factory of(DreamFile f) => DreamFileRow(
    path: f.path,
    added: [...f.added],
    removed: [...f.removed],
    more: f.more,
  );

  /// Its path in the home ("memory/people.md").
  final String path;
  final List<String> added;
  final List<String> removed;

  /// The lines left out.
  final int more;

  @override
  bool operator ==(Object other) =>
      other is DreamFileRow &&
      other.path == path &&
      other.more == more &&
      listEquals(other.added, added) &&
      listEquals(other.removed, removed);

  @override
  int get hashCode =>
      Object.hash(path, more, Object.hashAll(added), Object.hashAll(removed));
}

/// What `Daemon.restoreAssistantFile` brings back (the daemon's
/// `RestoreAssistantFileRequest.what`).
enum RestoreWhat {
  /// `schedules/dream.md`, from the newest version that reads.
  dream,

  /// The day files of `chat/` a dream run changed.
  chat,
}

/// A time the daemon sends in Unix milliseconds; null for 0, none.
DateTime? _time(int ms) =>
    ms == 0 ? null : DateTime.fromMillisecondsSinceEpoch(ms);
