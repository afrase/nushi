import 'dart:math';

import 'package:flutter/foundation.dart';

/// A text a JSON reading goes over: its length, a piece of it, and where
/// a line starts (offsets in UTF-16 units, lines broken by `\n`). An
/// editor's document hands out pieces without joining the whole, so a
/// read near the caret costs what it reads, not the file.
final class JsonText {
  const new({
    required this.length,
    required this.slice,
    required this.lineStart,
  });

  /// [text] whole.
  new of(String text)
    : length = text.length,
      slice = text.substring,
      lineStart = ((at) => at == 0 ? 0 : text.lastIndexOf('\n', at - 1) + 1);

  final int length;

  /// The text from `start` to `end`.
  final String Function(int start, int end) slice;

  /// Where the line holding `offset` starts.
  final int Function(int offset) lineStart;
}

enum JsonTokenKind {
  open,
  close,
  openList,
  closeList,
  colon,
  comma,
  string,
  word,
  comment,
}

/// A token from `start` to `end`. `open`: a comment the caret is still in
/// at its end (a `//` one, or a `/*` one never closed).
typedef JsonToken = ({JsonTokenKind kind, int start, int end, bool open});

/// The tokens of a [JsonText] from [pos] on, one at a time and read
/// tolerantly: a string ends at its closing quote, or unclosed at its
/// line's end; a comment unclosed at the text's end; anything else that
/// isn't punctuation or space is a word.
final class JsonLexer {
  new(this.text, this.pos);

  final JsonText text;

  /// Where the next token is looked for.
  int pos;

  /// How many tokens every lexer has read: what a cost test bounds.
  @visibleForTesting
  static int read = 0;

  static const _chunk = 4096;
  String _buf = '';
  int _from = 0;

  int _unit(int i) {
    if (i < _from || i >= _from + _buf.length) {
      _from = i;
      _buf = text.slice(i, min(text.length, i + _chunk));
    }
    return _buf.codeUnitAt(i - _from);
  }

  /// The next token; null at the text's end.
  JsonToken? next() {
    final n = text.length;
    while (pos < n && _space(_unit(pos))) {
      pos++;
    }
    if (pos >= n) return null;
    final i = pos;
    final c = _unit(i);
    final d = i + 1 < n ? _unit(i + 1) : -1;
    final JsonToken t;
    if (c == 0x2f && d == 0x2f) {
      var j = i + 2;
      while (j < n && _unit(j) != 0x0a) {
        j++;
      }
      t = (kind: JsonTokenKind.comment, start: i, end: j, open: true);
    } else if (c == 0x2f && d == 0x2a) {
      var j = i + 2;
      var closed = false;
      while (j < n) {
        if (_unit(j) == 0x2a && j + 1 < n && _unit(j + 1) == 0x2f) {
          j += 2;
          closed = true;
          break;
        }
        j++;
      }
      t = (kind: JsonTokenKind.comment, start: i, end: j, open: !closed);
    } else if (c == 0x22) {
      t = (
        kind: JsonTokenKind.string,
        start: i,
        end: _stringEnd(i),
        open: false,
      );
    } else if (_punct[c] case final kind?) {
      t = (kind: kind, start: i, end: i + 1, open: false);
    } else {
      var j = i + 1;
      while (j < n && !_endsWord(j)) {
        j++;
      }
      t = (kind: JsonTokenKind.word, start: i, end: j, open: false);
    }
    pos = t.end;
    read++;
    return t;
  }

  /// Where the string opening at [i] ends: past its closing quote, else
  /// at its line's end.
  int _stringEnd(int i) {
    final n = text.length;
    var j = i + 1;
    while (j < n) {
      final d = _unit(j);
      if (d == 0x22) return j + 1;
      if (d == 0x0a || d == 0x0d) break;
      // An escape takes the next unit, but never a line's break.
      j += d == 0x5c && j + 1 < n && !_lineBreak(_unit(j + 1)) ? 2 : 1;
    }
    return min(j, n);
  }

  bool _endsWord(int i) {
    final c = _unit(i);
    if (_space(c) || c == 0x22 || _punct.containsKey(c)) return true;
    if (c != 0x2f || i + 1 >= text.length) return false;
    final next = _unit(i + 1);
    return next == 0x2f || next == 0x2a;
  }

  static bool _space(int c) => c == 0x20 || c == 0x09 || c == 0x0a || c == 0x0d;

  static bool _lineBreak(int c) => c == 0x0a || c == 0x0d;

  static const Map<int, JsonTokenKind> _punct = {
    0x7b: JsonTokenKind.open,
    0x7d: JsonTokenKind.close,
    0x5b: JsonTokenKind.openList,
    0x5d: JsonTokenKind.closeList,
    0x3a: JsonTokenKind.colon,
    0x2c: JsonTokenKind.comma,
  };
}
