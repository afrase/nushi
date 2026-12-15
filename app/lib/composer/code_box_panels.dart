import 'dart:math' as math;

import 'package:flutter/rendering.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/theme.dart';

/// [child], the prompt box's text field on [text] and [focus], with each
/// code box (ADR 0169) drawn as a panel behind its lines: code's sunk fill
/// (a step deeper on a light theme), a hairline and the transcript's
/// code-block corner, from just above its opening fence's row to the
/// bottom of its closing one, as wide as the field and [bleed] past it on
/// each side. Painted behind the field, so no
/// glyph, line height or caret moves; the fence rows are its padding.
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
    // step more, and a firmer hairline, so the box reads as one.
    final light = t.brightness == Brightness.light;
    final fill = light
        ? Color.alphaBlend(t.text.withValues(alpha: 0.06), t.codeBlock)
        : t.codeBlock;
    final edge = light ? t.line.withValues(alpha: t.line.a * 2) : t.line;
    return Stack(
      fit: StackFit.passthrough,
      clipBehavior: Clip.none,
      children: [
        Positioned(
          left: -bleed,
          right: -bleed,
          top: 0,
          bottom: 0,
          child: _Panels(text, focus, fill: fill, edge: edge),
        ),
        child,
      ],
    );
  }
}

class _Panels extends LeafRenderObjectWidget {
  const new(this.text, this.focus, {required this.fill, required this.edge});

  final ComposerText text;
  final FocusNode focus;
  final Color fill;
  final Color edge;

  @override
  RenderCodePanels createRenderObject(BuildContext context) =>
      RenderCodePanels(text, focus, fill: fill, edge: edge);

  @override
  void updateRenderObject(BuildContext context, RenderCodePanels r) => r
    ..text = text
    ..focus = focus
    ..fill = fill
    ..edge = edge;
}

/// [CodePanels]' painter: it finds the field's [RenderEditable] through its
/// focus node as it paints, and paints again when the text or the caret
/// changes or the field scrolls.
class RenderCodePanels extends RenderBox {
  new(this._text, this.focus, {required this._fill, required this._edge});

  ComposerText _text;
  ComposerText get text => _text;
  set text(ComposerText v) {
    if (identical(v, _text)) return;
    if (attached) _text.removeListener(markNeedsPaint);
    _text = v;
    if (attached) _text.addListener(markNeedsPaint);
    markNeedsPaint();
  }

  FocusNode focus;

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

  ViewportOffset? _scroll; // the field's, followed while it's there

  /// The panels last painted, in this box's coordinates: for tests.
  @visibleForTesting
  List<Rect> debugPanels = const [];

  /// Where the panels last painted were cut, in this box's coordinates:
  /// for tests.
  @visibleForTesting
  Rect debugClip = Rect.zero;

  /// How far a panel reaches above its opening row.
  static const _lift = 3.0;

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    _text.addListener(markNeedsPaint);
  }

  @override
  void detach() {
    _text.removeListener(markNeedsPaint);
    _follow(null);
    super.detach();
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
    final field = focus.context?.findAncestorStateOfType<EditableTextState>();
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
    // A fence's backticks sit high in their row: the panel starts a little
    // above the opening row so they're inside it, not on its edge, as far
    // as there's room above, and never closer than a seam to the box
    // before. A box scrolled up past the field's top is cut there.
    final panels = <Rect>[];
    for (final b in boxes) {
      final rowTop = at.dy + middle(b.start) - row / 2;
      var top = rowTop - _lift;
      if (rowTop >= at.dy - 0.5) top = math.max(top, clip.top);
      if (panels.lastOrNull case final last? when top < last.bottom + 2) {
        top = last.bottom + 2;
      }
      panels.add(
        Rect.fromLTRB(0, top, size.width, at.dy + middle(b.end) + row / 2 - 1),
      );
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
    canvas.restore();
  }
}
