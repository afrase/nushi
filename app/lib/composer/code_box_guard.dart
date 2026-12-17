import 'package:flutter/services.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_caret.dart';
import 'package:nushi/composer/code_box_text.dart';

// The prompt box's code boxes kept whole by its edits (ADR 0169): no
// delete from a caret takes a character the box draws as nothing (ADR
// 0160), and a box that ends the text gets a line after it to put the
// caret on. The keys stop at a box's edges first (`edgeStop`); these
// catch every other way an edit comes: a word or line delete, an Emacs
// key, a platform's own, a paste.

/// Whether a delete from a caret must keep [text]'s character at [i]: a
/// fence's character other than the language word, the opening line's
/// break, the last line of code's break, and the breaks on either side of
/// a box when the line beyond holds text (an empty one may go).
bool keptAt(String text, List<CodeBox> boxes, int i) {
  bool filled(int at) =>
      at >= 0 && at < text.length && text.codeUnitAt(at) != _nl;
  for (final b in boxes) {
    if (i < b.start - 1 || i > b.end) continue;
    if (i == b.start - 1) return filled(i - 1);
    if (i < b.body) {
      final (from, to) = languageOf(text, b) ?? (-1, -1);
      return i < from || i >= to;
    }
    if (i < b.close - 1) return false;
    if (i < b.end) return true;
    return filled(i + 1);
  }
  return false;
}

/// [now] kept from taking what [keptAt] keeps, for an edit from [old]'s
/// caret with nothing composing; null where it's left as it is.
///
/// - A delete is cut short at the first kept character: ⌘⌫ at a label's
///   end takes the word only, ⌥⌫ after a first line's indent the indent
///   only. One that would take nothing but kept characters takes nothing.
/// - Typing at a caret on what's drawn as nothing goes to the next drawn
///   spot instead.
/// - A transpose (⌃T) that changes a kept character is undone.
///
/// A selection's edit (a cut, a paste or typing over it) is never kept
/// from anything: taking a fence that way leaves ordinary text.
TextEditingValue? keepFences(
  TextEditingValue old,
  TextEditingValue now,
  List<CodeBox> boxes,
) {
  bool composing(TextEditingValue v) =>
      v.composing.isValid && !v.composing.isCollapsed;
  final s = old.selection;
  if (boxes.isEmpty || composing(old) || composing(now)) return null;
  if (!s.isValid || !s.isCollapsed || old.text == now.text) return null;
  final (a, n, c) = (old.text, now.text, s.baseOffset);
  bool kept(int i) => keptAt(a, boxes, i);
  final grew = n.length - a.length;
  if (grew > 0 && c + grew <= n.length) {
    final put = n.substring(c, c + grew);
    if (n == a.replaceRange(c, c, put)) {
      if (drawnAt(a, boxes, c)) return null;
      final to =
          nextDrawn(a, boxes, c, forward: true) ??
          nextDrawn(a, boxes, c, forward: false);
      if (to == null) return null;
      return TextEditingValue(
        text: a.replaceRange(to, to, put),
        selection: TextSelection.collapsed(offset: to + put.length),
      );
    }
  }
  if (grew < 0) {
    final k = -grew;
    final back = c >= k && n == a.replaceRange(c - k, c, '');
    final ahead = c + k <= a.length && n == a.replaceRange(c, c + k, '');
    int? firstKept(int from, int to) {
      for (var i = from; i < to; i++) {
        if (kept(i)) return i;
      }
      return null;
    }

    int? lastKept(int from, int to) {
      for (var i = to - 1; i >= from; i--) {
        if (kept(i)) return i;
      }
      return null;
    }

    if (back) {
      final p = lastKept(c - k, c);
      if (p == null || ahead && firstKept(c, c + k) == null) return null;
      if (p + 1 == c) return old;
      return TextEditingValue(
        text: a.replaceRange(p + 1, c, ''),
        selection: TextSelection.collapsed(offset: p + 1),
      );
    }
    if (ahead) {
      final p = firstKept(c, c + k);
      if (p == null) return null;
      if (p == c) return old;
      return TextEditingValue(
        text: a.replaceRange(c, p, ''),
        selection: TextSelection.collapsed(offset: c),
      );
    }
  }
  // A transpose (⌃T): the same length, the stretch of [a] it changed. A
  // longer or shorter edit that is no delete at the caret (an input
  // method's or the platform's own replacing) is left as it is.
  if (grew != 0) return null;
  var from = 0;
  final short = a.length < n.length ? a.length : n.length;
  while (from < short && a.codeUnitAt(from) == n.codeUnitAt(from)) {
    from++;
  }
  var same = 0;
  while (same < short - from &&
      a.codeUnitAt(a.length - 1 - same) == n.codeUnitAt(n.length - 1 - same)) {
    same++;
  }
  for (var i = from; i < a.length - same; i++) {
    if (kept(i)) return old;
  }
  return null;
}

/// The prompt box's code boxes kept whole by its edits ([keepFences]),
/// first of its formatters, on the edit as it came. Not for an undo or a
/// redo ([CodeBoxText.undoing]), which puts back a text as it was.
class KeepFences extends TextInputFormatter {
  new(this.text);

  final CodeBoxText text;

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    if (text.undoing) return newValue;
    return keepFences(oldValue, newValue, text.boxesIn(oldValue.text)) ??
        newValue;
  }
}

/// [v] with a line added after the box that ends its text, the caret on
/// it, when the caret is at that box's end: the end of a closing fence is
/// drawn as nothing, so the caret goes past the box rather than back into
/// its code. A text pasted, put back or appended goes on below the box.
/// [boxesIn] gives the boxes of a text; asked only when the text ends in
/// a fence's character.
TextEditingValue lineAfterBox(
  TextEditingValue v,
  List<CodeBox> Function(String text) boxesIn,
) {
  final s = v.selection;
  final text = v.text;
  if (!s.isValid || !s.isCollapsed || s.baseOffset != text.length) return v;
  final last = text.trimRight();
  if (!last.endsWith('`') && !last.endsWith('~')) return v;
  if (!boxesIn(text).any((b) => b.end == text.length)) return v;
  return TextEditingValue(
    text: '$text\n',
    selection: TextSelection.collapsed(offset: text.length + 1),
  );
}

/// [lineAfterBox] for what's typed or pasted, last of the prompt box's
/// formatters: an edit that adds text, nothing composing, not an undo. A
/// commit of what was composing adds what it commits ([typedFrom]).
class LineAfterBox extends TextInputFormatter {
  new(this.text);

  final CodeBoxText text;

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    if (text.undoing) return newValue;
    final was = typedFrom(oldValue, newValue);
    if (newValue.text.length <= was.text.length) return newValue;
    if (newValue.composing.isValid && !newValue.composing.isCollapsed) {
      return newValue;
    }
    return lineAfterBox(newValue, text.boxesIn);
  }
}

const _nl = 0x0A;
