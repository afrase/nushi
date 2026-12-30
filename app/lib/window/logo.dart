import 'dart:math';

import 'package:flutter/widgets.dart';

import 'package:nushi/motion/motion.dart';

/// Nushi's mark, the still lake: broken rings in [color], agents riding them,
/// and the light at the centre. The same drawing as the app icon
/// (tools/icongen). [turning], its rings go round, each the other way
/// with its agents on it, on [pulseClock] (the jump chip while the agent
/// works, #51), once every [outerTurn] and [innerTurn]; with Reduce Motion
/// or at rest ([loopMoving]) it stands still as the icon.
class Logo extends StatelessWidget {
  const new({
    required this.color,
    this.size = 72,
    this.turning = false,
    this.outerTurn = LogoPainter.driftOuter,
    this.innerTurn = LogoPainter.driftInner,
    this.arrow,
    super.key,
  });

  final Color color;
  final double size;
  final bool turning;

  /// On the jump button, how far the rings have straightened into an
  /// arrow, and the icon size they meet at.
  final ({double progress, double size})? arrow;

  /// How long the outer ring takes to go round once, turning.
  final Duration outerTurn;

  /// How long the inner ring takes to go round once, the other way.
  final Duration innerTurn;

  @override
  Widget build(BuildContext context) {
    final turns = turning && !reduceMotion(context);
    return CustomPaint(
      size: Size.square(size),
      painter: LogoPainter(
        color,
        turning: turns,
        arrow: arrow,
        outerTurn: outerTurn,
        innerTurn: innerTurn,
        repaint: turns ? loopRepaintOf(context) : null,
      ),
    );
  }
}

// design: the logo's own orange, whatever the theme.
const _light = Color(0xFFF5A524);

// On a 100-unit grid: radius, stroke, segments, drawn share, rotation.
const List<(double, double, int, double, double)> _rings = [
  (31.0, 2.8, 4, 40 / 48.7, 0.0),
  (19.0, 2.8, 4, 24 / 29.85, 30.0),
];
// Radius, angle, size.
const _beads = [
  (31.0, 0.0, 3.8),
  (31.0, 135.0, 3.8),
  (19.0, -90.0, 3.2),
  (19.0, 30.0, 3.2),
];

/// [Logo]'s drawing. Turning, the outer ring goes round clockwise once
/// every [outerTurn] and the inner one the other way every [innerTurn],
/// read from [loopPhase] as it paints; still, as the icon. A ring's
/// stroke is never thinner than [leastStroke], so a small mark doesn't
/// fade to hairlines; from about 40 across it's drawn to scale.
class LogoPainter extends CustomPainter {
  new(
    this.color, {
    required this.turning,
    this.outerTurn = driftOuter,
    this.innerTurn = driftInner,
    this.arrow,
    super.repaint,
  });

  final Color color;
  final bool turning;

  /// On the jump button, how far the rings have straightened into an
  /// arrow, and the icon size they meet at.
  final ({double progress, double size})? arrow;

  /// How long the outer ring takes to go round once.
  final Duration outerTurn;

  /// How long the inner ring takes to go round once, the other way.
  final Duration innerTurn;

  // design: a slow drift, a loop's beat on pulseClock (well under a
  // pixel a tick at the chip's size)
  static const driftOuter = Duration(seconds: 6);
  // design: a loop's beat on pulseClock, quicker than the outer ring's,
  // so the two never line up for long
  static const driftInner = Duration(seconds: 4);

  /// The thinnest a ring is drawn, in logical points.
  static const leastStroke = 1.5;

  /// How far each ring has turned now, in radians: the outer clockwise,
  /// the inner the other way; both 0 when still.
  (double, double) get turned => turning && loopMoving
      ? (2 * pi * loopPhase(outerTurn), -2 * pi * loopPhase(innerTurn))
      : (0.0, 0.0);

  @override
  void paint(Canvas canvas, Size size) {
    // The rings span 12–88 of the grid.
    final u = size.shortestSide / 76;
    final c = size.center(Offset.zero);
    final (outer, inner) = turned;
    final p = arrow?.progress ?? 0;
    final left = 1 - p;
    double spin(double r) => r == _rings.first.$1 ? outer : inner;
    for (final (r, stroke, n, share, rot) in _rings) {
      final paint = Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = max(stroke * u, leastStroke)
        ..strokeCap = StrokeCap.round;
      final period = 2 * pi / n;
      // Less the round caps' reach, so the gaps stay as wide.
      final sweep = period * share - paint.strokeWidth / (r * u);
      for (var k = 0; k < n; k++) {
        final start = rot * pi / 180 + k * period + spin(r);
        if (arrow case final target? when r == _rings.first.$1) {
          _straighten(canvas, paint, c, r * u, start, sweep, k, target);
        } else {
          if (p > 0) {
            paint.color = color.withValues(alpha: color.a * left * left);
          }
          canvas.drawArc(
            Rect.fromCircle(center: c, radius: r * u * left),
            start,
            sweep,
            false,
            paint,
          );
        }
      }
    }
    final bead = Paint()..color = color;
    for (final (r, deg, s) in _beads) {
      final a = deg * pi / 180 + spin(r);
      canvas.drawCircle(
        c + Offset(cos(a), sin(a)) * r * u * left,
        s * u * left,
        bead,
      );
    }
    final tip = p * (arrow?.size ?? 0) * 6.6 / 24;
    canvas.drawCircle(
      c + Offset(0, tip),
      5.6 * u * (1 - p * p * p * p),
      Paint()..color = _light,
    );
  }

  // The outer arcs become the two halves of the shaft and the two wings,
  // in the 24-unit grid of the arrow_downward icon. Sample only in flight.
  static const List<(Offset, Offset)> _strokes = [
    (Offset.zero, Offset(0, 6.6)),
    (Offset(0, 6.6), Offset(-6.6, 0)),
    (Offset(0, -7), Offset.zero),
    (Offset(6.6, 0), Offset(0, 6.6)),
  ];

  void _straighten(
    Canvas canvas,
    Paint paint,
    Offset center,
    double radius,
    double start,
    double sweep,
    int index,
    ({double progress, double size}) to,
  ) {
    final (a, b) = _strokes[index];
    final unit = to.size / 24;
    final path = Path();
    for (var i = 0; i <= 14; i++) {
      final f = i / 14;
      final arc = Offset.fromDirection(start + sweep * f, radius);
      final line = Offset.lerp(a, b, f)! * unit;
      final at = center + Offset.lerp(arc, line, to.progress)!;
      if (i == 0) {
        path.moveTo(at.dx, at.dy);
      } else {
        path.lineTo(at.dx, at.dy);
      }
    }
    paint.strokeWidth = leastStroke + (2 * unit - leastStroke) * to.progress;
    canvas.drawPath(path, paint);
  }

  @override
  bool shouldRepaint(LogoPainter old) =>
      old.color != color ||
      old.arrow != arrow ||
      old.turning != turning ||
      old.outerTurn != outerTurn ||
      old.innerTurn != innerTurn;
}
