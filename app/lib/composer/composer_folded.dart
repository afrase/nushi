import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// What stands over a phone's message box while there's no room for any of
/// it: how much there is, on a small button in the box, which shows it for
/// as long as it's [open]. Its tooltip, and a screen reader, name what.
class FoldedOver extends StatelessWidget {
  const new({
    required this.plan,
    required this.queued,
    required this.cards,
    required this.open,
    required this.onPressed,
    super.key,
  });

  /// Whether the agent's plan is pinned there.
  final bool plan;

  /// How many messages are queued, and cards on the draft.
  final int queued;
  final int cards;

  final bool open;
  final VoidCallback onPressed;

  /// The most room it takes of the box's line.
  static const wide = 88.0;

  String get _what {
    final all = [
      if (plan) 'the plan',
      if (queued > 0) '$queued queued message${queued == 1 ? '' : 's'}',
      if (cards > 0) '$cards attachment${cards == 1 ? '' : 's'}',
    ];
    return all.length < 3
        ? all.join(' and ')
        : '${all.take(2).join(', ')} and ${all.last}';
  }

  @override
  Widget build(BuildContext context) {
    final some = queued + cards;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: wide),
      // Of a size with the round buttons beside it, whatever the text's.
      child: MediaQuery.withClampedTextScaling(
        maxScaleFactor: 1.3,
        child: Semantics(
          expanded: open,
          child: PillButton(
            label: some > 0 ? '$some' : 'Plan',
            icon: open ? Icons.expand_more : Icons.expand_less,
            tooltip: '${open ? 'Hide' : 'Show'} $_what',
            onPressed: onPressed,
          ),
        ),
      ),
    );
  }
}
