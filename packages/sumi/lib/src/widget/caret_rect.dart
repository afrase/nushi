// The stats counter is marked for tests so hosts never read it (B.15).
// ignore_for_file: invalid_use_of_visible_for_testing_member

import 'dart:ui';

import 'package:flutter/foundation.dart';
import 'package:flutter/scheduler.dart';
import 'package:sumi/src/widget/stats.dart';

/// The caret's rect in global coordinates for whoever listens
/// (`CodeTextController.caretRect`): a host floats what belongs at the
/// caret by it (a completion list) and moves it as the caret moves.
/// Measured once after a frame whose layout could have moved the caret
/// (an edit, a selection change, a scroll, a resize), and only while
/// someone listens: with no listener a layout costs one check of a flag,
/// so typing costs what it did. A view that moves in the window without
/// laying out again is not followed. Internal.
final class CaretRect extends ChangeNotifier implements ValueListenable<Rect?> {
  /// A rect read by its measure: the caret's, null when it isn't in view.
  new(this._measure);

  final Rect? Function() _measure;
  Rect? _value;
  bool _pending = false;
  bool _disposed = false;

  @override
  Rect? get value => _value;

  @override
  void addListener(VoidCallback listener) {
    final first = !hasListeners;
    super.addListener(listener);
    if (first) laidOut();
  }

  /// With its last listener gone it forgets the rect, so the next one
  /// never reads a place the caret has left: null until measured.
  @override
  void removeListener(VoidCallback listener) {
    super.removeListener(listener);
    if (!hasListeners) _value = null;
  }

  /// A layout ran: while listened to, the rect is measured once this
  /// frame has ended, when the box's place in the window is known.
  void laidOut() {
    if (_pending || _disposed || !hasListeners) return;
    _pending = true;
    SchedulerBinding.instance
      ..addPostFrameCallback((_) => _measureNow())
      ..ensureVisualUpdate();
  }

  void _measureNow() {
    _pending = false;
    if (_disposed || !hasListeners) return;
    CodeTextStats.caretRectsMeasured++;
    final rect = _measure();
    if (rect == _value) return;
    _value = rect;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
