import 'dart:async';
import 'dart:math' show min;

import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/composer_code.dart';
import 'package:nushi/editor/syntax.dart' show codeCaptures, maxBlock;
import 'package:nushi/motion/motion.dart' show Waits;
import 'package:nushi/theme/tokens.dart';

// A code box's code in its language's colours (ADR 0169), as the
// transcript colours the block once it's sent: the same highlighter
// ([codeCaptures]), the same inks, colour only.

/// A box's language as the transcript reads a fence's: the first word of
/// what follows the opening fence (`ruby` of ```` ```ruby title=a.rb ````),
/// or null when nothing does.
String? boxLanguage(String text, CodeBox b) {
  final (from, to) = languageOf(text, b) ?? (0, 0);
  if (from == to) return null;
  final space = text.indexOf(' ', from);
  return text.substring(from, space < 0 || space > to ? to : space);
}

/// The syntax colours of one box's code boxes, as one layer for
/// [paintedSpan]: each token in its capture's ink from the theme's
/// [Tokens.syntax], as a message's code block draws it, by colour alone.
/// A theme's bold or italic (Nord's and others' doc tags are bold) is
/// left out, so no glyph changes width and no row its height: the caret,
/// the selection, the fences drawn as nothing and the label stay where
/// they were.
///
/// A box's tokens are kept by its language and code, so typing in one box
/// highlights that box again and no other, and a caret moving changes
/// nothing; the layer is kept whole while the text and the theme are the
/// same. A language the highlighter doesn't know, or code past
/// [maxBlock] characters (the transcript's own cap), is drawn in one ink.
///
/// Highlighting is whole-box work on the UI thread, so a box only redoes
/// it at once while its code is [typedNow] characters or less, or when it
/// first shows. A larger box being typed in keeps drawing its last tokens,
/// moved along by the edit (those the edit touches go plain), and is
/// highlighted again once typing pauses for [pause], when [onLater] asks
/// for the box to be drawn again.
class BoxColours {
  new({this.onLater});

  /// Asks for the text to be drawn again, after a pause in typing in a
  /// large box; without it, every box is highlighted at once.
  final VoidCallback? onLater;

  /// The most code a box highlights again on every key.
  static const typedNow = 2000;

  /// The pause in typing a larger box waits for.
  static const Duration pause = Waits.typing;

  /// Highlights a box's code; a test counts the calls through it.
  @visibleForTesting
  static List<int>? Function(String language, String code) highlight =
      codeCaptures;

  var _kept = <(String, String), List<int>?>{};
  var _last = <(String, String, List<int>?)?>[];
  String? _text;
  List<CodeBox>? _boxes;
  Tokens? _tokens;
  List<SpanPaint> _paints = const [];
  Timer? _later;
  bool _due = false;

  /// The colours of [boxes]' code in [text], in [t]'s inks.
  List<SpanPaint> of(String text, List<CodeBox> boxes, Tokens t) {
    if (boxes.isEmpty) {
      _forget();
      return const [];
    }
    if (identical(boxes, _boxes) && text == _text && identical(t, _tokens)) {
      return _paints;
    }
    final kept = <(String, String), List<int>?>{};
    final last = <(String, String, List<int>?)?>[];
    final inks = <int, TextStyle>{};
    final out = <SpanPaint>[];
    var waiting = false;
    for (final (i, b) in boxes.indexed) {
      final language = boxLanguage(text, b);
      if (language == null) {
        last.add(null);
        continue;
      }
      final code = text.substring(b.body, b.close - 1);
      final key = (language, code);
      final before = boxes.length == _last.length ? _last[i] : null;
      List<int>? spans;
      if (kept.containsKey(key)) {
        spans = kept[key];
      } else if (_kept.containsKey(key)) {
        spans = kept[key] = _kept[key];
      } else if (_due ||
          onLater == null ||
          code.length <= typedNow ||
          before == null ||
          before.$1 != language) {
        spans = kept[key] = highlight(language, code);
      } else {
        // Typed in a large box: its last tokens, moved, until a pause.
        final was = before.$3;
        spans = was == null ? null : moved(before.$2, code, was);
        waiting = true;
      }
      last.add((language, code, spans));
      if (spans == null) continue;
      for (var i = 0; i + 2 < spans.length; i += 3) {
        final from = b.body + spans[i];
        out.add((
          from,
          from + spans[i + 1],
          inks[spans[i + 2]] ??= TextStyle(
            color: t.ink(Capture.values[spans[i + 2]]).color,
          ),
        ));
      }
    }
    _later?.cancel();
    _later = waiting ? Timer(pause, _paused) : null;
    _due = false;
    _kept = kept;
    _last = last;
    _text = text;
    _boxes = boxes;
    _tokens = t;
    return _paints = out;
  }

  void _paused() {
    _later = null;
    _due = true;
    _text = null;
    onLater?.call();
  }

  void _forget() {
    _later?.cancel();
    _later = null;
    _kept = {};
    _last = [];
    _boxes = null;
  }

  /// Stops a pending highlight: for a box going away.
  void dispose() => _forget();
}

/// [spans] (start, length and capture, as [codeCaptures] gives them) of
/// [was] moved to fit [now]: a token before the edit stays, one after it
/// moves by the length the edit added or took, and one the edit touches
/// is dropped.
@visibleForTesting
List<int> moved(String was, String now, List<int> spans) {
  final most = min(was.length, now.length);
  var head = 0;
  while (head < most && was.codeUnitAt(head) == now.codeUnitAt(head)) {
    head++;
  }
  var tail = 0;
  while (tail < most - head &&
      was.codeUnitAt(was.length - 1 - tail) ==
          now.codeUnitAt(now.length - 1 - tail)) {
    tail++;
  }
  final editEnd = was.length - tail;
  final by = now.length - was.length;
  return [
    for (var i = 0; i + 2 < spans.length; i += 3)
      if (spans[i] + spans[i + 1] <= head) ...[
        spans[i],
        spans[i + 1],
        spans[i + 2],
      ] else if (spans[i] >= editEnd) ...[
        spans[i] + by,
        spans[i + 1],
        spans[i + 2],
      ],
  ];
}
