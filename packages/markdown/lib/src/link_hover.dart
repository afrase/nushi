part of 'streaming_markdown.dart';

/// Returned by [StreamingMarkdown.linkBuilder] for a link with controls
/// of its own instead of a tooltip. The words stay in the paragraph.
/// [child] sits over the link and can show a hover card or open a menu.
/// The region is transparent so clicks and drags go through to the text.
class LinkAnchor extends MouseRegion {
  /// An anchor for [child], which draws nothing in the line itself.
  const new({
    required Widget super.child,
    required this.onSecondaryTap,
    super.key,
  }) : super(opaque: false);

  /// A right-click, relative to the box containing the whole link.
  final ValueChanged<Offset> onSecondaryTap;
}

/// The recognizer survives the Markdown body's merging of text spans.
class _AnchorTap extends TapGestureRecognizer {
  new(BuildContext context, this.anchor) {
    onSecondaryTapUp = (d) {
      if (context.mounted) {
        context.findAncestorStateOfType<_LinkHoverState>()?._menu(
          this,
          d.globalPosition,
        );
      }
    };
  }

  final LinkAnchor anchor;
}

/// [child], a Markdown body, with a [LinkAnchor] or a tooltip over the
/// hovered link. The stack passes the body's room on, so nothing moves.
/// A tooltip shows [tip] below the line under the pointer after the
/// theme's wait. A press, the pointer leaving the link, a scroll and new
/// text take it away. A custom anchor manages its own wait and dismissal.
class _LinkHover extends StatefulWidget {
  const new({
    required this.text,
    required this.tip,
    required this.hrefOf,
    required this.child,
  });

  /// The Markdown [child] shows: the tooltip goes when it changes.
  final String text;

  final String Function(String href)? tip;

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
  // box for its anchor in the stack's coordinates.
  ({GestureRecognizer link, String href, Rect box})? _over;

  // Keep the last custom anchor mounted when the pointer leaves the line
  // for its card or menu, but listen there only while over that link.
  ({_AnchorTap link, Rect box})? _custom;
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
      _custom = null;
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

  /// A link with its own controls never also gets a tooltip.
  String Function(String)? get _tip =>
      _over?.link is _AnchorTap ? null : widget.tip;

  void _hover(PointerHoverEvent e) {
    final at = _linkAt(e.position);
    if (at == null) return _hide();
    if (at == _over) return;
    _wait?.cancel();
    setState(() {
      _over = at;
      if (at.link case final _AnchorTap tap) {
        _custom = (link: tap, box: at.box);
      }
    });
    if (_tip == null) return;
    _wait = Timer(
      TooltipTheme.of(context).waitDuration ?? Duration.zero,
      _show,
    );
  }

  /// A right-click can arrive without a preceding hover. Give the menu
  /// an anchor over the link before opening it.
  void _menu(_AnchorTap link, Offset global) {
    final at = _linkAt(global);
    if (at == null || at.link != link) return;
    final stack = context.findRenderObject()! as RenderBox;
    final point = stack.globalToLocal(global) - at.box.topLeft;
    final next = (link: link, box: at.box);
    setState(() => _custom = next);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && _custom == next) link.anchor.onSecondaryTap(point);
    });
  }

  /// Shows the tooltip of the link the pointer rests on, once its anchor
  /// is built.
  void _show() {
    if (!mounted || _over == null || _tip == null) return;
    if (_anchor.currentState case final tip?) {
      tip.ensureTooltipVisible();
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) => _show());
    }
  }

  /// The link in the body's text at [global] and its anchor box; null
  /// over anything else (a chip, a file's name, plain text).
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
          final link = span.recognizer!;
          if (link is! _AnchorTap && widget.tip == null) return null;
          final href = widget.hrefOf(link);
          if (href == null) return null;
          final box = _anchorBox(p, span, global);
          if (box == null) return null;
          return (
            link: link,
            href: href,
            box: MatrixUtils.transformRect(p.getTransformTo(stack), box),
          );
      }
    }
    return null;
  }

  /// A tooltip goes under the line at [global]. A hover card stays clear
  /// of the whole link so the pointer can follow it onto the next line.
  Rect? _anchorBox(RenderParagraph p, TextSpan span, Offset global) {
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
    final boxes = p.getBoxesForSelection(
      TextSelection(
        baseOffset: start,
        extentOffset: start + (span.text?.length ?? 0),
      ),
    );
    if (boxes.isEmpty) return null;
    if (span.recognizer is _AnchorTap) {
      return boxes
          .map((b) => b.toRect())
          .reduce((a, b) => a.expandToInclude(b));
    }
    final local = p.globalToLocal(global);
    for (final b in boxes) {
      final r = b.toRect();
      if (local.dy >= r.top && local.dy <= r.bottom) return r;
    }
    return boxes.first.toRect();
  }

  @override
  Widget build(BuildContext context) {
    final over = _over;
    final tip = _tip;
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
            if (_custom case final custom?)
              Positioned.fromRect(
                key: ObjectKey(custom.link),
                rect: custom.box,
                child: IgnorePointer(
                  ignoring: over?.link != custom.link,
                  child: custom.link.anchor,
                ),
              ),
            if (over != null && tip != null)
              Positioned.fromRect(
                rect: over.box,
                child: IgnorePointer(
                  child: Tooltip(
                    key: _anchor,
                    message: tip(over.href),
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
