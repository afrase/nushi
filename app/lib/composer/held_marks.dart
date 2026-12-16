import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/spelling/spell_check.dart';

/// Keeps [text]'s Markdown markers drawn as they were while a pointer
/// presses, drags or clicks again on [child] (its text field), and shows
/// or hides them for where the caret ended up once the clicks are done:
/// a double click's wait after the last one lifts (ADR 0160).
///
/// A click that puts the caret by a construct would show its markers at
/// once, and the line would shift under the pointer: the second click of
/// a double click, or a drag, would then land on other characters than
/// the ones it was over. Nothing for a controller that isn't a
/// [ComposerText].
///
/// It also tells the text where the pointer pressed and is, until the
/// clicks are done or a key goes down: a click or drag on a code box's
/// hidden fence rows lands by the half of the row it's on (ADR 0169).
class HeldMarks extends StatefulWidget {
  const new(this.text, {required this.child, super.key});

  final TextEditingController? text;
  final Widget child;

  @override
  State<HeldMarks> createState() => _HeldMarksState();
}

class _HeldMarksState extends State<HeldMarks> {
  var _down = 0;
  Timer? _settle;

  ComposerText? get _text => switch (widget.text) {
    final ComposerText text => text,
    _ => null,
  };

  void _pressed(PointerDownEvent e) {
    _down++;
    _settle?.cancel();
    _settle = null;
    _text
      ?..holdMarks = true
      ..pointer(e.position, pressed: true);
  }

  void _moved(PointerMoveEvent e) => _text?.pointer(e.position);

  void _lifted(PointerEvent _) {
    if (_down > 0) _down--;
    if (_down > 0) return;
    _settle?.cancel();
    _settle = Timer(kDoubleTapTimeout, () {
      _settle = null;
      _text
        ?..holdMarks = false
        ..pointerGone();
    });
  }

  @override
  void didUpdateWidget(HeldMarks old) {
    super.didUpdateWidget(old);
    if (old.text == widget.text) return;
    if (old.text case final ComposerText text) {
      text
        ..holdMarks = false
        ..pointerGone();
    }
  }

  @override
  void dispose() {
    _settle?.cancel();
    _text
      ?..releaseMarks()
      ..pointerGone();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Listener(
    onPointerDown: _pressed,
    onPointerMove: _moved,
    onPointerUp: _lifted,
    onPointerCancel: _lifted,
    child: widget.child,
  );
}
