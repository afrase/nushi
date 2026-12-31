import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// A tab's [child], with a line along its bottom edge while [showing]. In a
/// [TabLine], [id] names it there, so the line can slide to it.
class TabFace extends StatelessWidget {
  const new({required this.showing, required this.child, super.key, this.id});

  final bool showing;
  final Widget child;
  final Object? id;

  @override
  Widget build(BuildContext context) {
    final line = _TabLineScope.maybeOf(context);
    if (line != null && id != null) line.state._faces[id] = context;
    final surface = line?.state.widget.surface;
    if (surface != null) {
      return DecoratedBox(
        decoration: showing && !line!.moving ? surface : const BoxDecoration(),
        child: child,
      );
    }
    return Stack(
      fit: StackFit.passthrough,
      children: [
        child,
        if (showing && !(line?.moving ?? false))
          Positioned(
            left: 0,
            right: 0,
            bottom: 0,
            height: 2,
            child: ColoredBox(color: NushiTheme.of(context).t.textMuted),
          ),
      ],
    );
  }
}

/// Tabs ([child], their [TabFace]s named by their values) whose line
/// slides from the tab that showed to [value]'s over [Motion.standard]
/// through [Motion.settle]; what they show changes at once. At rest each
/// tab draws its own line; a tab new since the last frame gets it at once,
/// as does every tab under Reduce Motion.
class TabLine extends StatefulWidget {
  const new({
    required this.value,
    required this.child,
    super.key,
    this.surface,
    this.layout,
  });

  /// For segmented controls the whole face slides, behind the labels.
  final BoxDecoration? surface;

  /// A change of labels, badges or control size invalidates the last layout.
  final Object? layout;

  final Object? value;
  final Widget child;

  @override
  State<TabLine> createState() => _TabLineState();
}

class _TabLineState extends State<TabLine> with SingleTickerProviderStateMixin {
  final _faces = <Object?, BuildContext>{};
  late final _run =
      AnimationController(vsync: this, duration: Motion.standard, value: 1)
        ..addStatusListener((s) {
          if (s.isCompleted) setState(() {});
        });
  late final _curved = CurvedAnimation(parent: _run, curve: Motion.settle);
  Rect _from = Rect.zero;
  Rect _to = Rect.zero;

  bool get _moving => !_run.isCompleted;

  /// Where [value]'s tab's line lies in this box as last laid out.
  Rect? _lineOf(Object? value) {
    final face = _faces[value];
    final here = context.findRenderObject();
    if (face == null || !face.mounted || here is! RenderBox) return null;
    final box = face.findRenderObject();
    if (box is! RenderBox || !box.hasSize || !box.attached) return null;
    final at = box.localToGlobal(Offset.zero, ancestor: here);
    if (widget.surface != null) return at & box.size;
    return Rect.fromLTWH(at.dx, at.dy + box.size.height - 2, box.size.width, 2);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (reduceMotion(context) && _moving) _run.value = 1;
  }

  @override
  void didUpdateWidget(TabLine old) {
    super.didUpdateWidget(old);
    if (widget.layout != old.layout) {
      _faces.clear();
      _run.value = 1;
      return;
    }
    if (widget.value == old.value) return;
    final from = _moving
        ? Rect.lerp(_from, _to, _curved.value)
        : _lineOf(old.value);
    final to = _lineOf(widget.value);
    if (from == null || to == null || reduceMotion(context)) {
      _run.value = 1;
      return;
    }
    _from = from;
    _to = to;
    // Mounting the new pane can take most of a slide. Start the clock
    // on the next vsync, not at the start of this frame.
    _run.reset();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && _run.isDismissed) _run.forward().ignore();
    });
  }

  @override
  void dispose() {
    _curved.dispose();
    _run.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final surface = widget.surface;
    // Tight bounds stop layout here. Only the indicator needs to lay
    // out and paint on a tick, not the labels or the pane below them.
    final slide = Positioned.fill(
      child: RepaintBoundary(
        child: IgnorePointer(
          child: CustomSingleChildLayout(
            delegate: _Slide(_from, _to, _curved),
            child: surface == null
                ? ColoredBox(color: NushiTheme.of(context).t.textMuted)
                : DecoratedBox(decoration: surface),
          ),
        ),
      ),
    );
    return _TabLineScope(
      state: this,
      moving: _moving,
      child: Stack(
        fit: StackFit.passthrough,
        children: [
          if (_moving && surface != null) slide,
          widget.child,
          if (_moving && surface == null) slide,
        ],
      ),
    );
  }
}

/// Sizes and places just the moving line or raised segment.
class _Slide extends SingleChildLayoutDelegate {
  new(this.from, this.to, this.progress) : super(relayout: progress);

  final Rect from;
  final Rect to;
  final Animation<double> progress;

  Rect get rect => Rect.lerp(from, to, progress.value)!;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) =>
      BoxConstraints.tight(rect.size);

  @override
  Offset getPositionForChild(Size size, Size childSize) => rect.topLeft;

  @override
  bool shouldRelayout(_Slide oldDelegate) =>
      from != oldDelegate.from ||
      to != oldDelegate.to ||
      progress != oldDelegate.progress;
}

class _TabLineScope extends InheritedWidget {
  const new({required this.state, required this.moving, required super.child});

  final _TabLineState state;
  final bool moving;

  static _TabLineScope? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<_TabLineScope>();

  @override
  bool updateShouldNotify(_TabLineScope old) => old.moving != moving;
}
