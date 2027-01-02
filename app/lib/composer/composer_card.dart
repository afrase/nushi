import 'dart:math';

import 'package:nushi/composer/command_mode.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The message box's card, with [child]: raised, its edge lit on a phone
/// while [focus] has the keyboard, and with the command box's look while a
/// [command] is written. [roomy] where a row of buttons is under the text.
class BoxCard extends StatefulWidget {
  const new({
    required this.edits,
    required this.focus,
    required this.command,
    required this.roomy,
    required this.child,
    super.key,
  });

  /// Field edits, not changes from restoring a draft or unlocking the box.
  final int edits;
  final FocusNode focus;
  final bool command;
  final bool roomy;
  final Widget child;

  @override
  State<BoxCard> createState() => _BoxCardState();
}

class _BoxCardState extends State<BoxCard>
    with SingleTickerProviderStateMixin, ClockRun {
  @override
  void didUpdateWidget(BoxCard old) {
    super.didUpdateWidget(old);
    if (!widget.command) {
      stopRun();
    } else if (!old.command &&
        old.edits != widget.edits &&
        !reduceMotion(context)) {
      runFor(Motion.enter);
    }
  }

  @override
  Widget build(BuildContext context) {
    final command = widget.command;
    final focus = widget.focus;
    final t = NushiTheme.of(context).t;
    final touch = TouchTargets.of(context);
    final card = ListenableBuilder(
      listenable: focus,
      builder: (context, child) => Container(
        decoration: BoxDecoration(
          color: command ? commandBoxLook(t).fill : t.raised,
          borderRadius: BorderRadius.circular(NushiTheme.panel),
          // On a phone, whose keyboard comes and goes, the edge says the
          // box has it.
          border: Border.all(color: touch && focus.hasFocus ? t.focus : t.line),
          // Soft, and softer on a light theme, where a shadow shows more.
          boxShadow: [
            BoxShadow(
              color: t.shadow.withValues(
                alpha: t.brightness == Brightness.dark ? 0.3 : 0.08,
              ),
              blurRadius: 24,
              offset: const Offset(0, 8),
            ),
          ],
        ),
        foregroundDecoration: command ? commandBoxLook(t).ring : null,
        // Roomy, 12 around the text and the row; narrow, the one row's
        // buttons (28, a phone's 44) set its height.
        padding: widget.roomy
            ? const EdgeInsets.fromLTRB(12, 12, 12, 10)
            : EdgeInsets.all(touch ? 6 : 8),
        child: child,
      ),
      child: widget.child,
    );
    return CustomPaint(
      foregroundPainter: running && !reduceMotion(context)
          ? CommandTrace(t, ranMs)
          : null,
      child: card,
    );
  }
}

/// Places [field] above [controls] in chats and local drafts (ADR 0111).
List<Widget> roomyRows(Widget field, Widget controls) => [
  field,
  const SizedBox(height: 10),
  controls,
];

/// Two highlights run from the command end of the box to Run. The whole
/// focus ring underneath them, like the action itself, changes at once.
class CommandTrace extends CustomPainter {
  new(this.t, this.ms);

  final Tokens t;
  final double ms;

  @override
  void paint(Canvas canvas, Size size) {
    final edge = (Offset.zero & size).deflate(1);
    const r = NushiTheme.panel - 1;
    const corner = Radius.circular(r);
    final start = min(32.0, size.height / 2);
    final end = size.height - min(28.0, size.height / 2);
    final head =
        1.2 *
        part(ms, 0, Motion.enter.inMilliseconds.toDouble(), Curves.easeInOut);
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    for (final top in [true, false]) {
      final y = top ? edge.top : edge.bottom;
      final bend = top ? y + r : y - r;
      final path = Path()
        ..moveTo(edge.left, start)
        ..lineTo(edge.left, bend)
        ..arcToPoint(Offset(edge.left + r, y), radius: corner, clockwise: top)
        ..lineTo(edge.right - r, y)
        ..arcToPoint(Offset(edge.right, bend), radius: corner, clockwise: top)
        ..lineTo(edge.right, end);
      final line = path.computeMetrics().first;
      for (final (length, width, ink) in [
        (0.2, 5.0, t.focus.withValues(alpha: 0.28)),
        (0.13, 2.0, t.shineBand.withValues(alpha: 0.7)),
        (0.036, 2.4, t.shineBand),
      ]) {
        final streak = line.extractPath(
          (head - length) * line.length,
          head * line.length,
        );
        canvas.drawPath(
          streak,
          paint
            ..strokeWidth = width
            ..color = ink,
        );
      }
    }
  }

  @override
  bool shouldRepaint(CommandTrace old) => old.ms != ms || old.t != t;
}
