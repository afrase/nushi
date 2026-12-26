import 'dart:async';

import 'package:flutter/rendering.dart';
import 'package:nushi/flutter_ui.dart';

/// [child], one or more buttons, deaf to a finger for a moment after they
/// become others or move ([what] changed): the one that takes a button's
/// place comes under the finger that pressed it, and the second tap of two,
/// or one meant for the button there was, would do the other thing. Only to
/// a finger: a screen reader and the keys press a button by its name, and
/// have it all the while.
class Settled extends StatefulWidget {
  const new({required this.what, required this.child, super.key});

  /// Which buttons there are, and how they stand: equal while none of them
  /// has moved.
  final Object what;
  final Widget child;

  /// How long: past a second tap, and past what folds or slides as they
  /// change. The same with Reduce Motion, whose user taps no slower.
  // design: how long a state lasts, not motion
  static const wait = Duration(milliseconds: 350);

  @override
  State<Settled> createState() => _SettledState();
}

class _SettledState extends State<Settled> {
  Timer? _wait;

  @override
  void didUpdateWidget(Settled old) {
    super.didUpdateWidget(old);
    if (old.what == widget.what) return;
    _wait?.cancel();
    _wait = Timer(Settled.wait, () => setState(() => _wait = null));
  }

  @override
  void dispose() {
    _wait?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      _Deaf(deaf: _wait != null, child: widget.child);
}

/// [child], taking no pointer that goes down on it while [deaf], nor
/// letting one through. An AbsorbPointer would take its semantic actions
/// away too.
class _Deaf extends SingleChildRenderObjectWidget {
  const new({required this.deaf, required super.child});

  final bool deaf;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderDeaf(deaf);

  @override
  void updateRenderObject(BuildContext context, _RenderDeaf renderObject) =>
      renderObject.deaf = deaf;
}

class _RenderDeaf extends RenderProxyBox {
  new(this.deaf);

  /// Read as a pointer goes down, so a change needs no layout or paint.
  bool deaf;

  @override
  bool hitTest(BoxHitTestResult result, {required Offset position}) => deaf
      ? size.contains(position)
      : super.hitTest(result, position: position);
}
