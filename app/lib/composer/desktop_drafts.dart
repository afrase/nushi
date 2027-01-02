import 'dart:async';
import 'dart:io' show FileSystemException;

import 'package:flutter/foundation.dart';
import 'package:nushi/app_log.dart';
import 'package:nushi/composer/first_send.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/motion/motion.dart';

/// The operation that still needs a retry for a local draft.
enum LocalDraftFailure { save, discard }

/// Keeps drafts open before a chat exists (ADR 0062). The desktop app owns
/// one instance across view changes and daemon reconnects.
final class DesktopDrafts {
  /// Uses [dataDir] for storage. Call [load] to restore saved drafts.
  new(String dataDir, {this.delay = Waits.save})
    : _store = LocalDrafts(dataDir);

  /// How long each nonempty draft waits after its last change before saving.
  final Duration delay;
  final LocalDrafts _store;
  final _held = <String, _Held>{};

  /// Open drafts, including empty ones. Listen to each draft for edits.
  ValueListenable<List<LocalDraft>> get drafts => _drafts;
  final _drafts = ValueNotifier<List<LocalDraft>>(const []);

  /// IDs of records the store could not restore. A missing image alone
  /// does not prevent recovery.
  ValueListenable<List<String>> get unread => _unread;
  final _unread = ValueNotifier<List<String>>(const []);

  /// Whether the last attempt to list saved drafts failed.
  ValueListenable<bool> get loadFailed => _loadFailed;
  final _loadFailed = ValueNotifier<bool>(false);

  /// Failed saves and discards by local ID, including failures during cleanup.
  ValueListenable<Map<String, LocalDraftFailure>> get failed => _failed;
  final _failed = ValueNotifier<Map<String, LocalDraftFailure>>(const {});

  /// Opens an empty draft in memory. Clearing it later removes the saved
  /// copy immediately but keeps the draft open. While a first Send is
  /// pending, clearing it keeps the record and the Send's snapshot.
  LocalDraft create() {
    final draft = _store.create();
    _hold(draft);
    _list();
    return draft;
  }

  /// Saves the draft and its first Send together before returning the snapshot.
  /// Returns null if the draft is ineligible, a Send is already pending or
  /// the write fails. Check [failed] for write failures. Sends nothing.
  FirstSend? prepare(LocalDraft draft) {
    final held = _openHeld(draft);
    if (held == null) return null;
    final FirstSend? send;
    try {
      send = _store.prepare(draft);
    } on Object catch (e) {
      _notWritten(held, e);
      return null;
    }
    if (send != null) _written(held);
    return send;
  }

  /// Removes the pending snapshot only if [requestId] matches. Keeps later
  /// edits. Returns false if the request does not match or the write fails.
  ///
  /// This never clears the message. To clear one that was sent, do it before
  /// this call, or a crash in between can restore it with no Send pending.
  bool resolve(LocalDraft draft, String requestId) {
    final held = _openHeld(draft);
    if (held == null) return false;
    try {
      if (!_store.resolve(draft, requestId)) return false;
    } on Object catch (e) {
      _notWritten(held, e);
      // Gone if only the cleanup after it failed, which a flush retries.
      return draft.pendingSend == null;
    }
    _written(held);
    return true;
  }

  // Null for a draft discarded, or another store's.
  _Held? _openHeld(LocalDraft draft) {
    final held = _held[draft.id];
    return held != null && identical(held.draft, draft) && !held.discarding
        ? held
        : null;
  }

  /// Cancels the pending save and closes [draft] even if deletion fails.
  /// A later [flush] retries the deletion, not the save. Does nothing while
  /// a first Send is pending: the draft stays open and saved.
  void discard(LocalDraft draft) {
    final held = _held[draft.id];
    if (held == null || !identical(held.draft, draft)) {
      // Gone already, or another store's, which this refuses.
      _store.discard(draft);
      return;
    }
    if (draft.pendingSend != null) return;
    draft.removeListener(held.changed);
    held
      ..discarding = true
      ..pending = true;
    _write(held);
    _list();
  }

  /// Tries all pending saves and discards now. Failures stay pending in
  /// [failed] and do not prevent the app from quitting.
  void flush() {
    for (final held in [..._held.values]) {
      if (held.pending) _write(held);
    }
  }

  /// Always rescans for saved drafts, then calls [flush].
  void retry() {
    // Always: a folder that can't be entered looks like one with no record,
    // so nothing here says it was missed.
    load();
    flush();
  }

  /// Restores saved drafts after the first frame or on [retry].
  /// Keeps open drafts and their edits without rereading their images.
  void load() {
    final LoadedDrafts loaded;
    try {
      loaded = _store.load();
    } on Object catch (e) {
      if (!_loadFailed.value) {
        appLog.warn('Could not list local drafts', {'err': _code(e)});
      }
      _loadFailed.value = true;
      return;
    }
    _loadFailed.value = false;
    for (final draft in loaded.drafts) {
      if (!_held.containsKey(draft.id)) _hold(draft).stored = true;
    }
    _list();
    if (listEquals(_unread.value, loaded.unread)) return;
    _unread.value = List.unmodifiable(loaded.unread);
    if (loaded.unread.isEmpty) return;
    appLog.warn('Could not restore some local drafts', {
      'count': '${loaded.unread.length}',
      'ids': loaded.unread.join(' '),
    });
  }

  _Held _hold(LocalDraft draft) {
    final held = _Held(draft);
    held.changed = () => _changed(held);
    draft.addListener(held.changed);
    return _held[draft.id] = held;
  }

  void _list() {
    final now = [
      for (final held in _held.values)
        if (!held.discarding) held.draft,
    ];
    if (!listEquals(_drafts.value, now)) _drafts.value = List.unmodifiable(now);
  }

  void _changed(_Held held) {
    held.timer?.cancel();
    final empty = held.draft.isEmpty;
    held.pending = !empty || held.stored;
    if (!held.pending) return;
    if (empty) {
      _write(held); // off the disk now, not after a crash
    } else {
      held.timer = Timer(delay, () => _write(held));
    }
  }

  // Saves or discards the draft as it is now. One that fails stays pending
  // for the next change, flush or retry.
  void _write(_Held held) {
    try {
      held.discarding ? _store.discard(held.draft) : _store.save(held.draft);
    } on Object catch (e) {
      return _notWritten(held, e);
    }
    _written(held);
  }

  void _notWritten(_Held held, Object e) {
    held.timer?.cancel();
    held
      ..pending = true
      ..stored = true; // even a save that fails can leave an image
    final id = held.draft.id;
    final failure = held.discarding
        ? LocalDraftFailure.discard
        : LocalDraftFailure.save;
    if (_failed.value[id] == failure) return;
    appLog.warn('Could not ${failure.name} the local draft', {
      'draft': id,
      'err': _code(e),
    });
    _failed.value = Map.unmodifiable({..._failed.value, id: failure});
  }

  void _written(_Held held) {
    held.timer?.cancel();
    final _Held(:draft, :discarding) = held;
    final id = draft.id;
    held
      ..pending = false
      ..stored = !draft.isEmpty || draft.pendingSend != null;
    if (discarding) _held.remove(id);
    if (_failed.value.containsKey(id)) {
      _failed.value = Map.unmodifiable({..._failed.value}..remove(id));
    }
  }

  // An error's own text can name the user's folders or quote a draft.
  static String _code(Object e) => switch (e) {
    FileSystemException(:final osError?) => 'os ${osError.errorCode}',
    FileSystemException() => 'refused',
    ArgumentError() => 'unsupported',
    _ => 'unexpected',
  };

  /// Stops timers and listeners without saving, to simulate a restart.
  @visibleForTesting
  void close() {
    for (final held in _held.values) {
      held.timer?.cancel();
      held.draft.removeListener(held.changed);
    }
  }
}

class _Held {
  new(this.draft);

  final LocalDraft draft;
  late final VoidCallback changed;
  Timer? timer;

  // Changed, or discarded, since the disk last took it.
  bool pending = false;

  // The disk may have something of it.
  bool stored = false;
  bool discarding = false;
}
