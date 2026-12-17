import 'dart:math' as math;

import 'package:flutter/rendering.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_paint.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/theme.dart';

/// [child], the prompt box's text field on [text] and [focus], with each
/// code box (ADR 0169) drawn as a panel behind its lines: code's sunk fill
/// (a step deeper on a light theme), a hairline and the transcript's
/// code-block corner, as wide as the field and [bleed] past it on each
/// side. The fences draw nothing (`boxPaints`), and the panel holds only
/// the code: it runs from the middle of the opening fence's row to the
/// middle of the closing one's, half a row of padding inside and half a
/// row of space outside. A language word on the opening row is the
/// panel's label, on a chip, and the panel takes in that row; so it does
/// with the caret at a bare opener's end while the field has the focus,
/// where a muted `language` shows what typing there adds. Painted behind
/// the field, so no glyph, line height or caret moves.
class CodePanels extends StatelessWidget {
  const new({
    required this.text,
    required this.focus,
    required this.child,
    this.bleed = 0,
    super.key,
  });

  final ComposerText text;
  final FocusNode focus;
  final double bleed;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    // Light, code's fill is only a step off the card: the panel takes a
    // step more (`codePanel`), and a firmer hairline, so the box reads as
    // one.
    final fill = t.codePanel;
    final edge = t.brightness == Brightness.light
        ? t.line.withValues(alpha: t.line.a * 2)
        : t.line;
    final theme = NushiTheme.of(context);
    final hint = theme
        .code(t.hintOn(fill), size: 14 * labelScale)
        .copyWith(fontWeight: FontWeight.w600);
    return Stack(
      fit: StackFit.passthrough,
      clipBehavior: Clip.none,
      children: [
        Positioned(
          left: -bleed,
          right: -bleed,
          top: 0,
          bottom: 0,
          child: _Panels(
            text,
            focus,
            fill: fill,
            edge: edge,
            chip: t.codeLabelChip,
            hint: hint,
          ),
        ),
        child,
      ],
    );
  }
}

class _Panels extends LeafRenderObjectWidget {
  const new(
    this.text,
    this.focus, {
    required this.fill,
    required this.edge,
    required this.chip,
    required this.hint,
  });

  final ComposerText text;
  final FocusNode focus;
  final Color fill;
  final Color edge;
  final Color chip;
  final TextStyle hint;

  @override
  RenderCodePanels createRenderObject(BuildContext context) => RenderCodePanels(
    text,
    focus,
    fill: fill,
    edge: edge,
    chip: chip,
    hint: hint,
  );

  @override
  void updateRenderObject(BuildContext context, RenderCodePanels r) => r
    ..text = text
    ..focus = focus
    ..fill = fill
    ..edge = edge
    ..chip = chip
    ..hint = hint;
}

/// [CodePanels]' painter: it finds the field's [RenderEditable] through its
/// focus node as it paints, and paints again when the text or the caret
/// changes, the field scrolls, or the focus comes or goes.
class RenderCodePanels extends RenderBox {
  new(
    this._text,
    this._focus, {
    required this._fill,
    required this._edge,
    required this._chip,
    required this._hint,
  });

  ComposerText _text;
  ComposerText get text => _text;
  set text(ComposerText v) {
    if (identical(v, _text)) return;
    if (attached) _text.removeListener(markNeedsPaint);
    _text = v;
    if (attached) _text.addListener(markNeedsPaint);
    markNeedsPaint();
  }

  FocusNode _focus;
  FocusNode get focus => _focus;
  set focus(FocusNode v) {
    if (identical(v, _focus)) return;
    if (attached) _focus.removeListener(markNeedsPaint);
    _focus = v;
    if (attached) _focus.addListener(markNeedsPaint);
    markNeedsPaint();
  }

  Color _fill;
  Color get fill => _fill;
  set fill(Color v) {
    if (v == _fill) return;
    _fill = v;
    markNeedsPaint();
  }

  Color _edge;
  Color get edge => _edge;
  set edge(Color v) {
    if (v == _edge) return;
    _edge = v;
    markNeedsPaint();
  }

  Color _chip;
  Color get chip => _chip;
  set chip(Color v) {
    if (v == _chip) return;
    _chip = v;
    markNeedsPaint();
  }

  TextStyle _hint;
  TextStyle get hint => _hint;
  set hint(TextStyle v) {
    if (v == _hint) return;
    _hint = v;
    _placeholder?.dispose();
    _placeholder = null;
    markNeedsPaint();
  }

  TextPainter? _placeholder; // the empty label's `language`, laid out once

  ViewportOffset? _scroll; // the field's, followed while it's there

  /// The panels last painted, in this box's coordinates: for tests.
  @visibleForTesting
  List<Rect> debugPanels = const [];

  /// Where the panels last painted were cut, in this box's coordinates:
  /// for tests.
  @visibleForTesting
  Rect debugClip = Rect.zero;

  /// How far the panels may show above the field's text, into its
  /// padding: a labelled box on the first row keeps its top edge.
  static const _lift = 3.0;

  /// How far a labelled panel's top is below its opening row's top: the
  /// label's chip sits inside it, and the line above keeps its descenders
  /// clear.
  static const _labelInset = 2.0;

  /// How far a label's chip is inside its row, above and below (the code
  /// font's word sits low in it, on the row's baseline, its descenders
  /// kept inside), and reaches past its word: a few pixels of the panel's
  /// fill show between the chip and the hairline above.
  static const _chipTop = 6.0;
  static const _chipBottom = 1.0;
  static const _chipPad = 5.0;

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    _text.addListener(markNeedsPaint);
    _focus.addListener(markNeedsPaint);
  }

  @override
  void detach() {
    _text.removeListener(markNeedsPaint);
    _focus.removeListener(markNeedsPaint);
    _follow(null);
    super.detach();
  }

  @override
  void dispose() {
    _placeholder?.dispose();
    super.dispose();
  }

  void _follow(ViewportOffset? scroll) {
    if (identical(scroll, _scroll)) return;
    _scroll?.removeListener(markNeedsPaint);
    _scroll = scroll?..addListener(markNeedsPaint);
  }

  @override
  bool get sizedByParent => true;

  @override
  Size computeDryLayout(BoxConstraints constraints) => constraints.biggest;

  @override
  void paint(PaintingContext context, Offset offset) {
    debugPanels = const [];
    final boxes = _text.boxes;
    final field = _focus.context?.findAncestorStateOfType<EditableTextState>();
    final editable = field?.renderEditable;
    _follow(editable?.offset);
    if (boxes.isEmpty ||
        editable == null ||
        !editable.attached ||
        !editable.hasSize) {
      return;
    }
    final at = globalToLocal(editable.localToGlobal(Offset.zero));
    // A row's middle is its caret's (centered on a Mac, the line's full
    // height elsewhere), and every row is the strut's height: a glyph's own
    // box is only as tall as its font, and a code font's sits lower.
    final row = editable.preferredLineHeight;
    double middle(int offset) =>
        editable.getLocalRectForCaret(TextPosition(offset: offset)).center.dy;
    // Panels show over the field's text and as far above it as the lift,
    // into its padding: a box on the first row keeps its top edge.
    final clip = Rect.fromLTRB(
      0,
      math.max(0, at.dy - _lift),
      size.width,
      at.dy + editable.size.height,
    );
    final text = _text.text;
    final sel = _text.selection;
    // Only where the caret shows: the field has the focus.
    bool typingLabel(CodeBox b) =>
        _focus.hasFocus &&
        sel.isValid &&
        sel.isCollapsed &&
        sel.baseOffset == b.body - 1;
    // The panel's top is the opening row's middle, or, with a label or the
    // caret where one is typed, near that row's top; never closer than a
    // seam to the box before. A box scrolled up past the field's top is
    // cut there.
    final panels = <Rect>[];
    final chips = <Rect>[];
    final slots = <Offset>[];
    for (final b in boxes) {
      final rowTop = at.dy + middle(b.start) - row / 2;
      final language = languageOf(text, b);
      // The caret where a language is typed is as tall as the row: the
      // panel takes in all of it.
      var top = language != null
          ? rowTop + _labelInset
          : typingLabel(b)
          ? rowTop - 1
          : rowTop + row / 2;
      if (rowTop >= at.dy - 0.5) top = math.max(top, clip.top);
      if (panels.lastOrNull case final last? when top < last.bottom + 2) {
        top = last.bottom + 2;
      }
      panels.add(Rect.fromLTRB(0, top, size.width, at.dy + middle(b.end)));
      if (language case (final from, final to)) {
        final word = editable.getBoxesForSelection(
          TextSelection(baseOffset: from, extentOffset: to),
        );
        if (word.isEmpty) continue;
        final left = word.map((w) => w.left).reduce(math.min);
        final right = word.map((w) => w.right).reduce(math.max);
        chips.add(
          Rect.fromLTRB(
            at.dx + left - _chipPad,
            rowTop + _chipTop,
            at.dx + right + _chipPad,
            rowTop + row - _chipBottom,
          ),
        );
      } else if (typingLabel(b)) {
        final caret = editable.getLocalRectForCaret(
          TextPosition(offset: b.body - 1),
        );
        slots.add(at + Offset(caret.right + 3, caret.center.dy));
      }
    }
    debugPanels = panels;
    debugClip = clip;
    if (panels.isEmpty) return;
    final canvas = context.canvas
      ..save()
      ..clipRect(clip.shift(offset));
    final fill = Paint()..color = _fill;
    final line = Paint()
      ..color = _edge
      ..style = PaintingStyle.stroke;
    for (final p in panels) {
      final r = RRect.fromRectAndRadius(
        p.shift(offset),
        const Radius.circular(NushiTheme.control),
      );
      canvas
        ..drawRRect(r, fill)
        ..drawRRect(r.deflate(0.5), line);
    }
    final chip = Paint()..color = _chip;
    for (final c in chips) {
      canvas.drawRRect(
        RRect.fromRectAndRadius(
          c.shift(offset),
          const Radius.circular(NushiTheme.tag),
        ),
        chip,
      );
    }
    if (slots.isNotEmpty) {
      final tp = _placeholder ??= TextPainter(
        text: TextSpan(text: 'language', style: _hint),
        textDirection: TextDirection.ltr,
      )..layout();
      for (final s in slots) {
        tp.paint(canvas, offset + s - Offset(0, tp.height / 2));
      }
    }
    canvas.restore();
  }
}
