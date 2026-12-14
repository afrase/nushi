import 'dart:math';

import 'package:nushi/composer/selection_float.dart';
import 'package:nushi/flutter_ui.dart';

/// Where a selection in a `SelectionArea`'s text is ([SelectionSpot]),
/// for the selection toolbar over it to follow it as the view scrolls.
/// The area's host gives it to what's under it ([scope]), and a
/// [SpotArea] inside the view's scroll, around the text, takes it: its
/// selectables' boxes are the text's own, which a scroll doesn't change,
/// so their place is worked out fresh as the toolbar paints. (The area's
/// own geometry is the scroll view's, told of a scroll a frame later,
/// and gone where its edge is out of view.)
class AreaSpot extends SelectionSpot {
  /// A spot; the selection changing places the toolbar again.
  new() {
    _delegate.addListener(moved);
  }

  final _delegate = _SpotDelegate();

  @override
  Rect? rectIn(RenderBox box) => _delegate.rectIn(box);

  /// [child], whose [SpotArea] tells [spot] where its selection is.
  static Widget scope(AreaSpot spot, Widget child) =>
      _Scope(spot: spot, child: child);

  @override
  void dispose() {
    _delegate.dispose();
    super.dispose();
  }
}

/// [child]'s selection, told to the [AreaSpot] of the area it's in
/// ([AreaSpot.scope]); with none, [child] as it is. Inside the view's
/// scroll, around all its selectable text.
class SpotArea extends StatelessWidget {
  const new({required this.child, super.key});

  final Widget child;

  @override
  Widget build(BuildContext context) => switch (context
      .dependOnInheritedWidgetOfExactType<_Scope>()
      ?.spot) {
    final spot? => SelectionContainer(delegate: spot._delegate, child: child),
    null => child,
  };
}

class _Scope extends InheritedWidget {
  const new({required this.spot, required super.child});

  final AreaSpot spot;

  @override
  bool updateShouldNotify(_Scope old) => !identical(old.spot, spot);
}

/// Flutter's own delegate for static text, as the area's root has, which
/// can say where the selection is now.
class _SpotDelegate extends StaticSelectionContainerDelegate {
  /// The selected selectables' boxes, one rect, in [box]'s coordinates.
  Rect? rectIn(RenderBox box) {
    final a = currentSelectionStartIndex;
    final b = currentSelectionEndIndex;
    if (a < 0 || b < 0 || !box.attached) return null;
    final toBox = box.getTransformTo(null)..invert();
    Rect? out;
    for (var i = min(a, b); i <= max(a, b) && i < selectables.length; i++) {
      final s = selectables[i];
      final g = s.value;
      if (!g.hasSelection || g.selectionRects.isEmpty) continue;
      final local = g.selectionRects.reduce((r, o) => r.expandToInclude(o));
      final global = MatrixUtils.transformRect(s.getTransformTo(null), local);
      final rect = MatrixUtils.transformRect(toBox, global);
      if (!rect.isFinite) continue;
      out = out?.expandToInclude(rect) ?? rect;
    }
    return out;
  }
}
