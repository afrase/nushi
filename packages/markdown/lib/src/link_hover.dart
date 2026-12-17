part of 'streaming_markdown.dart';

/// [child], a Markdown body, with a tooltip over the link the pointer
/// rests on, in the theme's look and after its wait ([TooltipTheme]): the
/// words [tip] gives for the link's destination, below the line of the
/// link where the pointer is. Nothing in the body moves: the tooltip's
/// anchor sits over the line, in a stack that passes the body's room on,
/// and takes no pointer, so a click, a right-click or a drag across the
/// link is the body's. A press, the pointer leaving the link, a scroll
/// and new text take it away.
class _LinkHover extends StatefulWidget {
  const new({
    required this.text,
    required this.tip,
    required this.hrefOf,
    required this.child,
  });

  /// The Markdown [child] shows: the tooltip goes when it changes.
  final String text;

  final String Function(String href) tip;

  /// The destination a link's recognizer opens, or null for none.
  final String? Function(GestureRecognizer recognizer) hrefOf;

  final Widget child;

  @override
  State<_LinkHover> createState() => _LinkHoverState();
}

class _LinkHoverState extends State<_LinkHover> {
  final GlobalKey _body = GlobalKey();
  final GlobalKey<TooltipState> _anchor = GlobalKey();

  // The link under the pointer: its recognizer, its destination and the
  // box of its line there, in the stack's coordinates.
  ({GestureRecognizer link, String href, Rect box})? _over;
  Timer? _wait;
  ScrollPosition? _scroll;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final scroll = Scrollable.maybeOf(context)?.position;
    if (scroll != _scroll) {
      _scroll?.removeListener(_hide);
      _scroll = scroll?..addListener(_hide);
    }
  }

  @override
  void didUpdateWidget(_LinkHover old) {
    super.didUpdateWidget(old);
    if (old.text != widget.text) {
      // The box may be another's; this build follows.
      _wait?.cancel();
      _over = null;
    }
  }

  @override
  void dispose() {
    _scroll?.removeListener(_hide);
    _wait?.cancel();
    super.dispose();
  }

  /// Takes the tooltip away; after the frame when asked in one (a scroll
  /// the transcript's layout makes).
  void _hide() {
    _wait?.cancel();
    if (_over == null || !mounted) return;
    final binding = WidgetsBinding.instance;
    if (binding.schedulerPhase == SchedulerPhase.persistentCallbacks) {
      binding.addPostFrameCallback((_) => _hide());
    } else {
      setState(() => _over = null);
    }
  }

  void _hover(PointerHoverEvent e) {
    final at = _linkAt(e.position);
    if (at == null) return _hide();
    if (at.link == _over?.link && at.box == _over?.box) return;
    _wait?.cancel();
    setState(() => _over = at);
    _wait = Timer(
      TooltipTheme.of(context).waitDuration ?? Duration.zero,
      _show,
    );
  }

  /// Shows the tooltip of the link the pointer rests on, once its anchor
  /// is built.
  void _show() {
    if (!mounted || _over == null) return;
    if (_anchor.currentState case final tip?) {
      tip.ensureTooltipVisible();
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) => _show());
    }
  }

  /// The link of the body's text at [global], and the box of its line
  /// there; null over anything else (a chip, a file's name, plain text).
  ({GestureRecognizer link, String href, Rect box})? _linkAt(Offset global) {
    final body = _body.currentContext?.findRenderObject();
    final stack = context.findRenderObject();
    if (body is! RenderBox || stack is! RenderBox || !body.hasSize) {
      return null;
    }
    final result = BoxHitTestResult();
    body.hitTest(result, position: body.globalToLocal(global));
    TextSpan? span;
    for (final entry in result.path) {
      final target = entry.target;
      switch (target) {
        case final TextSpan s when s.recognizer != null:
          span = s;
        case final RenderParagraph p when span != null:
          final href = widget.hrefOf(span.recognizer!);
          final box = href == null ? null : _lineBox(p, span, global);
          if (href == null || box == null) return null;
          return (
            link: span.recognizer!,
            href: href,
            box: MatrixUtils.transformRect(p.getTransformTo(stack), box),
          );
      }
    }
    return null;
  }

  /// The box [span] takes in [p] on the line at [global]: the span may
  /// wrap, and the tooltip goes under the part the pointer is on.
  Rect? _lineBox(RenderParagraph p, TextSpan span, Offset global) {
    var start = -1;
    var at = 0;
    p.text.visitChildren((s) {
      if (identical(s, span)) {
        start = at;
        return false;
      }
      if (s is TextSpan) at += s.text?.length ?? 0;
      if (s is PlaceholderSpan) at += 1;
      return true;
    });
    if (start < 0) return null;
    final local = p.globalToLocal(global);
    final boxes = p.getBoxesForSelection(
      TextSelection(
        baseOffset: start,
        extentOffset: start + (span.text?.length ?? 0),
      ),
    );
    for (final b in boxes) {
      final r = b.toRect();
      if (local.dy >= r.top && local.dy <= r.bottom) return r;
    }
    return boxes.isEmpty ? null : boxes.first.toRect();
  }

  @override
  Widget build(BuildContext context) {
    final over = _over;
    return Listener(
      onPointerDown: (_) => _hide(),
      child: MouseRegion(
        opaque: false,
        onHover: _hover,
        onExit: (_) => _hide(),
        child: Stack(
          fit: StackFit.passthrough,
          clipBehavior: Clip.none,
          children: [
            KeyedSubtree(key: _body, child: widget.child),
            if (over != null)
              Positioned.fromRect(
                rect: over.box,
                child: IgnorePointer(
                  child: Tooltip(
                    key: _anchor,
                    message: widget.tip(over.href),
                    excludeFromSemantics: true,
                    child: const SizedBox.expand(),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// A Markdown body's link taps: each opens its link ([open]), or, while
/// [hrefOf] asks, only notes where it goes. The body makes a link's
/// recognizer with its destination in its tap alone, and makes its text's
/// spans again as it merges them, without a hover of their own: so the
/// tap under the pointer is the one way to its destination.
class _LinkTaps {
  new(this.open);

  final void Function(String href, String text) open;

  bool _asking = false;
  String? _asked;
  final _hrefs = Expando<String>(); // each link's, once asked

  /// A link's click.
  void tap(String href, String text) {
    if (_asking) {
      _asked = href;
    } else {
      open(href, text);
    }
  }

  /// The destination of the link whose tap [recognizer] has, or null for
  /// another.
  String? hrefOf(GestureRecognizer recognizer) {
    if (recognizer is! TapGestureRecognizer) return null;
    if (_hrefs[recognizer] case final href?) return href;
    _asking = true;
    _asked = null;
    try {
      recognizer.onTap?.call();
    } finally {
      _asking = false;
    }
    return _hrefs[recognizer] = _asked;
  }
}
