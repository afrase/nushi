import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart' show Code, ConnectException;
import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';
import 'package:nushi/app_log.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/errors.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_json.dart';

/// The daemon's API with the settings file's calls (`WatchSettings`,
/// `EditSettings`; ADR 0166): an older daemon keeps the app on `app.json`
/// alone, as before.
const settingsFileApi = 167;

/// The daemon's API that knows the settings added to the file on
/// 2026-12-15 ([settingsOfMoreApi]): an older one refuses each as a key it
/// doesn't know, so with one of those they stay as before, the app's in
/// `app.json` alone, and their rows show no marks.
const settingsMoreApi = 177;

/// The daemon's API that knows every preference as a setting of the file
/// (2026-12-16, [settingsOfAllApi]): with an older one they stay as
/// [settingsMoreApi]'s do with one older than it.
const settingsAllApi = 179;

/// The daemon's API that knows `chats.agentsMessageChats`, agents
/// messaging other chats and starting chats (ADR 0170,
/// [settingsOfAgentChatsApi]).
const agentChatsApi = 180;

/// How long after a row's last change it is written into the file, as
/// VS Code's Settings editor waits for a simple value
/// (`SETTING_UPDATE_FAST_DEBOUNCE`): a burst of changes is one edit.
// design: VS Code's wait before a write, no motion
const settingsWriteAfter = Duration(milliseconds: 200);

/// How long after the last key text typed in a field is written, as VS
/// Code waits for a complex value (`SETTING_UPDATE_SLOW_DEBOUNCE`).
const settingsWriteAfterTyping = Duration(seconds: 1);

/// Something about the settings file to say in a toast, with a button
/// that opens the file at its `path`; `broken` when it says the file
/// doesn't read, which [SettingsFileLink.mended] takes back.
typedef SettingsNotice = ({String text, String path, bool broken});

/// The Mac's link to the settings file, `User/settings.json` (ADR 0166),
/// whose only writer is the daemon: watched from the daemon while it has
/// the calls, the values taken into the app's prefs as they come, and
/// each change of a pref of the file ([appFileSettings]) written there,
/// from a row, a menu or anywhere. The prefs keep their copy in
/// `app.json` as before (the first frame's values, and a downgrade's), so
/// with an older daemon, or none, nothing changes. Its value is the file
/// as the daemon last said; null until it has.
final class SettingsFileLink extends ValueNotifier<SettingsFile?> {
  new(this.daemon) : super(null);

  /// The daemon the file is read and written through.
  final Daemon daemon;

  /// The toasts to show: a file noticed broken, a change it refused.
  Stream<SettingsNotice> get notices => _notices.stream;
  final _notices = StreamController<SettingsNotice>.broadcast();

  /// Each good read after a broken one: the file was fixed, and what said
  /// it was broken goes.
  Stream<void> get mended => _mended.stream;
  final _mended = StreamController<void>.broadcast();

  /// The file's text in Settings' JSON view, kept while the app runs.
  SettingsJson get json => _json ??= SettingsJson(this);
  SettingsJson? _json;

  /// Whether the JSON view shows: it lists the file's problems itself, so
  /// a file newly broken isn't said in a toast over it.
  bool jsonShows = false;

  /// Whether the daemon, as last seen, has the file's text calls: the
  /// JSON view and the rows' Show in settings.json.
  bool get hasText => live && daemon.daemonApi >= settingsJsonApi;

  StreamSubscription<WatchSettingsResponse>? _watch;
  // The newest file's version taken since the watch began ([_newer]); the
  // daemon counts from 1 each run, so each watch starts it again.
  Int64? _seen;
  String? _refusedBy; // the daemon build that has no watch for it
  bool _disposed = false;

  bool _writing = false;
  bool _moving = false;
  Timer? _fast;
  Timer? _slow;

  /// The Mac's link while it runs; none on the phone.
  static SettingsFileLink? get mac => _current;

  /// Starts following the daemon: it watches the file whenever the
  /// daemon answers and has the calls. The Mac's only.
  void start() {
    _current = this;
    _listenToPrefs();
    daemon
      ..addListener(_look)
      ..whenDisposed(_dispose);
    _look();
  }

  /// Whether the file is watched now: the app's settings go through it.
  bool get live => _watch != null && value != null;

  /// Whether the app's settings are the file's, as far as is known yet:
  /// the daemon has the file, or hasn't answered yet (the app's own
  /// bundled daemon has it). Only one older than the file keeps them in
  /// `app.json` alone.
  bool get holdsSettings => daemon.daemonApi == 0 || _capable;

  /// Whether the daemon, as last seen, has the file: a change made while
  /// it's away waits for it.
  bool get _capable => daemon.daemonApi >= settingsFileApi;

  /// Whether the daemon, as last seen, knows setting [id]: one of
  /// [settingsOfMoreApi] needs [settingsMoreApi], one of
  /// [settingsOfAllApi] [settingsAllApi], one of
  /// [settingsOfAgentChatsApi] [agentChatsApi].
  bool knows(String id) {
    final api = daemon.daemonApi;
    if (settingsOfAgentChatsApi.contains(id)) return api >= agentChatsApi;
    if (settingsOfAllApi.contains(id)) return api >= settingsAllApi;
    return api >= settingsMoreApi || !settingsOfMoreApi.contains(id);
  }

  void _look() {
    if (_disposed || _watch != null || !daemon.connected) return;
    if (!_capable) {
      // Changed before it answered, and it has no file: app.json alone.
      _unwritten.clear();
      return;
    }
    if (_refusedBy == daemon.daemonBuild) return;
    _seen = null;
    late final StreamSubscription<WatchSettingsResponse> sub;
    _watch = sub = daemon.client
        .watchSettings(WatchSettingsRequest())
        .listen(
          (m) => _got(m.file),
          onError: (Object e) => _ended(sub, e),
          onDone: () => _ended(sub, null),
        );
  }

  // The watch ended (the daemon went, or restarted): it's watched again
  // once the daemon answers ([_look] on its next change).
  void _ended(StreamSubscription<WatchSettingsResponse> sub, Object? e) {
    if (_watch != sub) return;
    _watch = null;
    if (e is ConnectException && e.code == Code.unimplemented) {
      _refusedBy = daemon.daemonBuild;
    }
  }

  void _got(SettingsFile file) {
    final was = value;
    if (!_newer(file)) return;
    if (file.broken && (was == null || !was.broken)) {
      if (!jsonShows) _say(_broken(file), broken: true);
    } else if (!file.broken && (was?.broken ?? false)) {
      _mended.add(null);
    }
    // The settings added later wait for a good read to move; meanwhile
    // the rest take a broken file's last good values ([_apply]).
    if (!settingsMoved.value || _later.isNotEmpty && !file.broken) {
      unawaited(_move(file));
      return;
    }
    _apply(file);
    // A broken file refuses every change: they wait for a good read.
    if (!file.broken) unawaited(_flush());
  }

  /// The move of the app's changed prefs into the file, once (ADR 0166's
  /// second half): each pref not at its default is sent, only where the
  /// file has no such key at all, so a key written by hand stays; then
  /// it's marked done in `app.json`. Interrupted, or refused by a broken
  /// file, it's made again with the next good read; meanwhile the prefs
  /// keep their own values.
  ///
  /// Made already, it moves only the settings added since
  /// ([settingsAddedLater]), each once, the same way.
  Future<void> _move(SettingsFile file) async {
    if (_moving || file.broken) return;
    _moving = true;
    final only = settingsMoved.value ? _later : null;
    // One changed in this run and not written yet (before the daemon
    // answered, say) isn't moved where missing: [_flush] writes it over
    // the file's value after.
    final moving = [
      for (final s in appFileSettings)
        if ((only == null || only.contains(s.id)) &&
            knows(s.id) &&
            !_unwritten.contains(s.id))
          s,
    ];
    final moved = {for (final s in moving) s.id: s.value};
    final edits = [
      for (final s in moving)
        if (!sameJson(s.value, s.defaultValue))
          SettingsEdit(key: s.id, value: jsonEncode(s.value), ifMissing: true),
    ];
    try {
      final after = edits.isEmpty
          ? file
          : (await daemon.client.editSettings(
              EditSettingsRequest(edits: edits),
            )).file;
      if (_disposed) return;
      // What the move carried needs no other write; a pref changed since
      // still does.
      for (final s in moving) {
        if (sameJson(s.value, moved[s.id])) _written(s.id);
      }
      settingsMoved.value = true;
      settingsMovedLater.value = {
        ...settingsMovedLater.value,
        ...settingsAddedLater.where(knows),
      };
      if (_newer(after)) _apply(after);
      unawaited(_flush());
    } on Object catch (e) {
      appLog.warn('moving the settings into settings.json', {'err': '$e'});
    } finally {
      _moving = false;
    }
  }

  /// The settings added since the first move ([settingsAddedLater]) the
  /// daemon knows and not moved yet.
  Set<String> get _later => settingsAddedLater
      .where(knows)
      .toSet()
      .difference(settingsMovedLater.value);

  /// Gives the prefs the file's values, but those changed here and not
  /// yet written (the file is about to get them). A file never read
  /// since the daemon started (broken all along) gives nothing: the
  /// prefs keep `app.json`'s. Once moved, the file is the prefs' only
  /// source: `app.json` keeps their copy, never read back into the file.
  /// A setting the daemon doesn't know keeps `app.json`'s.
  void _apply(SettingsFile file) {
    if (!file.read) return;
    final later = _later; // not moved yet: they keep app.json's values
    for (final s in appFileSettings) {
      if (_unwritten.contains(s.id) || later.contains(s.id)) continue;
      if (!knows(s.id)) continue;
      _take(s, file);
    }
  }

  /// Gives [s]'s pref the file's value, when it differs from the pref's
  /// as the file has it (a list kept as one line in `app.json` isn't
  /// taken again for its spacing).
  void _take(FileSetting<Object?> s, SettingsFile file) {
    final text = file.values[s.id];
    _put(s, text == null ? null : jsonOrNull(text));
  }

  /// Gives [s]'s pref [json] (null: its default), when it differs, and
  /// keeps it as the value in force ([_inForce]).
  void _put(FileSetting<Object?> s, Object? json) {
    _inForce[s.id] = json ?? s.defaultValue;
    if (sameJson(s.value, json ?? s.defaultValue)) return;
    _applying = true;
    try {
      s.take(json);
    } finally {
      _applying = false;
    }
  }

  /// Writes the pref of [s], changed in the app, as VS Code's Settings
  /// editor writes a change: 200 ms after the last one, or a second after
  /// it for text typed in a field ([settingsWriteAfter]).
  void _changed(FileSetting<Object?> s) {
    if (!live) return; // written once the file is watched again
    final (wait, timer) = s.slow
        ? (settingsWriteAfterTyping, _slow)
        : (settingsWriteAfter, _fast);
    timer?.cancel();
    final next = Timer(wait, () => unawaited(_flush()));
    if (s.slow) {
      _slow = next;
    } else {
      _fast = next;
    }
  }

  /// Writes the changed settings into the file, one edit for all of them,
  /// one edit at a time. Refused (a broken file), they go back
  /// ([_refused]) and a toast says why; the daemon gone, they wait for it.
  Future<void> _flush() async {
    // Changed before the daemon answered, of one that doesn't know them:
    // app.json alone.
    _unwritten.removeWhere((id) => !knows(id));
    if (_writing || _unwritten.isEmpty || !live || !settingsMoved.value) return;
    _writing = true;
    final sent = {
      for (final s in appFileSettings)
        if (_unwritten.contains(s.id)) s.id: s.value,
    };
    try {
      final r = await daemon.client.editSettings(
        EditSettingsRequest(
          edits: [
            for (final MapEntry(:key, :value) in sent.entries)
              SettingsEdit(key: key, value: jsonEncode(value)),
          ],
        ),
      );
      for (final s in appFileSettings) {
        if (sent.containsKey(s.id) && sameJson(s.value, sent[s.id])) {
          _written(s.id);
        }
      }
      if (_newer(r.file)) _apply(r.file);
    } on Object catch (e) {
      if (!daemonGone(e)) _refused(sent.keys.toSet(), e);
    } finally {
      _writing = false;
    }
    // Changed while it was written.
    if (_unwritten.isNotEmpty && live && !_disposed) {
      unawaited(_flush());
    }
  }

  /// A change the daemon refused: each setting changed here goes back to
  /// the file's value, or, the file never read since the daemon started,
  /// to the value in force before the change ([_inForce]), never to a
  /// default; the toast says why.
  void _refused(Set<String> ids, Object e) {
    final file = value;
    for (final s in appFileSettings) {
      if (!ids.contains(s.id)) continue;
      _written(s.id);
      if (file != null && file.read) {
        _take(s, file);
      } else if (_inForce.containsKey(s.id)) {
        _put(s, _inForce[s.id]);
      }
    }
    _say(_refusal(e));
  }

  /// Takes [file] as the file now, unless it's older than one taken
  /// already: an edit's answer can come after the watch said a later
  /// read (another edit's, or a hand edit's), and mustn't set the file or
  /// the prefs back to it. True when taken.
  bool _newer(SettingsFile file) {
    if (_disposed) return false;
    if (_seen case final seen? when file.version < seen) return false;
    _seen = file.version;
    value = file;
    return true;
  }

  /// [id] needs no write now: written, or its change given up.
  void _written(String id) => _unwritten.remove(id);

  /// Sets or resets the daemon's own settings in the file ([changes]: a
  /// value, or null for a reset, by id), as `DaemonSettings`' rows do. A
  /// file that refuses them says so in the toast, and this ends with
  /// [SettingsRefused]; another failure is thrown as it came.
  Future<SettingsFile> edit(Map<String, Object?> changes) async {
    try {
      final r = await daemon.client.editSettings(
        EditSettingsRequest(
          edits: [
            for (final MapEntry(:key, :value) in changes.entries)
              SettingsEdit(key: key, value: jsonEncode(value)),
          ],
        ),
      );
      _newer(r.file);
      return r.file;
    } on ConnectException catch (e) {
      if (e.code != Code.failedPrecondition) rethrow;
      _say(_refusal(e));
      throw const SettingsRefused();
    }
  }

  /// Takes setting [id] out of the file: its default again, as VS Code's
  /// Reset Setting. A file that refuses (broken) says so in the toast, and
  /// this ends with [SettingsRefused].
  Future<void> reset(String id) async {
    try {
      _written(id); // a row's change not yet written goes with it
      final r = await daemon.client.editSettings(
        EditSettingsRequest(edits: [SettingsEdit(key: id)]),
      );
      if (_newer(r.file)) _apply(r.file);
    } on ConnectException catch (e) {
      if (e.code != Code.failedPrecondition) rethrow;
      _say(_refusal(e));
      throw const SettingsRefused();
    }
  }

  /// The file's path, the file made first (empty) when there is none, so
  /// the user's editor or Finder has it to open.
  Future<String> made() async {
    final file = value;
    if (file == null) throw StateError('the settings file is not known yet');
    if (!file.missing) return file.path;
    return (await edit(const {})).path;
  }

  void _say(String text, {bool broken = false}) {
    if (_disposed) return;
    _notices.add((text: text, path: value?.path ?? '', broken: broken));
  }

  void _dispose() {
    _disposed = true;
    _json?.dispose();
    _fast?.cancel();
    _slow?.cancel();
    unawaited(_watch?.cancel());
    _watch = null;
    if (_current == this) _current = null;
    unawaited(_notices.close());
    unawaited(_mended.close());
  }
}

/// A change the settings file refused (it's broken), already said in a
/// toast.
final class SettingsRefused implements Exception {
  const new();
}

/// What makes [file] broken: its first syntax error, or why it can't be
/// read at all (a folder in its place, too large); line 1 with neither.
SettingsProblem brokenProblem(SettingsFile file) => file.problems.firstWhere(
  (p) => p.kind == 'syntax' || p.kind == 'unreadable',
  orElse: () => SettingsProblem(kind: 'syntax', line: 1),
);

/// The start of every sentence that says [file] is broken: "settings.json
/// has an error on line 4", "settings.json can't be read (why)".
String brokenWords(SettingsFile file) {
  final p = brokenProblem(file);
  return p.kind == 'unreadable'
      ? "settings.json can't be read (${p.reason})"
      : 'settings.json has an error on line ${p.line}';
}

/// What a broken [file] says in its toast.
String _broken(SettingsFile file) =>
    '${brokenWords(file)}, so the last good settings are used';

/// What a refused change says: a broken file's words, as the daemon has
/// them ("settings.json has an error on line 4, so it wasn't changed").
String _refusal(Object e) => e is ConnectException ? e.message : errorText(e);

/// The Mac's link, which the prefs' changes go to; none on the phone.
SettingsFileLink? _current;

/// Whether a pref is being given the file's value: no change to write.
bool _applying = false;

/// The settings changed in the app and not yet in the file, by id: one
/// changed while the daemon is away, or before it first answered, is
/// written once the file is watched, over the file's older value.
final Set<String> _unwritten = runSet<String>();

/// Each setting's value in force, by id, as the file's values give it:
/// `app.json`'s at launch, then the file's as read or written. A refused
/// change goes back to it while the file has never read.
final Map<String, Object?> _inForce = runMap<String, Object?>();

/// Each pref of the file tells [_current] it changed: listened to once,
/// for every link the app makes.
bool _prefsHeard = false;

void _listenToPrefs() {
  for (final s in appFileSettings) {
    if (!_unwritten.contains(s.id)) _inForce.putIfAbsent(s.id, () => s.value);
  }
  if (_prefsHeard) return;
  _prefsHeard = true;
  for (final s in appFileSettings) {
    s.pref.addListener(() {
      final link = _current;
      // No link (the phone, or before the daemon's made): app.json alone,
      // as is a change with an older daemon, or one that doesn't know it.
      // One not heard from yet (API 0) may have the file: the change
      // waits, and [SettingsFileLink._look] or [SettingsFileLink._flush]
      // drops it if the daemon turns out not to know it.
      if (_applying ||
          link == null ||
          link.daemon.daemonApi > 0 && (!link._capable || !link.knows(s.id))) {
        return;
      }
      _unwritten.add(s.id);
      link._changed(s);
    });
  }
}
