import 'dart:math';

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';

/// What's on its way: three beads chasing one another in [color] (the
/// accent by default). The orbit fits the shorter side of the box, 16
/// square when loose. Even in an Expanded it stays round and centred.
///
/// A spinner can last hours (a command running a dev server). It turns
/// on [pulseClock], never a ticker of its own. At rest or with Reduce
/// Motion the three beads keep their places.
class Spinner extends StatelessWidget {
  const new({super.key, this.color});

  final Color? color;

  @override
  Widget build(BuildContext context) => CustomPaint(
    size: const Size.square(16),
    painter: _Skip(
      color ?? Theme.of(context).colorScheme.primary,
      repaint: reduceMotion(context) ? null : loopRepaintOf(context),
    ),
  );
}

/// Skip, drawn on an 11-point square (the size beside busy text).
/// Each bead stretches along its orbit as it speeds up and rounds out
/// as it slows. Squeezing it across by the same factor keeps its area.
class _Skip extends CustomPainter {
  new(this.color, {super.repaint}) : _moves = repaint != null;

  final Color color;
  final bool _moves;

  // design: one orbit in 24 ticks of pulseClock
  static const _turn = Duration(milliseconds: 1200);

  @override
  void paint(Canvas canvas, Size size) {
    final turn = _moves && loopMoving
        ? 2 * pi * (loopPhase(_turn) + 0.1)
        : 0.21;
    final center = size.center(Offset.zero);
    final ink = Paint()..color = color;
    canvas
      ..save()
      ..translate(center.dx, center.dy)
      ..scale(size.shortestSide / 11);
    for (var i = 0; i < 3; i++) {
      final phase = turn - i * 2.06;
      final angle = phase + 0.55 * sin(phase) - 0.30;
      final distance = 3.88 + 0.20 * sin(phase);
      final radius = 1.47 - 0.24 * i;
      final speed = 0.5 + 0.5 * cos(phase);
      final stretch = 1 + 0.31 * speed * speed;
      canvas
        ..save()
        ..rotate(angle)
        ..drawOval(
          Rect.fromCenter(
            center: Offset(distance, 0),
            width: 2 * radius / stretch,
            height: 2 * radius * stretch,
          ),
          ink,
        )
        ..restore();
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_Skip old) => old.color != color || old._moves != _moves;
}
