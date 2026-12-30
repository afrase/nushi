import 'dart:math';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The header alone shows a moon when asleep. A send fills the crescent
/// and reveals the regular working mark, already on the shared clock.
class HeaderMark extends StatefulWidget {
  new(this.chat) : phase = chat.phase, super(key: ObjectKey(chat));

  final ChatState chat;
  final ChatPhase phase;

  @override
  State<HeaderMark> createState() => _HeaderMarkState();
}

class _HeaderMarkState extends State<HeaderMark>
    with SingleTickerProviderStateMixin, ClockRun {
  int? _beforeSleep;

  @override
  void initState() {
    super.initState();
    _beforeSleep = widget.chat.outbox.lastSend;
  }

  @override
  void didUpdateWidget(HeaderMark old) {
    super.didUpdateWidget(old);
    if (old.phase == widget.phase) return;
    final sent = widget.chat.outbox.lastSend;
    if (widget.phase == .asleep) _beforeSleep = sent;
    if (old.phase == .asleep &&
        widget.phase == .working &&
        sent != null &&
        sent != _beforeSleep &&
        appInFront &&
        TickerMode.valuesOf(context).enabled &&
        !reduceMotion(context)) {
      runFor(Motion.enter);
    } else {
      stopRun();
    }
  }

  @override
  Widget build(BuildContext context) {
    if (widget.phase == .asleep) return const SleepMark();
    final waking = running && !reduceMotion(context);
    // Keep ChatDot listening even if the turn ends during the sunrise.
    return CustomPaint(
      foregroundPainter: waking
          ? _Sunrise(NushiTheme.of(context).t, ranMs)
          : null,
      child: Opacity(
        opacity: waking ? part(ranMs, 82, 158, Motion.settle) : 1,
        child: ChatDot(chat: widget.chat),
      ),
    );
  }
}

class _Sunrise extends CustomPainter {
  new(this.t, this.ms);

  final Tokens t;
  final double ms;

  @override
  void paint(Canvas canvas, Size size) {
    final fill = part(ms, 0, 162, Motion.size);
    final dawn = part(ms, 82, 158, Motion.settle);
    final flare = sin(pi * part(ms, 66, 162));
    const start = Offset(-1.35, -5.8);
    final moon = Path()
      ..moveTo(start.dx, start.dy)
      ..arcToPoint(
        const Offset(5.8, 1.35),
        // not a corner: the moon’s outer arc
        radius: const Radius.circular(6),
        largeArc: true,
        clockwise: false,
      )
      ..cubicTo(
        0.7 + 5.1 * fill,
        2.9 - 5.9 * fill,
        -3.3 + 6.55 * fill,
        -1.5 - 5.05 * fill,
        start.dx,
        start.dy,
      );
    final center = size.center(Offset.zero);
    final ink = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.2
      ..strokeCap = StrokeCap.round
      ..color = Color.lerp(
        t.idle,
        t.running,
        fill,
      )!.withValues(alpha: 1 - dawn);
    canvas
      ..drawPath(moon.shift(center), ink)
      ..drawCircle(
        center,
        4.25 - 1.5 * dawn,
        Paint()
          ..color = Color.lerp(
            t.needs,
            t.running,
            dawn,
          )!.withValues(alpha: fill * (1 - dawn)),
      );
    ink
      ..strokeWidth = 0.85
      ..color = t.needs.withValues(alpha: flare);
    for (var i = 0; i < 7; i++) {
      final ray = Offset.fromDirection(i * 2 * pi / 7 + ms * 0.0018);
      final from = center + ray * (6 + 3.5 * dawn);
      canvas.drawLine(from, from + ray * (2 * flare), ink);
    }
  }

  @override
  bool shouldRepaint(_Sunrise old) => old.ms != ms || old.t != t;
}
