import 'package:flutter/painting.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/composer_code.dart';
import 'package:nushi/theme/theme.dart';

/// The code boxes' fences as one layer for [paintedSpan] (ADR 0169): each
/// box's fence characters drawn as nothing, as a hidden marker is (ADR
/// 0160), so the panel holds only the code; and its language word, the
/// one thing left on its opening row, as the panel's label: the code font
/// a size down, heavier and muted, on a chip the panel paints
/// (`CodePanels`). The rows stay, the strut's height, so no line, glyph or
/// caret moves.
///
/// Syntax colours for a box's code would be one more layer of colours
/// only, over its lines, keyed by [languageOf]; none are drawn yet.
List<SpanPaint> boxPaints(
  String text,
  List<CodeBox> boxes,
  TextStyle base,
  NushiTheme theme,
) {
  if (boxes.isEmpty) return const [];
  final label = TextStyle(
    fontSize: (base.fontSize ?? 14) * labelScale,
    fontWeight: FontWeight.w600,
    color: theme.t.textMuted,
  );
  final out = <SpanPaint>[];
  for (final b in boxes) {
    if (languageOf(text, b) case (final from, final to)) {
      out
        ..add((b.start, from, _gone))
        ..add((from, to, label))
        ..add((to, b.body - 1, _gone));
    } else {
      out.add((b.start, b.body - 1, _gone));
    }
    out.add((b.close, b.end, _gone));
  }
  return [
    for (final p in out)
      if (p.$1 < p.$2) p,
  ];
}

/// The label's size against the box's text.
const labelScale = 0.75;

// A fence kept in the text but not drawn (no size, no spacing: the box's
// text inherits the theme's letter spacing, which a glyph of no size would
// still take).
// design: a marker kept in the text but not drawn.
const _gone = TextStyle(fontSize: 0, letterSpacing: 0);
