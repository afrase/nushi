import 'dart:async';

import 'package:flutter/foundation.dart';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/settings.dart' show recentModels;

/// The values picked in a chat's mode, model and effort pills whose call
/// is still asked (ADR 0153): SetConfigOption answers nothing, so a pill
/// shows its pick at once, from the press until the call returns; then
/// until the daemon's value moves or [Waits.handover] has passed,
/// whichever is first (its event may come just after the answer, so the
/// old value doesn't flash back; an agent that kept or changed the value
/// sends none, and its value shows once the wait is over); then the
/// daemon's value shows. A failure puts back what the daemon says; of two
/// picks of one option the later shows, whatever the earlier's call does
/// meanwhile. The daemon's value is the change that waits for the chat
/// (`ConfigOption.pending`, API 183) where one does: a pick then shows as
/// the waiting value it becomes (the option's current value cancels it),
/// and once the daemon says the pick waits, the daemon's word shows.
class ConfigPicks extends ChangeNotifier {
  /// Picks for the options its argument gives, as the daemon says them
  /// now.
  new(this._daemon);

  /// [chat]'s, kept until [forget].
  factory of(ChatState chat) => _of[chat] ??= ConfigPicks(() => chat.config);
  static final _of = Expando<ConfigPicks>('config picks');

  /// Ends [chat]'s, if it has one: its waits cancelled (the chat is gone).
  static void forget(ChatState chat) {
    _of[chat]?.dispose();
    _of[chat] = null;
  }

  final List<ConfigOption> Function() _daemon;
  final _picks = <String, _Pick>{};
  bool _disposed = false;

  // Recents are shared by chats. Overlapping changes can finish in either
  // order, so remember the order of the presses, but only after success.
  static final ValueNotifier<int> _next = runValue(0);
  static final Map<String, int> _confirmed = runMap();

  static void _remember(String value, int order) {
    if ((_confirmed[value] ?? 0) > order) return;
    _confirmed[value] = order;
    final others = recentModels.value.where((v) => v != value).toList();
    final ahead = others.takeWhile((v) => (_confirmed[v] ?? 0) > order);
    others.insert(ahead.length, value);
    recentModels.value = others.take(20).toList();
    _confirmed.removeWhere((v, _) => !recentModels.value.contains(v));
  }

  /// Picks [value] of option [id] through [call]: shown at once, until the
  /// call returns and then as long as this class says; a failure takes it
  /// back and is [call]'s to show.
  Future<void> pick(
    String id,
    String value,
    Future<void> Function() call, {
    bool model = false,
  }) async {
    final order = model ? ++_next.value : null;
    _picks[id]?.wait?.cancel();
    final p = _picks[id] = _Pick(value);
    notifyListeners();
    try {
      await call();
    } on Object {
      _drop(id, p);
      rethrow;
    }
    if (order != null) _remember(value, order);
    if (_disposed || _picks[id] != p) return;
    // Returned: it shows until the daemon's value moves from what it is
    // now, or the wait is over.
    p
      ..returned = true
      ..daemonHad = _daemon().where((o) => o.id == id).firstOrNull?.bound
      ..wait = Timer(Waits.handover, () => _drop(id, p));
  }

  void _drop(String id, _Pick p) {
    p.wait?.cancel();
    if (_disposed || _picks[id] != p) return;
    _picks.remove(id);
    notifyListeners();
  }

  /// [options] as the pills show them: each with its pick in its current
  /// value's place while that holds.
  List<ConfigOption> shown(List<ConfigOption> options) {
    if (_picks.isEmpty) return options;
    final shown = <ConfigOption>[];
    for (final o in options) {
      final p = _picks[o.id];
      if (p != null &&
          (p.returned && o.bound != p.daemonHad ||
              o.pending.isNotEmpty && o.pending == p.value)) {
        // The daemon spoke since the call returned, or says the pick
        // waits: it wins. Dropped here, as it's built; nothing else needs
        // telling.
        p.wait?.cancel();
        _picks.remove(o.id);
      }
      shown.add(switch (_picks[o.id]) {
        null => o,
        // A change waits: the pick replaces it, or cancels it.
        final p when o.pending.isNotEmpty =>
          o.deepCopy()..pending = p.value == o.current ? '' : p.value,
        final p => o.deepCopy()..current = p.value,
      });
    }
    return shown;
  }

  @override
  void dispose() {
    _disposed = true;
    for (final p in _picks.values) {
      p.wait?.cancel();
    }
    _picks.clear();
    super.dispose();
  }
}

/// An option's value as the daemon will have it: the change that waits,
/// else its current value.
extension on ConfigOption {
  String get bound => pending.isEmpty ? current : pending;
}

class _Pick {
  new(this.value);

  final String value;

  /// Whether its call has returned, the daemon's value then, and the
  /// most it waits after for the daemon to say it.
  bool returned = false;
  String? daemonHad;
  Timer? wait;
}
