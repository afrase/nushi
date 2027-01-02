import 'dart:async';

import 'package:flutter/rendering.dart' show RenderEditable;
import 'package:flutter/services.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/composer_parts.dart' show isLineKey;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/composing.dart';
import 'package:nushi/spelling/spell_check.dart';

/// The prompt box's keys for its code boxes (ADR 0169), before Enter's
/// own (`enterKey`); null leaves [e] to them and the field.
///
/// - A line key (⇧⏎, or ⏎ with "Enter starts a new line" on) at the end
///   of a fence makes a box ([openBox]).
/// - In a box's code, from the end of its opening line to the start of its
///   closing one, a line key adds a line with its indent ([lineInBox]);
///   on the label's row, a first line of code, never splitting the word.
///   The send keys are left to Enter's own, as outside a box: the text
///   sent holds the whole block, closing fence and all.
/// - ↓ on the last row of its code leaves below, ↑ on the first row or the
///   label's leaves above ([leaveDown], [leaveUp]). ↓ on the row just
///   above a box goes into its first row of code, ↑ on the row just below
///   into its last, where the caret was across: the fence rows between
///   draw nothing to stop on.
/// - Backspace in an empty box takes it away; at a box's edge Backspace and
///   Delete, with any modifier, only move the caret ([edgeStop]), and
///   Backspace on an empty line after a box takes it, the caret on the
///   code's end ([dropLineAfter]); held, they stop there: the rest of a
///   hold that began with such a press does nothing, until another key
///   goes down.
/// - Tab and ⇧Tab indent and outdent its code.
///
/// Nothing while an input method composes, in command mode, or where the
/// box draws no code boxes. [e] goes down or repeats: the box keeps a
/// key's release from here. [field] is the box's text field, for where
/// its rows wrap and to keep the caret in sight.
///
/// When [sends] is false, treat every Enter as a line key.
KeyEventResult? codeBoxKey(
  KeyEvent e,
  ComposerText text, {
  required EditableTextState? Function() field,
  bool sends = true,
}) {
  if (e is KeyDownEvent) {
    _held = null;
    text.pointerGone(); // what moves the caret now is a key
  }
  if (_undoKey(e)) {
    // The field's undo runs as this key goes on, before the next one; a
    // held ⌘Z's repeats undo too.
    text.undoing = true;
    scheduleMicrotask(() => text.undoing = false);
  }
  // The rest of a hold whose first press stopped at a box's edge or took
  // a box away: its repeats would start from where that press left the
  // caret, past the stop, and go on deleting.
  if (e is KeyRepeatEvent && e.logicalKey == _held) return _stay;
  if (!text.drawsBoxes || text.commandMode || composingNow(text)) {
    return null;
  }
  final v = text.value;
  final s = v.selection;
  if (!s.isValid) return null;
  final boxes = text.boxes;
  final key = e.logicalKey;
  final keys = HardwareKeyboard.instance;
  final down = e is KeyDownEvent;
  if (key == LogicalKeyboardKey.enter ||
      key == LogicalKeyboardKey.numpadEnter) {
    if (sends && !isLineKey(e)) return null;
    if (down) {
      if (openBox(v) case final made?) return _set(text, made, field);
    }
    if (boxes.isEmpty) return null;
    for (final b in boxes) {
      if (s.start >= b.start && s.end < b.body - 1) {
        return _set(text, firstLine(v, b), field);
      }
    }
    if (enterBox(boxes, s) == null) return null;
    return _set(text, lineInBox(v), field);
  }
  if (boxes.isEmpty) return null;
  final plain =
      !keys.isShiftPressed &&
      !keys.isAltPressed &&
      !keys.isControlPressed &&
      !keys.isMetaPressed;
  final at = s.baseOffset;
  if (key == LogicalKeyboardKey.backspace || key == LogicalKeyboardKey.delete) {
    if (!s.isCollapsed) return null;
    final back = key == LogicalKeyboardKey.backspace;
    for (final b in boxes) {
      if (back && removesBox(b, at)) {
        return down ? _hold(key, _set(text, removeBox(v, b), field)) : _stay;
      }
      if (edgeStop(v.text, b, at, back: back) case final to?) {
        return down ? _hold(key, _set(text, _caret(v, to), field)) : _stay;
      }
      if (back && at == b.end + 1 && emptyLine(v.text, at)) {
        return down
            ? _hold(key, _set(text, dropLineAfter(v, b), field))
            : _stay;
      }
    }
    return null;
  }
  if (key == LogicalKeyboardKey.arrowDown ||
      key == LogicalKeyboardKey.arrowUp) {
    if (!plain || !s.isCollapsed) return null;
    final editable = field()?.renderEditable;
    bool sameRow(int a, int b) {
      if (editable == null || !editable.hasSize) return true;
      final top = editable.getLocalRectForCaret(TextPosition(offset: a)).top;
      final other = editable.getLocalRectForCaret(TextPosition(offset: b));
      return (top - other.top).abs() < 0.5;
    }

    final b = boxAt(boxes, at);
    if (b == null) {
      final into = _into(
        v.text,
        boxes,
        at,
        editable,
        sameRow,
        down: key == LogicalKeyboardKey.arrowDown,
      );
      return into == null ? null : _set(text, _caret(v, into), field);
    }
    if (key == LogicalKeyboardKey.arrowDown) {
      final last = v.text.lastIndexOf('\n', b.close - 2) + 1;
      final leaves =
          at >= b.close ||
          at >= last && at < b.close && sameRow(at, b.close - 1);
      return leaves ? _set(text, leaveDown(v, b, boxes), field) : null;
    }
    final first = v.text.indexOf('\n', b.body); // its end
    final leaves = at < b.body || at <= first && sameRow(at, b.body);
    return leaves ? _set(text, leaveUp(v, b, boxes), field) : null;
  }
  if (key == LogicalKeyboardKey.tab &&
      !keys.isControlPressed &&
      !keys.isMetaPressed &&
      !keys.isAltPressed) {
    if (!boxes.any((b) => inCode(b, s))) return null;
    return _set(text, keys.isShiftPressed ? outdent(v) : indent(v), field);
  }
  return null;
}

/// Where ↓ ([down]) or ↑ at [at], outside every box, goes into one: from
/// the last row of the line just above a box to its first row of code, or
/// from the first row of the line just below to its last, where the caret
/// is across ([editable]'s rows; without them, the code's start or end).
/// Null where it moves as usual.
int? _into(
  String text,
  List<CodeBox> boxes,
  int at,
  RenderEditable? editable,
  bool Function(int, int) sameRow, {
  required bool down,
}) {
  for (final b in boxes) {
    final int row; // the box's row it goes to
    final int from;
    final int to;
    if (down) {
      if (b.start == 0 || text.indexOf('\n', at) != b.start - 1) continue;
      if (!sameRow(at, b.start - 1)) return null;
      final nl = text.indexOf('\n', b.body);
      (row, from, to) = (b.body, b.body, nl < 0 ? b.close - 1 : nl);
    } else {
      if (at == 0 || text.lastIndexOf('\n', at - 1) != b.end) continue;
      if (!sameRow(at, b.end + 1)) return null;
      final start = text.lastIndexOf('\n', b.close - 2) + 1;
      (row, from, to) = (b.close - 1, start, b.close - 1);
    }
    if (editable == null || !editable.attached || !editable.hasSize) {
      return down ? from : to;
    }
    final x = editable.getLocalRectForCaret(TextPosition(offset: at)).left;
    final y = editable.getLocalRectForCaret(TextPosition(offset: row)).center;
    final p = editable.getPositionForPoint(
      editable.localToGlobal(Offset(x, y.dy)),
    );
    return p.offset.clamp(from, to);
  }
  return null;
}

/// Whether [e] is an undo or a redo: Z or Y with ⌘ or Control.
bool _undoKey(KeyEvent e) {
  final keys = HardwareKeyboard.instance;
  return (e.logicalKey == LogicalKeyboardKey.keyZ ||
          e.logicalKey == LogicalKeyboardKey.keyY) &&
      (keys.isMetaPressed || keys.isControlPressed);
}

/// A key used where it would otherwise go too far: a held Backspace's
/// repeats at a box's edge.
const KeyEventResult _stay = KeyEventResult.handled;

/// The Backspace or Delete held since a press that stopped at a box's
/// edge or took a box away ([_hold]): its repeats stop, until another key
/// goes down (a new press of it too).
LogicalKeyboardKey? _held;

KeyEventResult _hold(LogicalKeyboardKey key, KeyEventResult r) {
  _held = key;
  return r;
}

TextEditingValue _caret(TextEditingValue v, int at) =>
    v.copyWith(selection: TextSelection.collapsed(offset: at));

/// Sets [v] in one change (one undo step) and keeps its caret in sight
/// after the frame: a caret that only moved isn't revealed by the field.
KeyEventResult _set(
  ComposerText text,
  TextEditingValue v,
  EditableTextState? Function() field,
) {
  text.value = v;
  WidgetsBinding.instance.addPostFrameCallback((_) {
    final f = field();
    if (f != null && f.mounted && text.selection.isValid) {
      f.bringIntoView(text.selection.extent);
    }
  }, debugLabel: 'codeBoxKey');
  return KeyEventResult.handled;
}
