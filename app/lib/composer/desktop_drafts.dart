import 'dart:async';
import 'dart:io' show FileSystemException;

import 'package:flutter/foundation.dart';
import 'package:nushi/app_log.dart';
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
  /// copy immediately but keeps the draft open.
  LocalDraft create() {
    final draft = _store.create();
    _hold(draft);
    _list();
    return draft;
  }

  /// Cancels the pending save and closes [draft] even if deletion fails.
  /// A later [flush] retries the deletion, not the save.
  void discard(LocalDraft draft) {
    final held = _held[draft.id];
    if (held == null || !identical(held.draft, draft)) {
      // Gone already, or another store's, which this refuses.
      _store.discard(draft);
      return;
    }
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
    held.timer?.cancel();
    final _Held(:draft, :discarding) = held;
    final id = draft.id;
    try {
      if (discarding) {
        _store.discard(draft);
      } else {
        held.stored = true; // even a save that fails can leave an image
        _store.save(draft);
      }
    } on Object catch (e) {
      final failure = discarding
          ? LocalDraftFailure.discard
          : LocalDraftFailure.save;
      if (_failed.value[id] == failure) return;
      appLog.warn('Could not ${failure.name} the local draft', {
        'draft': id,
        'err': _code(e),
      });
      _failed.value = Map.unmodifiable({..._failed.value, id: failure});
      return;
    }
    held
      ..pending = false
      ..stored = !draft.isEmpty;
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
