import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The assistant's Memory page (spec 10.5): its memory files, the last
/// dream's card with Undo, and the earlier dreams, in the transcript's
/// place. [chat] is the assistant's, whose files it reads. Its place
/// asks for [Daemon.dreams] as it opens (`assistant_area.dart`); until
/// they're listed, skeletons in the card's shape. The page itself is
/// beta 2's Memory package's (U2): this is its frame.
class AssistantMemory extends StatelessWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ColoredBox(
      color: t.base,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          NushiTheme.gutter,
          20,
          NushiTheme.gutter,
          NushiTheme.gutter,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'Memory',
              style: theme.ui(t.text, size: 20, weight: FontWeight.w600),
            ),
            const SizedBox(height: 16),
            ValueListenableBuilder(
              valueListenable: daemon.dreams,
              builder: (context, dreams, _) =>
                  dreams == null ? const _Loading() : const SizedBox.shrink(),
            ),
          ],
        ),
      ),
    );
  }
}

/// The last dream card's shape while the daemon lists the dreams.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Container(
      constraints: const BoxConstraints(maxWidth: 800),
      decoration: cardBox(t),
      padding: const EdgeInsets.all(16),
      child: const Shimmer(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 10,
          children: [
            Skeleton.line(width: 120, size: 15),
            Skeleton.line(widthFactor: 0.7),
            Skeleton.line(widthFactor: 0.55),
            Skeleton.line(widthFactor: 0.6),
          ],
        ),
      ),
    );
  }
}
