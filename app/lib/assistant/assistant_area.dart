import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/assistant_memory.dart';
import 'package:nushi/assistant/assistant_schedules.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_area.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The assistant's place (ADR 0168): its one chat's own view, on [page],
/// under its own header ([AssistantHeader]). Today is the chat's
/// transcript and composer with Today's column beside it where a chat's
/// details panel would be; To do, Schedules and Memory are pages in
/// the transcript's place (To do on the Mac only, from a daemon with
/// it). On each the chat's side panes open right of it
/// (ADR 0123), and its terminal under it, as in any chat. Its header's
/// Memory tab shows a dot for a dream run that wants a look, so every
/// page asks for the dream runs as it opens.
class AssistantArea extends StatefulWidget {
  const new({
    required this.chat,
    required this.daemon,
    required this.page,
    super.key,
    this.notices,
  });

  /// The assistant's chat ([Daemon.assistantChat]).
  final ChatState chat;
  final Daemon daemon;
  final AssistantPage page;

  /// The window's bars and the newer release's card, which a chat places
  /// itself (ADR 0128).
  final ({Widget bars, Widget card})? notices;

  @override
  State<AssistantArea> createState() => _AssistantAreaState();
}

class _AssistantAreaState extends State<AssistantArea> {
  @override
  void initState() {
    super.initState();
    _askDreams();
  }

  @override
  void didUpdateWidget(AssistantArea old) {
    super.didUpdateWidget(old);
    if (old.daemon != widget.daemon) _askDreams();
  }

  void _askDreams() => widget.daemon.askDreams();

  @override
  Widget build(BuildContext context) {
    final AssistantArea(:chat, :daemon) = widget;
    final page = daemon.shownPage(widget.page);
    return ChatArea(
      chat,
      daemon,
      notices: widget.notices,
      look: AreaLook(
        header: AssistantHeader(chat: chat, daemon: daemon, page: page),
        scene: page,
        page: switch (page) {
          AssistantPage.today => null,
          AssistantPage.todo => TodoPage(daemon: daemon, chat: chat),
          AssistantPage.schedules => AssistantSchedules(daemon: daemon),
          AssistantPage.memory when !daemon.hasAssistantBeta2 =>
            const _NeedsBeta2(),
          AssistantPage.memory => AssistantMemory(daemon: daemon, chat: chat),
        },
        column: switch (page) {
          AssistantPage.today => TodayColumn(daemon: daemon, chat: chat),
          AssistantPage.todo ||
          AssistantPage.schedules ||
          AssistantPage.memory => null,
        },
        columnPane: todayColumn,
      ),
    );
  }
}

/// The Memory page from a daemon without its calls (below API 171): why
/// it is empty, in its place.
class _NeedsBeta2 extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ColoredBox(
      color: t.base,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          NushiTheme.gutter,
          20,
          NushiTheme.gutter,
          NushiTheme.gutter,
        ),
        child: Align(
          alignment: Alignment.topLeft,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 4,
            children: [
              Text(
                'Memory',
                style: theme.ui(t.text, size: 20, weight: FontWeight.w600),
              ),
              Text(assistantBeta2Why, style: theme.ui(t.textSecondary)),
            ],
          ),
        ),
      ),
    );
  }
}
