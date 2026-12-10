import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/text/clock.dart';

/// ADR 0046's "kept, as of" for one thing that shows (a list, an issue, a
/// pull request), and a Refresh's least time shown ([Waits.refreshShown]).
/// Not a read: its holder asks, drops older answers, keeps the error's
/// words, and sets these in its own setState (or before notifyListeners).
final class Freshness {
  /// [_changed] is the holder's redraw (mounted-guarded), for the hold.
  new(this._changed);

  final VoidCallback _changed;

  DateTime? okAt;

  /// The kept copy's read time (a daemon's or the app's cache), until an
  /// answer replaces it; setting it leaves a failure already said.
  DateTime? keptAt;

  bool lastFailed = false;

  /// An ask under way; the latest ask's end clears it, whoever started it.
  bool asking = false;

  Completer<void>? _hold;
  Timer? _timer;

  DateTime? get readAt => keptAt ?? okAt;

  /// The last ask failed with something showing, which says when it's from.
  bool get failed => lastFailed && readAt != null;

  bool get holding => _hold != null;

  bool get busy => asking || holding;

  /// An answer came, read [at] (now when the service doesn't say).
  void ok([DateTime? at]) {
    okAt = at ?? clock();
    keptAt = null;
    lastFailed = false;
  }

  /// Another thing shows: the one before's times go, and the hold ends.
  void clear() {
    okAt = keptAt = null;
    lastFailed = false;
    endHold();
  }

  /// A Refresh (or ⌘R): [ask] runs now (its holder says its errors), and
  /// the line is busy until it ends and [Waits.refreshShown] has passed,
  /// so one that changed nothing still shows it ran. A press meanwhile
  /// returns the same Future and asks nothing.
  Future<void> refreshAsked(Future<void> Function() ask) {
    if (_hold case final h?) return h.future;
    final h = _hold = Completer<void>();
    var answered = false;
    var shown = false;
    // Whichever of the two comes last ends the hold; nothing here waits on
    // a Future of its own, so a hold ended early ([endHold]) leaves only
    // the holder's ask, which ends as it would.
    void end() {
      if (!answered || !shown || !identical(_hold, h)) return;
      _hold = _timer = null;
      h.complete();
      _changed();
    }

    _timer = Timer(Waits.refreshShown, () {
      shown = true;
      end();
    });
    _changed();
    unawaited(
      Future.sync(ask)
          .then<void>(
            (_) {},
            onError: (Object _) {
              // The holder's ask says its own error.
            },
          )
          .whenComplete(() {
            answered = true;
            end();
          }),
    );
    return h.future;
  }

  /// Ends the hold and its Future now, without a redraw.
  void endHold() {
    _timer?.cancel();
    _timer = null;
    final h = _hold;
    _hold = null;
    if (h != null && !h.isCompleted) h.complete();
  }

  /// The line ([updatedLine]): a list says only a copy kept, a failure or
  /// an ask; [always] (an issue's or a pull request's page) every time.
  String? line({bool always = false}) {
    final at = always || failed ? readAt : keptAt;
    // A current one asked again says no time, only that it's asked: not
    // "Loading…" over what shows.
    if (at == null && busy && readAt != null) return refreshingAlone;
    return updatedLine(at, loading: busy, failed: failed);
  }

  /// [line] as it shows ([updatedText]), or null with none; [still] as
  /// [updatedText]'s.
  Widget? lineText(
    BuildContext context, {
    bool always = false,
    bool short = false,
    String? why,
    double size = 12,
    bool still = false,
    Key? key,
  }) {
    final line = this.line(always: always);
    if (line == null) return null;
    return updatedText(
      context,
      line,
      failed: failed && !busy,
      short: short,
      why: why,
      size: size,
      still: still,
      key: key,
    );
  }
}

/// The Refresh of the page that shows over a view's list (a pull
/// request's, an issue's), lent to the view's bar and ⌘R while it shows:
/// they ask for the page, its own line saying so (ADR 0153), rather than
/// reloading the list hidden behind it.
final class PageRefresh {
  Future<void> Function()? _run;

  // Lent, then only run ([run]): no one reads it back.
  // ignore: avoid_setters_without_getters
  set lent(Future<void> Function() run) => _run = run;

  /// The list's again, unless another page lent its own meanwhile.
  void takeBack(Future<void> Function() run) {
    if (_run == run) _run = null;
  }

  /// Null with no page lending one.
  Future<void>? run() => _run?.call();
}
