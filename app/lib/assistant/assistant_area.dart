import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_area.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// The assistant's place (ADR 0168): its one chat's own view, on [page],
/// with the chat's side panes right of it as in any chat (ADR 0123). For
/// now the chat's area on every page; its header, Today and Schedules
/// come next.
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
  Widget build(BuildContext context) =>
      ChatArea(chat, daemon, notices: notices);
}
