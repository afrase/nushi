import 'dart:async' show FutureOr;

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// What can be done, on a phone, with what's written while a turn runs.
enum PhoneWay {
  /// It ends the turn, and goes.
  now('Stop and send'),

  /// It waits for the agent's next chance.
  queue('Queue'),

  /// It goes in place of an answer to the agent's question.
  instead('Send instead');

  new(this.label);

  final String label;

  /// Its button, which [onGo] does.
  Button button(FutureOr<void> Function(PhoneWay way) onGo) => Button(
    label: label,
    kind: this == now ? ButtonKind.secondary : ButtonKind.primary,
    onPressed: () => onGo(this),
  );
}

/// The [ways] in words, across the box's foot: equal shares where each
/// label fits its own, else each as its label needs, or one over another
/// where they don't fit in a line. Each keeps its button, and so a press
/// on it, as others come and go beside it.
class PhoneWays extends StatelessWidget {
  const new(this.ways, {required this.onGo, super.key});

  final List<PhoneWay> ways;
  final FutureOr<void> Function(PhoneWay way) onGo;

  static const _gap = 8.0;

  /// The width [label] takes on its button.
  static double _needs(BuildContext context, String label) {
    const size = ControlSize.touch;
    final theme = NushiTheme.of(context);
    final text = TextPainter(
      text: TextSpan(
        text: label,
        style: theme.ui(theme.t.text, size: size.text, weight: FontWeight.w500),
      ),
      textDirection: Directionality.of(context),
      textScaler: MediaQuery.textScalerOf(context),
    )..layout();
    final width = text.width;
    text.dispose();
    return width.ceilToDouble() + 2 * size.pad + 1;
  }

  @override
  Widget build(BuildContext context) => ControlScale(
    size: ControlSize.touch,
    child: LayoutBuilder(
      builder: (context, box) {
        final need = [for (final w in ways) _needs(context, w.label)];
        final room = box.maxWidth - _gap * (ways.length - 1);
        final total = need.fold(0.0, (a, b) => a + b);
        if (total > room) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: _gap,
            children: [
              for (final w in ways)
                KeyedSubtree(key: ValueKey(w), child: w.button(onGo)),
            ],
          );
        }
        final even = need.every((n) => n <= room / ways.length);
        return Row(
          spacing: _gap,
          children: [
            for (final (i, w) in ways.indexed)
              Expanded(
                key: ValueKey(w),
                flex: even ? 1 : need[i].round(),
                child: w.button(onGo),
              ),
          ],
        );
      },
    ),
  );
}
