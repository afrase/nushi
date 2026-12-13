import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/assistant_schedules.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_area.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// The assistant's place (ADR 0168): its one chat's own view, on [page],
/// under its own header ([AssistantHeader]). Today is the chat's
/// transcript and composer with Today's column beside it where a chat's
/// details panel would be; Schedules is a page in the transcript's place.
/// On both the chat's side panes open right of it (ADR 0123), and its
/// terminal under it, as in any chat.
class AssistantArea extends StatelessWidget {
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
  Widget build(BuildContext context) => ChatArea(
    chat,
    daemon,
    notices: notices,
    look: AreaLook(
      header: AssistantHeader(chat: chat, daemon: daemon, page: page),
      scene: page,
      page: switch (page) {
        AssistantPage.today => null,
        AssistantPage.schedules => AssistantSchedules(daemon: daemon),
      },
      column: switch (page) {
        AssistantPage.today => TodayColumn(daemon: daemon),
        AssistantPage.schedules => null,
      },
    ),
  );
}
