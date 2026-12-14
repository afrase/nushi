import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/sidebar/sidebar.dart';
import 'package:nushi/theme/theme.dart';

/// The assistant's icon: its sidebar row's, its place's.
const IconData assistantIcon = Icons.assistant_outlined;

/// The assistant's row (ADR 0168), under New chat: only while it's on
/// (while the app holds its chat), as Jira's shows only once a site is set
/// up. A press opens its place on Today; it's filled while the place is
/// open, as the open chat's row. At its end the number of today's three
/// still open, in muted figures (none at 0, on the phone, from a daemon
/// without the list), then the chat row's dot, while a turn runs, a reply
/// came unseen or it waits on the user; nothing while it's idle.
class AssistantRow extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  /// The phases its dot shows in: work under way, or something for the
  /// user to see.
  static const Set<ChatPhase> _dotted = {
    ChatPhase.working,
    ChatPhase.background,
    ChatPhase.waiting,
    ChatPhase.done,
    ChatPhase.failed,
  };

  @override
  Widget build(BuildContext context) {
    final chat = daemon.assistantChat;
    if (chat == null) return const SizedBox.shrink();
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final open = daemon.place is AssistantPlace && daemon.settingsOpen == null;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        Sidebar.start,
        Sidebar.rowGap / 2,
        Sidebar.end,
        4,
      ),
      child: Tap(
        selected: open,
        fill: open ? t.accentSoft : null, // as the open chat's row
        onTap: () => daemon.go(const AssistantPlace(AssistantPage.today)),
        padding: const EdgeInsets.only(left: 12, right: Sidebar.rowPad),
        child: SizedBox(
          height: Sidebar.rowHeight,
          child: Row(
            children: [
              Icon(
                assistantIcon,
                size: 16,
                color: open ? t.text : t.textSecondary,
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  'Assistant',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.ui(
                    open ? t.text : t.textSecondary,
                    weight: open ? FontWeight.w600 : FontWeight.w500,
                  ),
                ),
              ),
              ListenableBuilder(
                listenable: daemon.todo,
                builder: (context, _) => _PicksLeft(daemon),
              ),
              // Only its state rebuilds the dot, not every item.
              ListenableBuilder(
                listenable: chat.look,
                builder: (context, _) => _dotted.contains(chat.phase)
                    ? tooltip(
                        context,
                        phaseWord(chat.phase, t).$1,
                        ChatDot(chat: chat, sparks: true),
                      )
                    : const SizedBox.shrink(),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// How many of today's three are still open, from the daemon's list: a
/// muted number with its words in a tooltip; nothing at 0 or without a
/// list (or one that can't be read now).
class _PicksLeft extends StatelessWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final list = daemon.todo.list;
    final n = daemon.showsTodo && (list?.problem.isEmpty ?? false)
        ? list!.picks.length
        : 0;
    if (n == 0) return const SizedBox.shrink();
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.only(left: 6, right: 4),
      child: tooltip(
        context,
        picksLeftWords(n),
        Text(
          '$n',
          key: const ValueKey('todo-picks-left'),
          style: theme
              .ui(theme.t.textMuted, size: 12)
              .copyWith(fontFeatures: const [FontFeature.tabularFigures()]),
        ),
      ),
    );
  }
}
