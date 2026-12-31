import 'dart:async';
import 'dart:math';

import 'package:flutter/services.dart';
import 'package:markdown_view/markdown_view.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/drawn.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// Room under a message for its actions, kept while they don't show, so
/// nothing moves as the pointer passes.
const messageActionsHeight = 28.0;

/// A message with what can be done to it in a row under it, on hover: at
/// its right under [end] (the user's), at its left otherwise. The row is
/// no part of the transcript's text: neither selected nor looked in.
class MessageActions extends StatelessWidget {
  const new({
    required this.child,
    required this.actions,
    super.key,
    this.end = false,
  });

  final Widget child;
  final List<Widget> Function() actions;
  final bool end;

  @override
  Widget build(BuildContext context) => Hover(
    builder: (context, {required hover}) => Column(
      crossAxisAlignment: end
          ? CrossAxisAlignment.end
          : CrossAxisAlignment.stretch,
      children: [
        child,
        // On hover only: a find's count doesn't change as the pointer passes,
        // and a selection doesn't take its time in ("5m ago" showing inside
        // a selected range would join it).
        Unmarked(
          child: SelectionContainer.disabled(
            child: SizedBox(
              height: messageActionsHeight,
              child: hover
                  ? Row(
                      mainAxisAlignment: end
                          ? MainAxisAlignment.end
                          : MainAxisAlignment.start,
                      spacing: NushiTheme.iconGap,
                      children: actions(),
                    )
                  : null,
            ),
          ),
        ),
      ],
    ),
  );
}

/// How long ago a message was sent ([ms], since the epoch), the date and
/// time under the pointer.
class MessageTime extends StatelessWidget {
  const new(this.ms, {super.key});

  final int ms;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return tooltip(
      context,
      fullTime(DateTime.fromMillisecondsSinceEpoch(ms)),
      Text(agoAt(ms, clock()), style: theme.ui(theme.t.textMuted, size: 12)),
    );
  }
}

/// Whether the agent has read a message: one check while it's only sent,
/// two once something of the agent's follows it.
class ReadMark extends StatelessWidget {
  const new({required this.read, required this.agent, super.key});

  final bool read;
  final String agent;

  @override
  Widget build(BuildContext context) => tooltip(
    context,
    read ? 'Read by $agent' : 'Sent',
    Padding(
      padding: const EdgeInsets.only(right: 4),
      child: Icon(
        read ? Icons.done_all : Icons.done,
        size: 15,
        color: NushiTheme.of(context).t.textMuted,
      ),
    ),
  );
}

/// Copy, for [text] as the message has it.
class CopyAction extends StatefulWidget {
  const new(this.text, {super.key, this.tooltip = 'Copy message'});

  final String text;
  final String tooltip;

  @override
  State<CopyAction> createState() => _CopyActionState();
}

class _CopyActionState extends State<CopyAction>
    with SingleTickerProviderStateMixin {
  late final _flip = AnimationController(
    vsync: this,
    duration: Motion.enter,
    reverseDuration: Motion.exit,
  );
  Timer? _hold;

  Future<void> _copy() async {
    final toasts = Toasts.maybeOf(context);
    final text = widget.text;
    await Clipboard.setData(ClipboardData(text: text));
    // The pointer can leave the message while the clipboard is busy.
    if (!mounted ||
        text != widget.text ||
        !TickerMode.valuesOf(context).enabled) {
      showToast(toasts, 'Copied');
      return;
    }
    _hold?.cancel();
    if (reduceMotion(context)) {
      _flip.value = 1;
    } else {
      _flip.forward().ignore();
    }
    // Hold the check without ticking. A second copy extends its stay.
    _hold = Timer(const Duration(seconds: 1) - Motion.exit, () {
      if (reduceMotion(context)) {
        _flip.value = 0;
      } else {
        _flip.reverse().ignore();
      }
    });
  }

  @override
  void dispose() {
    _hold?.cancel();
    _flip.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return IconTap.drawn(
      (size, color) => AnimatedBuilder(
        animation: _flip,
        builder: (context, child) {
          if (_flip.isDismissed) return child!;
          final p = reduceMotion(context) ? 1.0 : _flip.value;
          return Semantics(
            liveRegion: true,
            label: 'Copied',
            child: CustomPaint(
              size: Size.square(size),
              painter: p == 1
                  ? CheckPainter(t.done, 1, 1)
                  : _Flip(color, t.done, p),
            ),
          );
        },
        child: Icon(Icons.content_copy, size: size, color: color),
      ),
      size: 15,
      color: t.textMuted,
      tooltip: widget.tooltip,
      onTap: _copy,
    );
  }
}

/// The two pages separate and tilt away as the check starts to draw.
class _Flip extends CustomPainter {
  new(this.ink, this.done, this.p);

  final Color ink;
  final Color done;
  final double p;

  @override
  void paint(Canvas canvas, Size size) {
    final open = part(p, 0, 0.48, Curves.easeOut);
    final turn = sin(pi * part(p, 0, 0.76));
    final opacity = 1 - part(p, 0.25, 0.35, Motion.size);
    if (opacity > 0) {
      final paint = Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 1.2
        ..color = ink.withValues(alpha: opacity);
      final c = size.center(Offset.zero);
      for (final front in [false, true]) {
        final at = front ? const Offset(1.6, 1.6) : const Offset(-1.6, -1.6);
        final shift = front ? const Offset(2, -0.4) : const Offset(-1.8, -2.2);
        final center = c + at + shift * open;
        canvas
          ..save()
          ..translate(center.dx, center.dy)
          ..rotate((front ? 0.31 : -0.24) * turn)
          ..drawRRect(
            // not a corner: the outline of a sheet in the copy glyph
            RRect.fromLTRBR(-4, -4, 4, 4, const Radius.circular(1.3)),
            paint,
          )
          ..restore();
      }
    }
    final draw = part(p, 0.43, 0.57, Motion.settle);
    if (draw > 0) CheckPainter(done, draw, 1).paint(canvas, size);
  }

  @override
  bool shouldRepaint(_Flip old) =>
      old.p != p || old.ink != ink || old.done != done;
}
