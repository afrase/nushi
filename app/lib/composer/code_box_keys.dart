import 'package:flutter/services.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/composer_parts.dart' show isLineKey;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/composing.dart';
import 'package:nushi/keys/keys.dart' show cmdPressed;
import 'package:nushi/spelling/spell_check.dart';

/// The prompt box's keys for its code boxes (ADR 0169), before Enter's
/// own (`enterKey`); null leaves [e] to them and the field.
///
/// - A line key (⇧⏎, or ⏎ with "Enter starts a new line" on) at the end
///   of a fence makes a box ([openBox]).
/// - In a box's code, from the end of its opening line to the start of its
///   closing one: Enter, alone or with ⇧, ⌥ or ⌃, adds a line; ⌘⏎ sends,
///   or queues while a turn runs, and ⇧⌘⏎ stops the turn and sends
///   ([send]), as with "Enter starts a new line" on, since Enter is a line
///   key there.
/// - ↓ on the last row of its code or on its closing fence leaves below,
///   ↑ on the first row or the opening fence leaves above ([leaveDown],
///   [leaveUp]).
/// - Backspace in an empty box takes it away; at a box's edge Backspace and
///   Delete only move the caret ([edgeStop]); held, they stop there: the
///   rest of a hold that began with such a press does nothing.
/// - Tab and ⇧Tab indent and outdent its code.
///
/// Nothing while an input method composes, in command mode, or where the
/// box draws no code boxes. [field] is the box's text field, for where
/// its rows wrap and to keep the caret in sight.
KeyEventResult? codeBoxKey(
  KeyEvent e,
  ComposerText text, {
  required EditableTextState? Function() field,
  required void Function({required bool now}) send,
}) {
  if (e is KeyUpEvent) {
    if (e.logicalKey == _held) _held = null;
    return null;
  }
  if (e is KeyDownEvent) _held = null;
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
    if (isLineKey(e) && down) {
      if (openBox(v) case final made?) return _set(text, made, field);
    }
    if (boxes.isEmpty || enterBox(boxes, s) == null) return null;
    if (cmdPressed()) {
      if (down) send(now: keys.isShiftPressed);
      return KeyEventResult.handled;
    }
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
    if (!s.isCollapsed || keys.isControlPressed) return null;
    final back = key == LogicalKeyboardKey.backspace;
    for (final b in boxes) {
      if (back && removesBox(v.text, b, at)) {
        return down ? _hold(key, _set(text, removeBox(v, b), field)) : _stay;
      }
      if (edgeStop(v.text, b, at, back: back) case final to?) {
        return down ? _hold(key, _set(text, _caret(v, to), field)) : _stay;
      }
    }
    return null;
  }
  if (key == LogicalKeyboardKey.arrowDown ||
      key == LogicalKeyboardKey.arrowUp) {
    if (!plain || !s.isCollapsed) return null;
    final b = boxAt(boxes, at);
    if (b == null) return null;
    final editable = field()?.renderEditable;
    bool sameRow(int a, int b) {
      if (editable == null || !editable.hasSize) return true;
      final top = editable.getLocalRectForCaret(TextPosition(offset: a)).top;
      final other = editable.getLocalRectForCaret(TextPosition(offset: b));
      return (top - other.top).abs() < 0.5;
    }

    final hasCode = b.close > b.body;
    if (key == LogicalKeyboardKey.arrowDown) {
      final last = hasCode ? v.text.lastIndexOf('\n', b.close - 2) + 1 : -1;
      final leaves =
          at >= b.close ||
          hasCode && at >= last && at < b.close && sameRow(at, b.close - 1);
      return leaves ? _set(text, leaveDown(v, b, boxes), field) : null;
    }
    final first = hasCode ? v.text.indexOf('\n', b.body) : -1; // its end
    final leaves = at < b.body || hasCode && at <= first && sameRow(at, b.body);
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

/// A key used where it would otherwise go too far: a held Backspace's
/// repeats at a box's edge.
const KeyEventResult _stay = KeyEventResult.handled;

/// The Backspace or Delete held since a press that stopped at a box's
/// edge or took a box away ([_hold]): its repeats stop, until it's let go
/// or another key goes down.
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
