import 'dart:math' as math;

import 'package:flutter/rendering.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/motion/disclosure.dart' show TurnChevron;
import 'package:nushi/theme/theme.dart';

/// The words of the report's fold. They stay as it opens; only its
/// chevron turns.
const showAllWords = 'Show all';

/// The run's report on the Memory page's dream card, as the dream wrote
/// it, drawn as Markdown ([AgentMarkdown]): its first few lines, faded at
/// the cut, with **Show all** at the right of its name for the rest. The
/// fold shows only for a report taller than its few lines, and appears in
/// its own place, so nothing moves when it comes; it is the card's last
/// part but the earlier dreams, so opening it moves no control.
class DreamReport extends StatefulWidget {
  const new(this.report, {super.key});

  final String report;

  /// The report's height while folded: about five lines of it, the last
  /// fading out.
  static const folded = 120.0;

  @override
  State<DreamReport> createState() => _DreamReportState();
}

class _DreamReportState extends State<DreamReport> {
  bool _open = false;

  /// The report is taller than [DreamReport.folded].
  bool _cut = false;

  void _measured(bool cut) {
    if (mounted && cut != _cut) setState(() => _cut = cut);
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final faded = _cut && !_open;
    Widget body = _Capped(
      cap: _open ? null : DreamReport.folded,
      onCut: _measured,
      child: AgentMarkdown(widget.report),
    );
    if (faded) {
      body = ShaderMask(
        blendMode: BlendMode.dstIn,
        shaderCallback: (r) => const LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          stops: [0.7, 1],
          // design: a fade's mask, of which only the alpha counts.
          colors: [Color(0xFFFFFFFF), Color(0x00FFFFFF)],
        ).createShader(r),
        child: body,
      );
    }
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SizedBox(
            height: 24,
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    'Report',
                    style: theme.ui(t.text, weight: FontWeight.w500),
                  ),
                ),
                if (_cut)
                  Tap(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 4,
                      vertical: 3,
                    ),
                    onTap: () => setState(() => _open = !_open),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      spacing: 4,
                      children: [
                        TurnChevron(open: _open),
                        Text(
                          showAllWords,
                          style: theme.ui(
                            t.textSecondary,
                            weight: FontWeight.w500,
                          ),
                        ),
                      ],
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 2),
          body,
        ],
      ),
    );
  }
}

/// [child] at its own height up to [cap] (none: all of it), clipped to
/// that, saying through [onCut] after the frame whether it is taller.
class _Capped extends SingleChildRenderObjectWidget {
  const new({required this.cap, required this.onCut, super.child});

  final double? cap;
  final ValueChanged<bool> onCut;

  @override
  RenderObject createRenderObject(BuildContext context) =>
      _RenderCapped(cap, onCut);

  @override
  void updateRenderObject(BuildContext context, _RenderCapped renderObject) =>
      renderObject
        ..cap = cap
        ..onCut = onCut;
}

class _RenderCapped extends RenderProxyBox {
  new(this._cap, this.onCut);

  ValueChanged<bool> onCut;

  /// The height it stops at; the last one held while open, to measure by.
  double? _cap;
  double _folded = DreamReport.folded;
  double? get cap => _cap;
  set cap(double? v) {
    if (v == _cap) return;
    _cap = v;
    if (v != null) _folded = v;
    markNeedsLayout();
  }

  bool? _cut;
  double _full = 0;
  final _clip = LayerHandle<ClipRectLayer>();

  @override
  void performLayout() {
    final c = child;
    if (c == null) {
      size = constraints.smallest;
      return;
    }
    c.layout(
      constraints.copyWith(minHeight: 0, maxHeight: double.infinity),
      parentUsesSize: true,
    );
    _full = c.size.height;
    final cap = _cap;
    final height = cap == null ? _full : math.min(_full, cap);
    size = constraints.constrain(Size(c.size.width, height));
    final cut = _full > _folded + 0.5;
    if (cut != _cut) {
      _cut = cut;
      WidgetsBinding.instance.addPostFrameCallback((_) => onCut(cut));
    }
  }

  @override
  bool hitTest(BoxHitTestResult result, {required Offset position}) =>
      size.contains(position) && super.hitTest(result, position: position);

  @override
  void paint(PaintingContext context, Offset offset) {
    if (child == null) return;
    if (size.height >= _full) {
      _clip.layer = null;
      super.paint(context, offset);
      return;
    }
    _clip.layer = context.pushClipRect(
      needsCompositing,
      offset,
      Offset.zero & size,
      super.paint,
      oldLayer: _clip.layer,
    );
  }

  @override
  void dispose() {
    _clip.layer = null;
    super.dispose();
  }
}
