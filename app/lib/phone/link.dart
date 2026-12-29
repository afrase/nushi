import 'dart:async';
import 'dart:math';

import 'package:connectrpc/connect.dart' as connect;
import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:flutter/foundation.dart';
import 'package:nushi/daemon/daemon.dart';

/// What the phone can tell while a reply is late. The wait alone doesn't
/// say how fast the network is or whether the relay is down.
enum LinkDelay { connecting, waiting, transferring }

/// Keeps the phone's link to the Mac up (ADR 0054). While it answers, a
/// ping every 15 s (which also keeps the relay's connection alive: a
/// browser can't send WebSocket pings, and the relay ends a link silent
/// 90 s). When a ping goes unanswered the channel is dropped (a phone that
/// slept may hold a socket the network already dropped) and tried again
/// after 1 s, then twice as long each time up to 30 s; at once when the
/// page shows again, the network comes back, or on Try again. What the
/// screen shows is fetched again once it's back (Daemon.relink). A ping
/// late behind a large upload on a slow uplink isn't a dead channel while
/// the channel still moves bytes ([moved]).
class Link extends ChangeNotifier {
  new(
    this.daemon, {
    required this.reset,
    required this.live,
    this.moved,
    this.seen,
    this.onSeen,
  });

  final Daemon daemon;

  /// Whether a channel is up (else a call dials first).
  final bool Function() live;

  /// Drops the channel: calls on it fail, and the next one dials again.
  final Future<void> Function() reset;

  /// The bytes the channel has moved either way so far
  /// (`RelayTransport.moved`), or null when not known.
  final int Function()? moved;

  /// When the Mac last answered (kept across launches by the phone).
  DateTime? seen;
  final void Function(DateTime seen)? onSeen;

  /// How often it pings while connected.
  static const every = Duration(seconds: 15);

  /// How long to wait for an answer on a silent channel.
  static const answer = Duration(seconds: 8);

  /// When to explain a long wait for a new channel, not a timeout.
  static const _slowDial = Duration(seconds: 4);

  /// Opening a new channel: the socket's 20 s and the handshake's 30 s.
  static const dial = Duration(seconds: 50);

  /// A ping behind a transfer can take longer than a fresh dial. Still
  /// bound the wait: traffic in one direction doesn't prove both work.
  static const transfer = Duration(minutes: 2);

  /// Hidden longer than this, the channel is dropped on coming back.
  @visibleForTesting
  static Duration away = const Duration(seconds: 30);

  /// Whether a try is under way.
  bool trying = false;

  /// A delay on this try, even if the last ping succeeded.
  LinkDelay? delay;

  /// Whether the Mac has answered since the app started.
  bool answered = false;

  /// Tries that failed in a row since the Mac last answered.
  int failures = 0;

  /// Whether to show why the connection failed and offer Try again.
  bool showFailure = false;

  /// Why the last try failed, when known.
  Unreachable? why;

  /// The last failure as it came, for the details.
  Object? error;

  /// Whether the last try was the user's (Try again): its result shows.
  bool asked = false;

  /// When the next automatic try is, while one waits.
  DateTime? next;

  Timer? _timer;
  Future<bool>? _try;
  bool _visible = true;
  DateTime? _hidden;
  bool _disposed = false;

  /// Starts: the first try at once.
  void start() => unawaited(check());

  /// Tries now (Try again, or the page showed): says whether the Mac
  /// answered.
  Future<bool> check({bool user = false}) {
    if (user) asked = true;
    return _try ??= _run().whenComplete(() => _try = null);
  }

  Future<bool> _run() async {
    _timer?.cancel();
    next = null;
    trying = true;
    _notify();
    final ok = await _ping();
    delay = null;
    trying = false;
    if (_disposed) return ok;
    if (ok) {
      answered = true;
      _quiet();
      why = null;
      error = null;
      seen = DateTime.now();
      onSeen?.call(seen!);
      _schedule(every);
    } else {
      failures++;
      error = daemon.pingError;
      why = switch (error) {
        connect.ConnectException(cause: final Unreachable u) => u,
        TimeoutException() => Unreachable.timeout,
        _ => null,
      };
      // A browser can refuse a socket immediately during a network
      // change. Give it the short retries (1, 2, 4 s) before warning.
      // Once shown, keep the explanation until the link comes back.
      final warnAfter = why == Unreachable.relay ? 4 : 2;
      if (failures >= warnAfter) showFailure = true;
      // Whatever the channel was, it's no use: drop it, and with it the
      // event stream, which subscribes again once the Mac answers.
      daemon.relink();
      await reset();
      _schedule(Duration(seconds: min(30, 1 << min(failures - 1, 5))));
    }
    _notify();
    return ok;
  }

  /// HTTP/2 can queue 1 MiB ahead of a ping. At 100 kbit/s that takes
  /// about 84 s. Keep the channel while bytes move. After an interval
  /// with at least 1 KiB (more than the ping itself), allow one quiet
  /// interval too: the browser delivers only complete messages.
  Future<bool> _ping() async {
    final dialing = !live();
    final moved = this.moved;
    if (!dialing && moved == null) return await daemon.ping(wait: answer);
    var was = moved?.call() ?? 0;
    var moving = false;
    final ping = daemon.ping(wait: dialing ? dial : transfer);
    final done = ping.then((_) => true);
    // A dial can be silent until the handshake finishes. Explain the
    // delay sooner, but leave its deadline to the ping.
    var interval = dialing ? _slowDial : answer;
    while (!await done.timeout(interval, onTimeout: () => false)) {
      if (_disposed) break;
      interval = answer;
      final now = moved?.call() ?? 0;
      if (!dialing && now == was && !moving) {
        await reset(); // ends the ping
        break;
      }
      moving = now - was >= 1024;
      was = now;
      if (!_visible || showFailure) continue;
      final progress = moving ? LinkDelay.transferring : LinkDelay.waiting;
      _setDelay(live() ? progress : LinkDelay.connecting);
    }
    return await ping;
  }

  /// Announce a change once, not on every check of a long transfer.
  void _setDelay(LinkDelay? value) {
    if (value == delay) return;
    delay = value;
    _notify();
  }

  /// Start the next run of failures with quiet retries and a short wait.
  void _quiet() {
    failures = 0;
    showFailure = false;
    asked = false;
  }

  void _schedule(Duration d) {
    _timer?.cancel();
    if (_disposed) return;
    next = DateTime.now().add(d);
    // Not while hidden: iOS freezes a hidden app (a timer may still fire
    // first, on a network that's gone), and coming back tries at once.
    _timer = Timer(d, () {
      if (_visible) unawaited(check());
    });
  }

  /// The page showed or hid. Coming back, it reconnects at once and
  /// quietly: failures while hidden don't count toward the warning.
  /// Back after a while, the channel is dropped first (iOS freezes a
  /// hidden app, and its socket rarely survives), then dialled again.
  void visible({required bool shown}) {
    if (!shown) {
      _visible = false;
      _hidden = DateTime.now();
      _timer?.cancel();
      _setDelay(null);
      return;
    }
    if (_visible) return;
    _visible = true;
    _quiet();
    final gone = DateTime.now().difference(_hidden ?? DateTime.now());
    if (gone >= away || !daemon.connected) {
      unawaited(_fresh());
    } else {
      unawaited(check());
    }
  }

  /// The page came back some other way (restored from the back-forward
  /// cache, or focused): as coming back to the front, or a quiet try if
  /// the link is down.
  void resume() {
    if (!_visible) return visible(shown: true);
    if (!daemon.connected && !trying) {
      _quiet();
      unawaited(_fresh());
    }
  }

  /// The network came back: try at once.
  void online() {
    if (!_visible) return;
    _quiet();
    unawaited(daemon.connected ? check() : _fresh());
  }

  Future<void> _fresh() async {
    if (_try != null || _freshening) return;
    _freshening = true;
    try {
      daemon.relink();
      await reset();
      await check();
    } finally {
      _freshening = false;
    }
  }

  bool _freshening = false;

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _timer?.cancel();
    super.dispose();
  }
}
