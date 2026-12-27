import 'package:flutter/gestures.dart' show DragStartBehavior;
import 'package:nushi/actions/acts.dart';
import 'package:nushi/actions/run_action.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Swipe a chat left to show Pin and Archive. Even a full swipe only
/// shows the buttons. Tap the shifted row or swipe right to close it.
class InboxSwipe extends StatefulWidget {
  const new({
    required this.actions,
    required this.background,
    required this.open,
    required this.row,
    super.key,
  });

  final List<AppAction> Function() actions;
  final Color background;
  final VoidCallback open;
  final Widget Function(VoidCallback tap) row;

  @override
  State<InboxSwipe> createState() => _InboxSwipeState();
}

class _InboxSwipeState extends State<InboxSwipe>
    with SingleTickerProviderStateMixin {
  late final _slide = AnimationController(vsync: this);
  ScrollPosition? _scroll;

  @override
  void dispose() {
    _scroll?.isScrollingNotifier.removeListener(_close);
    _slide.dispose();
    super.dispose();
  }

  void _close() => _settle(false);

  void _settle(bool show) {
    _scroll?.isScrollingNotifier.removeListener(_close);
    _scroll = show ? Scrollable.of(context).position : null;
    _scroll?.isScrollingNotifier.addListener(_close);
    final target = show ? 1.0 : 0.0;
    if (reduceMotion(context)) {
      _slide.value = target;
    } else {
      _slide.animateTo(
        target,
        duration: show ? Motion.standard : Motion.exit,
        curve: Motion.settle,
      );
    }
  }

  void _release(DragEndDetails drag) {
    final speed = drag.primaryVelocity!;
    _settle(speed.abs() > 400 ? speed < 0 : _slide.value >= 0.5);
  }

  void _tap() {
    if (_slide.value > 0) {
      _close();
    } else {
      widget.open();
    }
  }

  @override
  Widget build(BuildContext context) {
    // Large text puts the status under the title. Use that extra height
    // to stack the buttons so they leave room to identify the chat.
    final label = MediaQuery.textScalerOf(context).scale(12);
    final stack = label >= 18 && inboxNarrow(context);
    final width = stack ? 124.0 : (label * 10).clamp(152.0, 240.0);
    late final buttons = _buttons(context, stack: stack, width: width);
    // Only slide the agent mark out of sight, keeping the start of the
    // title and the project visible while the buttons cover the status.
    const markEnd = 16 + 36;

    return GestureDetector(
      dragStartBehavior: DragStartBehavior.down,
      onHorizontalDragUpdate: (d) => _slide.value -= d.delta.dx / width,
      onHorizontalDragEnd: _release,
      onHorizontalDragCancel: () {
        if (_slide.value > 0 && _slide.value < 1) _close();
      },
      child: AnimatedBuilder(
        animation: _slide,
        child: widget.row(_tap),
        builder: (context, row) {
          final shift = _slide.value * width;
          return TapRegion(
            enabled: shift > 0,
            onTapOutside: (_) => _close(),
            child: ClipRect(
              child: Stack(
                fit: StackFit.passthrough,
                children: [
                  Transform.translate(
                    offset: Offset(-markEnd * _slide.value, 0),
                    child: row,
                  ),
                  if (shift > 0)
                    Positioned(
                      right: shift - width,
                      top: 0,
                      bottom: 0,
                      child: IgnorePointer(
                        ignoring: !_slide.isCompleted,
                        child: buttons,
                      ),
                    ),
                ],
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buttons(
    BuildContext context, {
    required bool stack,
    required double width,
  }) => Row(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      // Fade long titles at the edge of the buttons.
      IgnorePointer(
        child: Container(
          width: 24,
          decoration: BoxDecoration(
            gradient: LinearGradient(
              colors: [
                widget.background.withValues(alpha: 0),
                widget.background,
                widget.background,
              ],
              stops: const [0, 0.75, 1],
            ),
          ),
        ),
      ),
      SizedBox(
        width: width,
        child: Flex(
          direction: stack ? Axis.vertical : Axis.horizontal,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final a in widget.actions())
              if (a.enabled && (a.act == Act.pin || a.act == Act.archive))
                Expanded(child: _button(context, a)),
          ],
        ),
      ),
    ],
  );

  Widget _button(BuildContext context, AppAction action) {
    final t = NushiTheme.of(context).t;
    final pin = action.act == Act.pin;
    final ink = pin ? t.accentInk : t.text;
    return Tap(
      radius: 0,
      fill: pin ? t.accentSoft : t.lifted,
      onTap: () {
        _close();
        runAction(context, action);
      },
      child: Center(
        child: FittedBox(
          fit: BoxFit.scaleDown,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                pin ? Icons.push_pin_outlined : Icons.archive_outlined,
                color: ink,
                size: 21,
              ),
              const SizedBox(height: 3),
              Text(
                action.short,
                style: phoneText(
                  context,
                  color: ink,
                  weight: FontWeight.w600,
                  size: 12,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
