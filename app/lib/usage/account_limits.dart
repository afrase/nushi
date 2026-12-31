import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The account limits as the daemon last told them (GetAccountLimits, ADR
/// 0183), the Mac's only. What shows them listens, and calls [refresh] as
/// it opens and each minute while it shows. That asks no agent by itself:
/// the daemon knows when what it has is old. Its `limits_changed` has them
/// read again while anything listens ([changed]). Listeners are told only of
/// an answer unlike the last.
class AccountLimitsWatch extends ChangeNotifier {
  new(this.daemon);

  final Daemon daemon;

  /// Each installed agent that can say its account's limits, in the app's
  /// order. Empty until the first answer, and with a daemon that can't
  /// tell them ([accountLimitsApi]).
  List<AccountLimits> agents = const [];

  int _asks = 0;
  bool _disposed = false;

  /// The daemon's word that they changed, or that it may have been missed.
  void changed() {
    if (hasListeners) unawaited(refresh());
  }

  /// Reads what the daemon knows now. When that fails, the last answer
  /// stays: each limit says until when it counts ([AccountLimitAt.at]).
  Future<void> refresh() async {
    if (daemon.remote || daemon.daemonApi < accountLimitsApi) return;
    final ask = ++_asks;
    try {
      final got = await daemon.client.getAccountLimits(
        GetAccountLimitsRequest(),
      );
      if (_disposed || ask != _asks || listEquals(agents, got.agents)) return;
      agents = got.agents;
      notifyListeners();
    } on Object {
      // The next minute's asks again.
    }
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}

/// How an account limit stands at a moment.
enum LimitStanding {
  /// The agent said neither a figure nor a word on it.
  unknown,
  ok,

  /// Near the limit, by its figure or its agent's own warning.
  near,

  /// It stops the user.
  reached,

  /// Seen too long ago to say how it stands now: its figure is an old one.
  stale,

  /// Its window is over, and nobody has said how the next one stands: what
  /// was used of it says nothing now, and the next isn't known to be at 0.
  over,
}

extension AccountLimitAt on AccountLimit {
  /// How this limit stands at [now]. It goes by the clock, as a window
  /// ends and a figure ages with no word of the daemon's: what shows it
  /// asks again each minute.
  LimitStanding at(DateTime now) {
    final ms = now.millisecondsSinceEpoch;
    if (resetsAt > 0 && resetsAt <= ms) return LimitStanding.over;
    if (staleAt <= ms) return LimitStanding.stale;
    return switch (level) {
      AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_OK => LimitStanding.ok,
      AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_NEAR => LimitStanding.near,
      AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_REACHED => LimitStanding.reached,
      _ => LimitStanding.unknown,
    };
  }
}
