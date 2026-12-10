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
  /// A line of ui type at [size]: as tall as that line, so the text takes
  /// its place without a move, with a bar three quarters of [size] high in
  /// its middle; [width] wide, or [widthFactor] of the width it's given
  /// (all of it, if neither).
  const new line({super.key, this.width, this.widthFactor, this.size = 13})
    : height = null,
      radius = NushiTheme.tag;

  /// A shape [width] by [height] with corners [radius]: a dot, a switch,
  /// a tile, an image's box.
  const new block({
    required double this.width,
    required double this.height,
    super.key,
    this.radius = NushiTheme.tag,
  }) : widthFactor = null,
       size = 0;

  final double? width;
  final double? widthFactor;
  final double size;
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
        Text(' ', style: theme.ui(clear, size: size)),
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

/// A group of [Skeleton]s on its way, as one: light bands sweep across
/// them, each place lit once a [period], all of the app's in step on
/// [pulseClock] (one rhythm, [Shine]'s) and at one speed, the bands lying
/// in the window's coordinates ([_sweep]), the mask alone redrawn each
/// tick. Nothing ticks
/// while none is built; it stands still while Nushi isn't in front, with
/// Reduce Motion, where tickers are off (a tucked pane) and in a still
/// frame at [Shine.stopAt]'s point. [later] (the default) keeps its room
/// blank until [Waits.loading] has passed, so a quick answer shows with
/// no flash; a view that waits itself (a `SlowFlag`) says `later: false`.
/// [on] is the surface it lies on (a card's `raised` if not given; the
/// sidebar's `window`), which its fill steps off. It wraps the pieces,
/// never the card they lie on: the band lights everything under it. A
/// screen reader hears it as Loading.
class Shimmer extends StatelessWidget {
  const new({required this.child, super.key, this.on, this.later = true});

  final Widget child;
  final Color? on;
  final bool later;

  /// One sweep and its rest, as long as a [Shine]'s: one rhythm.
  static const Duration period = Shine.period;

  @override
  Widget build(BuildContext context) {
    final sweeping = _sweeping(context);
    return later ? ShowLater(sweeping) : sweeping;
  }

  Widget _sweeping(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final surface = on ?? t.raised;
    final band = t.skeletonBandOn(surface);
    final Widget body = Semantics(
      label: 'Loading',
      container: true,
      child: ExcludeSemantics(
        child: _Tone(fill: t.skeletonOn(surface), child: child),
      ),
    );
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

/// [child]'s fills with the bands [v] of the way through their loop. The
/// bands lie [_wave] apart in the window's own coordinates and each moves
/// [_wave] a loop: one speed (350 a second, under 18 a tick, so a band
/// sweeps rather than steps) whatever a group's width, a wide list's as a
/// short line's, and groups side by side lit as one as a band passes, as
/// a site's skeletons are. Each band is [_band] wide, soft at both ends.
Widget _sweep(
  double v,
  Color band,
  Widget child, {
  BlendMode blend = BlendMode.srcATop,
}) {
  final colors = [
    band.withValues(alpha: 0),
    for (final a in _profile) band.withValues(alpha: a),
  ];
  return Builder(
    builder: (context) => ShaderMask(
      blendMode: blend,
      shaderCallback: (b) {
        // Where the group lies in the window, read as it paints.
        final box = context.findRenderObject()! as RenderBox;
        final x = box.localToGlobal(Offset.zero).dx;
        return LinearGradient(
          colors: colors,
          stops: _stops,
          tileMode: TileMode.repeated,
        ).createShader(Rect.fromLTWH(v * _wave - x, 0, _wave, b.height));
      },
      child: child,
    ),
  );
}

/// How far apart the bands are, and how far each moves a loop.
const _wave = 700.0;

/// A band's width: about half a details widget's, so a short bar is lit
/// at one end and not the other as it passes, and the light is seen to
/// move.
const _band = 180.0;

/// The band's light across it, a bell (sin²) in [_steps] even steps: it
/// rises and falls softly, with no edge and no point at its middle, so
/// it moves smoothly though the clock ticks 20 times a second.
const _steps = 12;
final List<double> _profile = [
  for (var i = 0; i <= _steps; i++) pow(sin(pi * i / _steps), 2).toDouble(),
];
final List<double> _stops = [
  0,
  for (var i = 0; i <= _steps; i++) 1 - _band / _wave * (1 - i / _steps),
];
