import 'dart:math';

import 'package:flutter/rendering.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/drawn.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The gap between the two marks as last shown. Measure the rows in the
/// step column: a step can wrap and the pinned plan can scroll. Don't fly
/// in from a clipped step, or towards one that's still out of sight.
double? relayDistance(BuildContext context) {
  final row = context.findRenderObject();
  if (row is! RenderBox || !row.attached || !row.hasSize) return null;
  final data = row.parentData;
  if (data is! FlexParentData) return null;
  final previous = data.previousSibling;
  if (previous == null || !previous.hasSize) return null;
  final viewport = RenderAbstractViewport.maybeOf(row);
  if (viewport != null) {
    for (final box in [previous, row]) {
      final mark = box.localToGlobal(const Offset(8, 9), ancestor: viewport);
      if (!viewport.paintBounds.contains(mark)) return null;
    }
  }
  return data.offset.dy - (previous.parentData! as FlexParentData).offset.dy;
}

/// The running dot passes the check on the left as it's drawn. The empty
/// ring at its destination fades out, then ripples once as the dot lands.
class PlanRelay extends CustomPainter {
  new(this.t, this.distance, this.ms);

  final Tokens t;
  final double distance;
  final double ms;

  double get _progress =>
      part(ms, 0, Motion.standard.inMilliseconds.toDouble(), Curves.easeInOut);

  Offset get offset =>
      Offset(-9 * sin(pi * _progress), distance * (_progress - 1));

  @override
  void paint(Canvas canvas, Size size) {
    final p = _progress;
    if (p < 1) {
      StepRing(t.textMuted.withValues(alpha: 1 - p)).paint(canvas, size);
    }
    final wave = part(ms, 148, 200);
    if (wave > 0) {
      canvas.drawCircle(
        size.center(Offset.zero),
        5 + 5 * wave,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1.2
          ..color = t.running.withValues(alpha: 0.6 * (1 - wave)),
      );
    }
    final at = offset;
    canvas
      ..save()
      ..translate(at.dx, at.dy);
    StatusMark(t.running, halo: t.accentSoft).paint(canvas, size);
    canvas.restore();
  }

  @override
  bool shouldRepaint(PlanRelay old) =>
      old.ms != ms || old.distance != distance || old.t != t;
}
