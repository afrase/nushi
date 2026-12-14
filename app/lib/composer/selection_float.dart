import 'dart:math';

import 'package:flutter/rendering.dart';
import 'package:nushi/flutter_ui.dart';

/// Where a reply box's bottom edge went when it opened: it stays there as
/// the box grows a line at a time, so the box grows upward, as Claude's.
/// A new one for each box opened.
class ReplyAnchor {
  double? bottom;
}

/// Where a selection is now, read as what floats over it paints, after
/// the frame's layout, so the float moves with the text in the frame a
/// scroll moves it and never trails it: [rectIn] gives its rect in a
/// box's coordinates, its part in view, or past the edge it went by once
/// scrolled out of view; null where that isn't known (the float stays
/// where it was). The view tells it of a scroll ([moved]); a change of
/// the selection tells it too.
abstract class SelectionSpot extends ChangeNotifier {
  /// The selection's rect in [box]'s coordinates, or null.
  Rect? rectIn(RenderBox box);

  /// The view scrolled, or its text moved: what floats is placed again.
  void moved() => notifyListeners();

  /// A [NotificationListener]'s handler telling it of every scroll and
  /// change of a scroll's size under it; it lets them go on.
  bool scrolled(Notification n) {
    if (n is ScrollUpdateNotification || n is ScrollMetricsNotification) {
      moved();
    }
    return false;
  }
}

/// Room a bar floating over a view takes from what floats over its
/// selection: the find bar at the view's top while it's open
/// (`FindFrame`, the chat's). A [SelectionFloat] under it keeps that
/// much clear at the box's edges too, so Quote waiting at the top edge
/// for a selection scrolled out above isn't hidden under the bar.
class FloatClear extends InheritedWidget {
  /// [clear] kept by what floats in [child].
  const new({required this.clear, required super.child, super.key});

  final EdgeInsets clear;

  /// The room kept above [context], none without a [FloatClear].
  static EdgeInsets of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<FloatClear>()?.clear ??
      EdgeInsets.zero;

  @override
  bool updateShouldNotify(FloatClear old) => old.clear != clear;
}

/// What floats over selected text (the selection toolbar, the reply box),
/// a child of the [Stack] the selection is placed in: centered just above
/// [at] (the selection's top and bottom middle, in the stack's box as it
/// was offered), or below it when there is no room above, inside the box.
/// With a [spot] (the toolbar's) it follows the selection as the view
/// scrolls, on the side it took, and once the selection has gone past an
/// edge it stays at that edge, [clear] inside it, where it was across, so
/// it is still there to press. With an [anchor] (the reply box's) it
/// stays put and keeps the bottom edge it first had. The transcript's
/// (`TranscriptSelection`), a file's source's (`SourceReply`) and a
/// Markdown preview's (`CopySelectionArea`).
class SelectionFloat extends StatelessWidget {
  const new({
    required this.at,
    required this.child,
    super.key,
    this.anchor,
    this.spot,
    this.clear = EdgeInsets.zero,
  });

  final Rect at;
  final ReplyAnchor? anchor;
  final SelectionSpot? spot;

  /// Room kept clear at the box's edges (a chip floating at its foot).
  final EdgeInsets clear;
  final Widget child;

  @override
  Widget build(BuildContext context) => Positioned.fill(
    child: _Float(
      at: at,
      anchor: anchor,
      spot: anchor == null ? spot : null,
      clear: clear + FloatClear.of(context),
      // Its own layer: a move only puts the layer elsewhere.
      child: RepaintBoundary(child: child),
    ),
  );
}

class _Float extends SingleChildRenderObjectWidget {
  const new({
    required this.at,
    required this.anchor,
    required this.spot,
    required this.clear,
    required super.child,
  });

  final Rect at;
  final ReplyAnchor? anchor;
  final SelectionSpot? spot;
  final EdgeInsets clear;

  @override
  RenderObject createRenderObject(BuildContext context) =>
      _RenderFloat(at, anchor, spot, clear);

  @override
  void updateRenderObject(BuildContext context, _RenderFloat r) => r
    ..anchor = anchor
    ..at = at
    ..spot = spot
    ..clear = clear;
}

/// Lays its child out as wide as the box allows less 16 and as tall less
/// 8, and places it as it paints, by where the selection is then.
class _RenderFloat extends RenderShiftedBox {
  new(this._at, this._anchor, this._spot, this._clear) : super(null);

  Rect _at;
  ReplyAnchor? _anchor;
  SelectionSpot? _spot;
  EdgeInsets _clear;
  bool? _below; // the side it took of the selection, once placed
  double? _x; // its middle, kept while the selection is out of view
  Rect? _lastAt; // the spot's last answer, kept where it has none

  Rect get at => _at;
  set at(Rect v) {
    if (v == _at) return;
    _at = v;
    _below = _x = _lastAt = null; // a new offer: placed afresh
    markNeedsPaint();
  }

  ReplyAnchor? get anchor => _anchor;
  set anchor(ReplyAnchor? v) {
    if (identical(v, _anchor)) return;
    _anchor = v;
    _below = _x = null;
    markNeedsPaint();
  }

  SelectionSpot? get spot => _spot;
  set spot(SelectionSpot? v) {
    if (identical(v, _spot)) return;
    if (attached) _spot?.removeListener(markNeedsPaint);
    _spot = v;
    if (attached) _spot?.addListener(markNeedsPaint);
    markNeedsPaint();
  }

  EdgeInsets get clear => _clear;
  set clear(EdgeInsets v) {
    if (v == _clear) return;
    _clear = v;
    markNeedsPaint();
  }

  @override
  bool get isRepaintBoundary => true;

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    _spot?.addListener(markNeedsPaint);
  }

  @override
  void detach() {
    _spot?.removeListener(markNeedsPaint);
    super.detach();
  }

  @override
  void performLayout() {
    size = constraints.biggest;
    child?.layout(
      BoxConstraints(
        maxWidth: max(0, size.width - 16),
        maxHeight: max(0, size.height - 8),
      ),
      parentUsesSize: true,
    );
    // The box changed size: the selection may stand elsewhere in it.
    markNeedsPaint();
  }

  /// Where the child goes, of [child] size, the selection at [at].
  Offset _place(Size child, Rect at) {
    final top = 4 + _clear.top;
    final bottomEdge = max(top, size.height - _clear.bottom - child.height - 4);
    // Out of view, it waits at the edge the selection went past.
    final shown = at.bottom > 0 && at.top < size.height;
    final double y;
    if (_anchor?.bottom case final bottom?) {
      y = (bottom - child.height).clamp(top, bottomEdge);
    } else {
      final below = _below ??= at.top - child.height - 6 < top;
      y = !shown
          ? (at.bottom <= 0 ? top : bottomEdge)
          : (below ? at.bottom + 6 : at.top - child.height - 6).clamp(
              top,
              bottomEdge,
            );
      _anchor?.bottom = y + child.height;
    }
    // Across, it follows the selection while some of it is in view; past
    // an edge it stays where it was.
    final x = shown || _x == null ? _x = at.center.dx : _x!;
    return Offset(
      (x - child.width / 2).clamp(8, max(8, size.width - child.width - 8)),
      y,
    );
  }

  @override
  void paint(PaintingContext context, Offset offset) {
    final child = this.child;
    if (child == null) return;
    final at = _spot?.rectIn(this) ?? _lastAt ?? _at;
    _lastAt = _spot == null ? null : at;
    final data = child.parentData! as BoxParentData;
    final to = _place(child.size, at);
    if (to != data.offset) {
      data.offset = to;
      // Its place for a screen reader, which reads it after the paint.
      markNeedsSemanticsUpdate();
    }
    context.paintChild(child, offset + to);
  }
}
