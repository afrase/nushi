import 'package:flutter/widgets.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_caret.dart';

/// A box's text that may draw code boxes (ADR 0169): every value set on
/// it has its caret or selection put off what the boxes draw as nothing
/// ([snapToDrawn]), so arrows, Home and End, clicks, drags, undo, a draft
/// put back and an input method's updates all land on something drawn.
mixin CodeBoxText on TextEditingController {
  /// Whether the box draws a closed fenced block at a line's start as a
  /// code box, with its keys: the desktop prompt box's, set by the box as
  /// it builds. Turned on, a caret put back before (a draft's) moves off
  /// what the boxes draw as nothing.
  bool get drawsBoxes => _drawsBoxes;
  set drawsBoxes(bool on) {
    if (on == _drawsBoxes) return;
    _drawsBoxes = on;
    if (on) super.value = _snapped(value);
  }

  bool _drawsBoxes = false;

  /// The code boxes [text] would have here, read once a text: the next
  /// text's, asked before it's set, are the ones drawn once it is. None
  /// where the box draws none.
  List<CodeBox> boxesIn(String text);

  /// While an undo or redo key is handled: what it puts back was this
  /// text's before, kept whole then, so the box's formatters leave it be.
  bool undoing = false;

  Offset? _pressedAt;
  Offset? _pointerAt;

  /// Whether a point, global, is above the middle of the row of the caret
  /// at an offset; set by the box, which has the field. Null where it
  /// can't tell.
  bool? Function(int at, Offset point)? rowAbove;

  /// A pointer at [point], global, [pressed] or moved, while it puts the
  /// selection (`HeldMarks`): a click or drag on a box's fence rows lands
  /// by the half of the row it's on.
  void pointer(Offset point, {bool pressed = false}) {
    if (pressed) _pressedAt = point;
    _pointerAt = point;
  }

  /// No pointer puts the selection now: its clicks settled, or a key went
  /// down.
  void pointerGone() => _pressedAt = _pointerAt = null;

  @override
  set value(TextEditingValue v) {
    super.value = drawsBoxes ? _snapped(v) : v;
  }

  TextEditingValue _snapped(TextEditingValue v) {
    if (v.composing.isValid && !v.composing.isCollapsed) return v;
    if (!v.selection.isValid) return v;
    final boxes = boxesIn(v.text);
    if (boxes.isEmpty) return v;
    final (row, pressed, now) = (rowAbove, _pressedAt, _pointerAt);
    final s = snapToDrawn(
      v.text,
      boxes,
      value.selection,
      v.selection,
      above: pressed == null || now == null
          ? null
          : (at, {required base}) => row?.call(at, base ? pressed : now),
    );
    return s == v.selection ? v : v.copyWith(selection: s);
  }
}
