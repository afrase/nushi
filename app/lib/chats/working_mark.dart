import 'dart:math';

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';

/// Drift, the mark of a chat at work. The dot and its ripple swell
/// together. The ripple softens but never disappears, even at rest:
/// a solid dot alone would look like an unseen result.
class WorkingMark extends CustomPainter {
  new(this.color, {required this.moving, Listenable? repaint})
    : super(repaint: moving ? repaint : null);

  final Color color;
  final bool moving;

  // design: one breath in 48 ticks of pulseClock
  static const period = Duration(milliseconds: 2400);

  // The ripple has three shallow waves. Turn this one outline a third
  // of a turn per breath, so all the chats can share it on every frame.
  static final _ripple = Path()
    ..addPolygon(
      List.generate(96, (i) {
        final angle = i * 2 * pi / 96;
        return Offset.fromDirection(angle, 5 + 0.32 * sin(3 * angle));
      }),
      true,
    );

  @override
  void paint(Canvas canvas, Size size) {
    final phase = moving && loopMoving
        ? 2 * pi * (loopPhase(period) + 0.26)
        : 2.7;
    final swell = 0.5 - 0.5 * cos(phase);
    final scale = (4.48 + 1.04 * swell) / 5;
    final center = size.center(Offset.zero);
    canvas
      ..drawCircle(center, 2.36 + 0.62 * swell, Paint()..color = color)
      ..save()
      ..translate(center.dx, center.dy)
      ..rotate(phase / 3)
      ..scale(scale)
      ..drawPath(
        _ripple,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 0.98 / scale
          ..strokeJoin = StrokeJoin.round
          ..color = color.withValues(alpha: color.a * (0.56 - 0.23 * swell)),
      )
      ..restore();
  }

  @override
  bool shouldRepaint(WorkingMark old) =>
      old.color != color || old.moving != moving;
}
