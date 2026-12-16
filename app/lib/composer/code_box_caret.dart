import 'dart:math' as math;

import 'package:flutter/services.dart';
import 'package:nushi/composer/code_box.dart';

// Where the caret may rest around a code box (ADR 0169). A box draws its
// fences as nothing but its language word, so the caret never rests on
// the rest of them (ADR 0160): every move, click, drag and edit that
// would leave it there is put on the nearest drawn spot instead.

/// Whether the caret may rest at [at] among [boxes] of [text]: anywhere
/// but on what a box draws as nothing. Drawn in a box are its code, from
/// the first line's start to the last line's end, and its label
/// ([labelOf]).
bool drawnAt(String text, List<CodeBox> boxes, int at) {
  final b = boxAt(boxes, at);
  if (b == null || at >= b.body && at < b.close) return true;
  if (at >= b.body) return false; // the closing fence's row
  final (from, to) = labelOf(text, b);
  return at >= from && at <= to;
}

/// The first drawn spot from [at] on, going [forward] or back; null when
/// there is none that way. Boxes back to back are stepped over in one go.
int? nextDrawn(
  String text,
  List<CodeBox> boxes,
  int at, {
  required bool forward,
}) {
  var o = at;
  while (o >= 0 && o <= text.length) {
    final b = boxAt(boxes, o);
    if (b == null || drawnAt(text, boxes, o)) return o;
    final (from, to) = labelOf(text, b);
    if (o < b.body) {
      o = forward ? (o < from ? from : b.body) : (o > to ? to : b.start - 1);
    } else {
      o = forward ? b.end + 1 : b.close - 1;
    }
  }
  return null;
}

/// Says, for a selection's end put at [at] by a pointer, whether that
/// pointer is above the middle of the row [at] is on: the pointer pressed
/// for the selection's [base], the one now for its extent. Null where it
/// can't tell.
typedef PointerAbove = bool? Function(int at, {required bool base});

/// [now], the selection that's to be, with each end that lies on what a
/// box draws as nothing put on a drawn spot; [old] is the one before.
///
/// - From the keys, an end goes to the next drawn spot the way it moved,
///   or the other way where there's none: past a hidden fence, out of the
///   box or into it. A jump of more than one along an opening row from its
///   label (Home, End, ⌘←, a word move) stays on the label.
/// - From a pointer ([above] given): a click on a closing row's upper
///   half or on a labelled opening row stays in the box, on the code's
///   end or the label; on a closing row's lower half, or a bare opening
///   row's upper half, it goes to the line outside, as those halves lie
///   outside the panel. A bare opening row's lower half is its label's
///   empty place. A selection from the label's row that ends at the code's
///   start (a triple click's line, break and all) ends at the label's end.
///   One that holds nothing drawn but line breaks (a double click on a
///   fence row) lands as a click on that row does.
/// - A selection's base snaps as its extent does, but for the keys' ends
///   at the text's start and end, which stay: select all keeps both fences
///   and copies the whole block.
TextSelection snapToDrawn(
  String text,
  List<CodeBox> boxes,
  TextSelection old,
  TextSelection now, {
  PointerAbove? above,
}) {
  if (boxes.isEmpty || !now.isValid) return now;
  final whole = !now.isCollapsed;
  int end(int at, int was, {required bool base}) {
    if (whole && above == null && (at == 0 || at == text.length)) return at;
    final b = boxAt(boxes, at);
    if (b == null) return at;
    final (from, to) = labelOf(text, b);
    if (above != null && (at < b.body || at >= b.close)) {
      final high = above(at, base: base);
      if (at >= b.close) {
        final out = b.end + 1;
        return high == false && out <= text.length && drawnAt(text, boxes, out)
            ? out
            : b.close - 1;
      }
      if (languageOf(text, b) != null) return at.clamp(from, to);
      final out = b.start - 1;
      return (high ?? false) && out >= 0 && drawnAt(text, boxes, out)
          ? out
          : to;
    }
    if (drawnAt(text, boxes, at)) return at;
    if (at < b.body && was >= from && was <= to && (at - was).abs() > 1) {
      return at.clamp(from, to);
    }
    final forward = at >= was;
    return nextDrawn(text, boxes, at, forward: forward) ??
        nextDrawn(text, boxes, at, forward: !forward) ??
        at;
  }

  var extent = end(now.extentOffset, old.extentOffset, base: false);
  if (now.isCollapsed) {
    return extent == now.extentOffset
        ? now
        : TextSelection.collapsed(offset: extent);
  }
  var base = end(now.baseOffset, old.baseOffset, base: true);
  if (above != null) {
    // A pointer's line on the label's row takes the label, not the break.
    int line(int to, int other) {
      final b = boxAt(boxes, other);
      if (b == null || to != b.body || other >= b.body) return to;
      return labelOf(text, b).$2;
    }

    (base, extent) = (line(base, extent), line(extent, base));
    // A double or triple click on a fence row selects only what it hides
    // and the breaks around it: it lands as a click there does.
    if (_onlyHidden(text, boxes, base, extent) case final b?) {
      final row = math.min(base, extent) < b.body ? b.start : b.close;
      return TextSelection.collapsed(offset: end(row, row, base: false));
    }
  }
  if (base == now.baseOffset && extent == now.extentOffset) return now;
  return now.copyWith(baseOffset: base, extentOffset: extent);
}

/// The box whose fence characters, drawn as nothing, are all that lies
/// from [a] to [b] but line breaks; null where something drawn is there,
/// or nothing hidden.
CodeBox? _onlyHidden(String text, List<CodeBox> boxes, int a, int b) {
  CodeBox? hid;
  for (var i = math.min(a, b); i < math.max(a, b); i++) {
    if (text.codeUnitAt(i) == 0x0A) continue;
    final box = boxAt(boxes, i);
    if (box == null || _visible(text, box, i)) return null;
    hid ??= box;
  }
  return hid;
}

/// Whether the character at [i], in [b]'s lines, is drawn: code or label.
bool _visible(String text, CodeBox b, int i) {
  if (i >= b.body && i < b.close) return true;
  if (i >= b.body) return false;
  final (from, to) = labelOf(text, b);
  return i >= from && i < to;
}
