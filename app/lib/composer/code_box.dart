import 'package:flutter/services.dart';
import 'package:markdown_view/markdown_view.dart'
    show closesFence, openingFence;
import 'package:nushi/composer/composer_marks.dart';

// The prompt box's code boxes (ADR 0169): a closed fenced block whose
// opening fence starts its line is drawn as a panel, and the keys in it
// treat it as code. The text stays the Markdown that's sent; these are the
// pure edits the keys make, each one change to the text.

/// A code box in a text: where its opening fence's line starts (`start`),
/// where its first line of code starts (`body`, just past the opening
/// line's break), where its closing fence's line starts (`close`; `body`
/// when it holds no line) and ends (`end`), and its `fence` run.
typedef CodeBox = ({int start, int body, int close, int end, String fence});

/// The code boxes among [marks], [text]'s Markdown ([markRuns]): its
/// closed fenced blocks whose opening fence is at a line's start and that
/// hold a line, empty or not. One in a quote, a list item or indented, or
/// one with no line between its fences (left by a cut), keeps the plain
/// look of ADR 0160: a box draws its fences as nothing, and one with no
/// line would leave nowhere drawn for the caret but the label.
List<CodeBox> codeBoxes(String text, List<MarkSpan> marks) => [
  for (final m in marks)
    if (m.kind == MarkKind.fence &&
        (m.start == 0 || text.codeUnitAt(m.start - 1) == _nl))
      if (openingFence(text.substring(m.start, m.start + m.open - 1))
          case final fence?)
        if (text.lastIndexOf('\n', m.end - m.close - 1) + 1 case final close
            when close > m.start + m.open)
          (
            start: m.start,
            body: m.start + m.open,
            close: close,
            end: m.end,
            fence: fence,
          ),
];

/// The code boxes of [text], read from scratch.
List<CodeBox> boxesOf(String text) => codeBoxes(text, markRuns(text));

/// Where a code box's language word is on its opening line, or null.
(int, int)? languageOf(String text, CodeBox b) {
  var from = b.start + b.fence.length;
  var to = b.body - 1;
  while (from < to && _blank(text.codeUnitAt(from))) {
    from++;
  }
  while (to > from && _blank(text.codeUnitAt(to - 1))) {
    to--;
  }
  return from < to ? (from, to) : null;
}

/// The box among [boxes] whose code a line key adds a line to at [s]: from
/// the end of its opening line to the start of its closing one. A caret
/// after the closing fence is outside, where the line key is prose's.
CodeBox? enterBox(List<CodeBox> boxes, TextSelection s) {
  for (final b in boxes) {
    if (s.start >= b.body - 1 && s.end <= b.close) return b;
  }
  return null;
}

/// The box among [boxes] whose lines hold the caret [at], fences included.
CodeBox? boxAt(List<CodeBox> boxes, int at) {
  for (final b in boxes) {
    if (at >= b.start && at <= b.end) return b;
  }
  return null;
}

/// [v] with a code box made at its caret: the caret at the end of a line
/// that holds only a fence at its start (a language word may follow), a
/// closing fence of the same run put on a line of its own, and the caret
/// on the empty line between. Null where that wouldn't make one: the
/// text with the closer put in is read as the panels read it, and it must
/// leave no fence open and give a box from the caret's line to that
/// closer. So a fence typed above a block, the opening fence of a block
/// already closed, a closing fence, or a line Markdown reads differently
/// (a quote's fence still open) gets no closer.
TextEditingValue? openBox(TextEditingValue v) {
  final s = v.selection;
  if (!s.isValid || !s.isCollapsed) return null;
  final text = v.text;
  final at = s.baseOffset;
  final nl = text.indexOf('\n', at);
  if (nl >= 0 ? nl != at : at != text.length) return null;
  final from = at == 0 ? 0 : text.lastIndexOf('\n', at - 1) + 1;
  if (from == at) return null;
  final first = text.codeUnitAt(from);
  if (first != _tick && first != _tilde) return null;
  final fence = openingFence(text.substring(from, at));
  if (fence == null) return null;
  final made = text.replaceRange(at, at, '\n\n$fence');
  final read = readMarks(made);
  if (read.open) return null;
  final ok = codeBoxes(
    made,
    read.runs,
  ).any((b) => b.start == from && b.body == at + 1 && b.close == at + 2);
  if (!ok) return null;
  return TextEditingValue(
    text: made,
    selection: TextSelection.collapsed(offset: at + 1),
  );
}

/// A line started in a box's code at [v]'s selection, in its place: the
/// line's leading blanks carried over, as code is indented; no list goes
/// on (it's code).
TextEditingValue lineInBox(TextEditingValue v) {
  final s = v.selection;
  final text = v.text;
  final from = s.start == 0 ? 0 : text.lastIndexOf('\n', s.start - 1) + 1;
  var i = from;
  while (i < s.start && _blank(text.codeUnitAt(i))) {
    i++;
  }
  final put = '\n${text.substring(from, i)}';
  return TextEditingValue(
    text: text.replaceRange(s.start, s.end, put),
    selection: TextSelection.collapsed(offset: s.start + put.length),
  );
}

/// A first line of code put in [b], empty, the caret on it: the line key
/// on the label's row, which never splits the word.
TextEditingValue firstLine(TextEditingValue v, CodeBox b) => TextEditingValue(
  text: v.text.replaceRange(b.body - 1, b.body - 1, '\n'),
  selection: TextSelection.collapsed(offset: b.body),
);

/// The caret moved to the start of the line after [b]. One is added when
/// [b] ends the text, or when the next line opens another box (so ↓ never
/// lands in the next box's fence).
TextEditingValue leaveDown(TextEditingValue v, CodeBox b, List<CodeBox> all) {
  final text = v.text;
  final add = b.end == text.length || all.any((o) => o.start == b.end + 1);
  return TextEditingValue(
    text: add ? text.replaceRange(b.end, b.end, '\n') : text,
    selection: TextSelection.collapsed(offset: b.end + 1),
  );
}

/// The caret moved to the end of the line before [b]. One is added when
/// [b] starts the text, or when the line before closes another box.
TextEditingValue leaveUp(TextEditingValue v, CodeBox b, List<CodeBox> all) {
  final text = v.text;
  final add = b.start == 0 || all.any((o) => o.end == b.start - 1);
  return TextEditingValue(
    text: add ? text.replaceRange(b.start, b.start, '\n') : text,
    selection: TextSelection.collapsed(offset: add ? b.start : b.start - 1),
  );
}

/// Whether [b] holds nothing: one empty line.
bool isEmptyBox(String text, CodeBox b) =>
    b.close == b.body + 1 && text[b.body] == '\n';

/// Whether Backspace at [at] takes [b] away whole: [b] is empty and the
/// caret is where its code would be.
bool removesBox(String text, CodeBox b, int at) =>
    isEmptyBox(text, b) && at == b.body;

/// [v] without [b]'s lines, the caret on the line they leave.
TextEditingValue removeBox(TextEditingValue v, CodeBox b) => TextEditingValue(
  text: v.text.replaceRange(b.start, b.end, ''),
  selection: TextSelection.collapsed(offset: b.start),
);

/// Where Backspace ([back]) or Delete at [at] only moves the caret, so it
/// never takes a fence's character, which is drawn as nothing (ADR 0160),
/// nor joins a box's code to its fences or a fence to the text around the
/// box, which would end the block; null where it deletes as usual. At the
/// label's start, or the empty label's place on a bare opener, Backspace
/// stays. Outside, only when the line beyond isn't empty (an empty one is
/// deleted as usual).
int? edgeStop(String text, CodeBox b, int at, {required bool back}) {
  bool filled(int from) => from < text.length && text[from] != '\n';
  final (from, to) = labelOf(text, b);
  if (back) {
    if (at == b.body) return to;
    if (at == from) return at;
    if (at == b.end + 1 && filled(at)) return b.close - 1;
    return null;
  }
  if (at == to) return b.body;
  if (at == b.close - 1) return b.end < text.length ? b.end + 1 : at;
  if (at == b.start - 1 && at > 0 && text[at - 1] != '\n') return from;
  return null;
}

/// Whether the line at [at], its start, is empty.
bool emptyLine(String text, int at) =>
    at == text.length || text.codeUnitAt(at) == _nl;

/// [v] without the empty line after [b], the caret on its code's end:
/// Backspace on that line, an edge a held key stops at.
TextEditingValue dropLineAfter(TextEditingValue v, CodeBox b) =>
    TextEditingValue(
      text: v.text.replaceRange(b.end, b.end + 1, ''),
      selection: TextSelection.collapsed(offset: b.close - 1),
    );

/// Where a box's opening row draws something the caret may rest on: its
/// language word, or, on a bare opener, the empty place at the line's end
/// where one is typed (the same spot twice).
(int, int) labelOf(String text, CodeBox b) =>
    languageOf(text, b) ?? (b.body - 1, b.body - 1);

/// Whether [s] lies in [b]'s lines of code, for Tab: from the start of the
/// first to the end of the last, not on a fence.
bool inCode(CodeBox b, TextSelection s) =>
    b.close > b.body && s.start >= b.body && s.end <= b.close - 1;

/// Tab in code: four spaces at a caret, or each line the selection touches
/// indented by four (empty lines left alone), the selection kept on them.
TextEditingValue indent(TextEditingValue v) {
  final s = v.selection;
  if (s.isCollapsed) {
    return TextEditingValue(
      text: v.text.replaceRange(s.start, s.end, _tab),
      selection: TextSelection.collapsed(offset: s.start + _tab.length),
    );
  }
  return _eachLine(v, (line) => line.isEmpty ? 0 : -_tab.length);
}

/// ⇧Tab in code: up to four leading spaces, or one tab, taken off each
/// line the selection touches.
TextEditingValue outdent(TextEditingValue v) => _eachLine(v, (line) {
  if (line.startsWith('\t')) return 1;
  var n = 0;
  while (n < _tab.length && n < line.length && line[n] == ' ') {
    n++;
  }
  return n;
});

/// [v] with each line its selection touches changed at its start: [cut]
/// gives how many characters to take off it, or, negative, how many
/// spaces to put on. A selection ending at a line's start leaves that line.
TextEditingValue _eachLine(TextEditingValue v, int Function(String) cut) {
  final s = v.selection;
  final text = v.text;
  final edits = <(int, int, String)>[]; // where, what's taken, what's put
  var at = s.start == 0 ? 0 : text.lastIndexOf('\n', s.start - 1) + 1;
  while (true) {
    final nl = text.indexOf('\n', at);
    final n = cut(text.substring(at, nl < 0 ? text.length : nl));
    if (n != 0) edits.add((at, n > 0 ? n : 0, n < 0 ? ' ' * -n : ''));
    if (nl < 0 || nl + 1 >= s.end) break;
    at = nl + 1;
  }
  var out = text;
  for (final (at, take, put) in edits.reversed) {
    out = out.replaceRange(at, at + take, put);
  }
  int moved(int o) {
    var by = 0;
    for (final (at, take, put) in edits) {
      if (o < at) break;
      by += put.length - (o - at < take ? o - at : take);
    }
    return o + by;
  }

  return TextEditingValue(
    text: out,
    selection: TextSelection(
      baseOffset: moved(s.baseOffset),
      extentOffset: moved(s.extentOffset),
    ),
  );
}

/// The box's own closing fence typed by hand on its last line of code
/// (ADR 0169): the line typed goes, and the caret is put on the line after
/// the closing fence that's there, as an editor steps over a closing
/// bracket. So the old habit, a fence, ⇧⏎, the code, ⇧⏎ and the fence
/// again, ends with one block, not a stray fence. [old] to [now] must be
/// one character typed at a caret, or committed there by a dead key or an
/// input method ([typedFrom]); null where nothing changes.
TextEditingValue? closerTypedThrough(
  TextEditingValue old,
  TextEditingValue now,
) {
  if (_composes(now)) return null;
  final was = typedFrom(old, now);
  final s = was.selection;
  if (!s.isValid || !s.isCollapsed) return null;
  final at = s.baseOffset;
  if (now.text.length != was.text.length + 1) return null;
  final c = now.text[at];
  if (c != '`' && c != '~') return null;
  if (now.text != was.text.replaceRange(at, at, c)) return null;
  for (final b in boxesOf(was.text)) {
    if (b.close <= b.body || at < b.body || at >= b.close) continue;
    final from = was.text.lastIndexOf('\n', at - 1) + 1;
    if (was.text.indexOf('\n', at) != b.close - 1) return null; // last line
    final line = now.text.substring(from, b.close);
    final before = was.text.substring(from, b.close - 1);
    if (!closesFence(line, b.fence) || closesFence(before, b.fence)) {
      return null;
    }
    // Past the box: its closing fence is drawn as nothing, so the caret
    // goes to the line after it, one added when the box ends the text.
    final end = from + b.end - b.close;
    var text = now.text.replaceRange(from, b.close + 1, '');
    if (end == text.length) text = '$text\n';
    return TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(offset: end + 1),
    );
  }
  return null;
}

/// [old] as the edit to [now] is read as typing: where [now] commits what
/// [old] was composing (a dead key's accent, an input method's word), [old]
/// without that marked text, the caret where it began, so the commit reads
/// as the characters typed there; [old] as it is otherwise.
TextEditingValue typedFrom(TextEditingValue old, TextEditingValue now) {
  final c = old.composing;
  if (!_composes(old) || _composes(now) || c.end > old.text.length) {
    return old;
  }
  return TextEditingValue(
    text: old.text.replaceRange(c.start, c.end, ''),
    selection: TextSelection.collapsed(offset: c.start),
  );
}

bool _composes(TextEditingValue v) =>
    v.composing.isValid && !v.composing.isCollapsed;

/// The prompt box's typed closing fence stepped over
/// ([closerTypedThrough]), when [on] says the box draws code boxes now.
class CloserTypedThrough extends TextInputFormatter {
  new({required this.on});

  final bool Function(String text) on;

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    if (!on(oldValue.text)) return newValue;
    return closerTypedThrough(oldValue, newValue) ?? newValue;
  }
}

const _tab = '    ';
const _nl = 0x0A;
const _tick = 0x60;
const _tilde = 0x7E;

bool _blank(int c) => c == 0x20 || c == 0x09;
