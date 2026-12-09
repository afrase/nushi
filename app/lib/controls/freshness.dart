import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/text/clock.dart';

/// ADR 0046's "kept, as of" for one thing that shows (a list, an issue, a
/// pull request): when it was read, whether it is a copy kept from
/// before, whether the last ask failed, and a Refresh's least time shown
/// ([Waits.refreshShown]). Not a read: who asks, which ask is the latest,
/// what an answer replaces and the error's words stay with its holder,
/// which sets these inside its own setState (or before its
/// notifyListeners), as it did the fields they replace.
final class Freshness {
  /// Takes the holder's redraw (mounted-guarded), which only a Refresh's
  /// hold starting and ending calls.
  new(this._changed);

  final VoidCallback _changed;

  /// When the last answer came.
  DateTime? okAt;

  /// When the copy kept from before that shows was read (a daemon's or the
  /// app's cache), until an answer replaces it. Set as the copy shows; a
  /// failure already said stays, since the copy is no answer.
  DateTime? keptAt;

  /// The last ask failed. Once something shows ([failed]), what shows is
  /// from [readAt].
  bool lastFailed = false;

  /// An ask under way the line says (the holder sets it, and the latest
  /// ask's end clears it, whoever started it).
  bool asking = false;

  Completer<void>? _hold;
  Timer? _timer;

  /// When what shows was read: the copy kept from before, else the last
  /// answer; null with neither.
  DateTime? get readAt => keptAt ?? okAt;

  /// The last ask failed with something showing: it says when it's from.
  bool get failed => lastFailed && readAt != null;

  /// A Refresh the user asked for is still shown working.
  bool get holding => _hold != null;

  /// The line says it's asked: an ask is under way, or a Refresh holds.
  bool get busy => asking || holding;

  /// An answer came, read [at] (now when the service doesn't say).
  void ok([DateTime? at]) {
    okAt = at ?? clock();
    keptAt = null;
    lastFailed = false;
  }

  /// Another thing shows (a list, a host, a pull request): nothing of the
  /// one before is its, and a Refresh's hold ends.
  void clear() {
    okAt = keptAt = null;
    lastFailed = false;
    endHold();
  }

  /// A Refresh (or ⌘R) the user asked for: [ask] (which never throws; its
  /// holder catches and says its own error) runs now, and the line is busy
  /// until it ends and [Waits.refreshShown] has passed, so one that
  /// changed nothing still shows it ran. The Future ends then, for the
  /// control that waits on it. A press meanwhile returns the same Future
  /// and asks nothing.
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

  /// Ends a Refresh's hold now, its Future with it, without a redraw: the
  /// view went, or another thing shows.
  void endHold() {
    _timer?.cancel();
    _timer = null;
    final h = _hold;
    _hold = null;
    if (h != null && !h.isCompleted) h.complete();
  }

  /// The line ([updatedLine]): a list and Jira's issue say only a copy
  /// kept or a failure; with [always] (a page read from GitHub) every
  /// time it was read.
  String? line({bool always = false}) {
    final at = always || failed ? readAt : keptAt;
    // A current one asked again says no time, only that it's asked: not
    // "Loading…" over what shows.
    if (at == null && busy && readAt != null) return refreshingAlone;
    return updatedLine(at, loading: busy, failed: failed);
  }

  /// [line] as it shows ([updatedText]), or null with none: [short] (a
  /// narrow bar) says only "Couldn't refresh"; [why] (the error) on hover
  /// once failed.
  Widget? lineText(
    BuildContext context, {
    bool always = false,
    bool short = false,
    String? why,
    double size = 12,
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

  /// The page shows: Refresh is the one lent until it [takeBack]s it.
  // Lent, then only run ([run]): no one reads it back.
  // ignore: avoid_setters_without_getters
  set lent(Future<void> Function() run) => _run = run;

  /// The page goes: Refresh is the list's again, unless another page lent
  /// its own meanwhile.
  void takeBack(Future<void> Function() run) {
    if (_run == run) _run = null;
  }

  /// The page's Refresh, or null with no page lending one.
  Future<void>? run() => _run?.call();
}
