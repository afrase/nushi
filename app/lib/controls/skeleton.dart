import 'dart:async';
import 'dart:math';

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// A piece of content on its way, drawn as its shape (docs/design.md's
/// Waiting words: a skeleton for content, a spinner for a press and for
/// running words beside what's shown): [Skeleton.line] where a line of
/// text will be, [Skeleton.block] where a dot, a switch or an image will.
/// The pieces only paint a still fill, in the tone of the [Shimmer] they
/// sit in (the card's, if none); the group's [Shimmer] sweeps them.
class Skeleton extends StatelessWidget {
  /// A line of text at [size] (ui type, or [code] type): as tall as that
  /// line, so the text takes its place without a move, with a bar three
  /// quarters of [size] high in its middle; [width] wide, or [widthFactor]
  /// of the width it's given (all of it, if neither).
  const new line({
    super.key,
    this.width,
    this.widthFactor,
    this.size = 13,
    this.code = false,
  }) : height = null,
       radius = NushiTheme.tag;

  /// A shape [width] by [height] with corners [radius]: a dot, a switch,
  /// a tile, an image's box.
  const new block({
    required double this.width,
    required double this.height,
    super.key,
    this.radius = NushiTheme.tag,
  }) : widthFactor = null,
       size = 0,
       code = false;

  final double? width;
  final double? widthFactor;
  final double size;
  final bool code;
  final double? height;
  final double radius;

  /// The bar's height in a line at [size].
  static double barFor(double size) => (size * 0.75).roundToDouble();

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    // A card's, where no Shimmer says the surface.
    final tone = context.dependOnInheritedWidgetOfExactType<_Tone>();
    final fill = DecoratedBox(
      decoration: BoxDecoration(
        color: tone?.fill ?? t.skeletonOn(t.raised),
        borderRadius: BorderRadius.circular(radius),
      ),
    );
    if (height case final h?) {
      return SizedBox(width: width, height: h, child: fill);
    }
    const clear = Colors.transparent;
    final line = Stack(
      alignment: AlignmentDirectional.centerStart,
      children: [
        // A line's own height: a space set as the text will be.
        Text(
          ' ',
          style: code
              ? theme.code(clear, size: size)
              : theme.ui(clear, size: size),
        ),
        Positioned(left: 0, right: 0, height: barFor(size), child: fill),
      ],
    );
    if (width case final w?) return SizedBox(width: w, child: line);
    return FractionallySizedBox(
      alignment: AlignmentDirectional.centerStart,
      widthFactor: widthFactor ?? 1,
      child: line,
    );
  }
}

/// A [Skeleton]'s fill on the surface its [Shimmer] lies on.
class _Tone extends InheritedWidget {
  const new({required this.fill, required super.child});

  final Color fill;

  @override
  bool updateShouldNotify(_Tone old) => old.fill != fill;
}

/// A group of [Skeleton]s on its way, as one: a light band sweeps across
/// them every [period], all of the app's in step on [pulseClock] (one
/// rhythm, [Shine]'s), the mask alone redrawn each tick. Nothing ticks
/// while none is built; it stands still while Nushi isn't in front, with
/// Reduce Motion, where tickers are off (a tucked pane) and in a still
/// frame at [Shine.stopAt]'s point. [later] (the default) keeps its room
/// blank until [Waits.loading] has passed, so a quick answer shows with
/// no flash; a view that waits itself (a `SlowFlag`) says `later: false`.
/// [on] is the surface it lies on (a card's `raised` if not given; the
/// sidebar's `window`), which its fill steps off. It wraps the pieces,
/// never the card they lie on: the band lights everything under it. A
/// screen reader hears it as Loading.
class Shimmer extends StatefulWidget {
  const new({required this.child, super.key, this.on, this.later = true})
    : at = null;

  /// The sweep held at [at] (0 to 1 of [period]), however motion stands:
  /// the gallery's look at the band.
  @visibleForTesting
  const new still(this.at, {required this.child, super.key, this.on})
    : later = false;

  final Widget child;
  final Color? on;
  final bool later;
  final double? at;

  /// One sweep and its rest, as long as a [Shine]'s: one rhythm.
  static const Duration period = Shine.period;

  @override
  State<Shimmer> createState() => _ShimmerState();
}

class _ShimmerState extends State<Shimmer> {
  Timer? _wait;
  late bool _shown = !widget.later;

  @override
  void initState() {
    super.initState();
    if (!_shown) {
      _wait = Timer(Waits.loading, () => setState(() => _shown = true));
    }
  }

  @override
  void dispose() {
    _wait?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final surface = widget.on ?? t.raised;
    final band = t.skeletonBandOn(surface);
    final Widget body = Semantics(
      label: 'Loading',
      container: true,
      child: ExcludeSemantics(
        child: _Tone(fill: t.skeletonOn(surface), child: widget.child),
      ),
    );
    if (!_shown) {
      return Visibility(
        visible: false,
        maintainSize: true,
        maintainAnimation: true,
        maintainState: true,
        child: body,
      );
    }
    if (widget.at case final at?) return _sweep(at, band, body);
    if (reduceMotion(context) || !TickerMode.valuesOf(context).enabled) {
      return body;
    }
    final ticks = loopRepaintOf(context);
    // A still frame (a golden): the band where every loop stops.
    if (ticks == null) return _sweep(loopPhase(Shimmer.period), band, body);
    return RepaintBoundary(
      child: ListenableBuilder(
        listenable: ticks,
        // At rest the mask lets the fill through as it is, and stays, so
        // the tree doesn't change as Nushi comes to the front.
        builder: (context, child) => pulseClock.running
            ? _sweep(pulseClock.phase(Shimmer.period), band, child!)
            : _sweep(0, band, child!, blend: BlendMode.dst),
        child: body,
      ),
    );
  }
}

/// [child]'s fills with the band [v] of the way through its loop: over
/// the first [_sweeping] of it the band crosses from just before the
/// group's left edge to just past its right, then rests out of sight. A
/// band at most [_bandMost] wide, soft at both ends, so a wide list's
/// steps at the clock's rate blur.
Widget _sweep(
  double v,
  Color band,
  Widget child, {
  BlendMode blend = BlendMode.srcATop,
}) => ShaderMask(
  blendMode: blend,
  shaderCallback: (b) {
    final w = min(b.width * 0.6, _bandMost);
    final left = -w + (b.width + 2 * w) * min(v / _sweeping, 1);
    return LinearGradient(
      colors: [band.withValues(alpha: 0), band, band.withValues(alpha: 0)],
    ).createShader(Rect.fromLTWH(left, 0, w, b.height));
  },
  child: child,
);

const _sweeping = 0.8;
const _bandMost = 320.0;
