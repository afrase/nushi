import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// How a chat is opened from inside another one where the Mac's pick of
/// a chat isn't enough: the phone's, which puts the chat's screen over the
/// one it was opened from, so Back comes back. Above the phone's screens;
/// the Mac has none and picks the chat.
class ChatOpener extends InheritedWidget {
  const new({required this.open, required super.child, super.key});

  /// Opens `chat` from `context`, a place under the navigator. It returns
  /// once the chat shows, not once it's left.
  final void Function(BuildContext context, ChatState chat) open;

  static ChatOpener? _of(BuildContext context) =>
      context.getInheritedWidgetOfExactType<ChatOpener>();

  @override
  bool updateShouldNotify(ChatOpener oldWidget) => open != oldWidget.open;
}

/// Opens chat [id] (ADR 0170: another chat's message, a chat tool's row):
/// on the phone over the one it was opened from, on the Mac as a pick in
/// the sidebar would, archived or not. Nothing for a chat the app doesn't
/// have.
void goToChat(BuildContext context, Daemon daemon, String id) {
  final chat = daemon.chatOf(id);
  if (chat == null) return;
  if (ChatOpener._of(context) case final opener?) {
    return opener.open(context, chat);
  }
  daemon.select(id);
}

/// The title chat [id] shows now: the assistant's "Assistant", another's
/// own once it has one; [fallback] (what the daemon said it was when it
/// told of it) for a chat the app doesn't have or that has none yet, and
/// "New chat" without that either.
String chatTitleOf(Daemon daemon, String id, {String fallback = ''}) {
  if (daemon.isAssistantChat(id)) return 'Assistant';
  final title = daemon.chatOf(id)?.title ?? '';
  if (title.isNotEmpty) return title;
  return fallback.isEmpty ? 'New chat' : fallback;
}

/// Whether chat [id] is gone: deleted, as far as the daemon's list says
/// (before it's listed, nothing is known gone).
bool chatGone(Daemon daemon, String id) =>
    daemon.chatsListed &&
    daemon.chatOf(id) == null &&
    !daemon.isAssistantChat(id);

/// Builds what names chat [id] again as it changes (renamed, archived)
/// and as the daemon's list does (deleted, or listed at last).
class ChatWatch extends StatelessWidget {
  const new(this.daemon, this.id, {required this.builder, super.key});

  final Daemon daemon;
  final String id;
  final WidgetBuilder builder;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: daemon,
    builder: (context, _) => switch (daemon.chatOf(id)) {
      final chat? => ListenableBuilder(
        listenable: chat,
        builder: (c, _) => builder(c),
      ),
      null => builder(context),
    },
  );
}
