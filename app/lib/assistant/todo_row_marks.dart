import 'dart:async';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/status.dart' show ChatDot;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

// The marks a To do row shows, which Today's card draws too: its tick
// box, and its focus chat's Working chip.

/// A To do item's tick box, as the page's rows and Today's card draw it:
/// an outline, filled with the check while [on].
class TodoTickBox extends StatelessWidget {
  const new({
    required this.on,
    required this.onTap,
    required this.tooltip,
    super.key,
  });

  final bool on;
  final FutureOr<void> Function()? onTap;
  final String tooltip;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Tap(
      onTap: onTap,
      tooltip: tooltip,
      radius: NushiTheme.tag,
      tint: false,
      child: Container(
        width: 18,
        height: 18,
        decoration: BoxDecoration(
          color: on ? t.done : null,
          borderRadius: BorderRadius.circular(NushiTheme.tag),
          border: on ? null : Border.all(color: t.textMuted, width: 1.5),
        ),
        child: on ? Icon(Icons.check, size: 14, color: t.base) : null,
      ),
    );
  }
}

/// A row's chip while its focus chat works: the sidebar's working mark
/// and "Working"; nothing while it doesn't.
class TodoWorking extends StatelessWidget {
  const new(this.side, {super.key});

  final ChatState side;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: side,
    builder: (context, _) {
      if (side.phase != ChatPhase.working) return const SizedBox.shrink();
      final theme = NushiTheme.of(context);
      final t = theme.t;
      return tooltip(
        context,
        'Its focus chat is working on it',
        Container(
          height: NotePill.height,
          padding: const EdgeInsets.symmetric(horizontal: 8),
          decoration: BoxDecoration(
            color: t.raised,
            borderRadius: BorderRadius.circular(NotePill.height / 2),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 6,
            children: [
              ChatDot(chat: side),
              Text('Working', style: theme.ui(t.textSecondary, size: 12)),
            ],
          ),
        ),
      );
    },
  );
}
