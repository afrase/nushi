import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// Whether [it] came from another chat's agent (ADR 0170): a message it
/// sent, or the label of a turn it was told ended. Neither is the user's:
/// no rewind, no Stop taking it back, no echo of the box's message.
bool isFromChat(Item it) =>
    it.kind == ItemKind.ITEM_KIND_USER_MESSAGE && it.hasFromChat();

/// Whether [e] is the label of a turn another chat was told ended (ADR
/// 0170): a user message with no text, drawn in the column as a
/// [ChatEndedLabel], as a schedule's is.
bool isChatEnded(Object? e) =>
    e is Item && isFromChat(e) && e.fromChat.ended.isNotEmpty;

/// The icon of a message from another chat, and of a chat tool's row.
const IconData chatIcon = Icons.forum_outlined;

/// The pill heading a message another chat's agent sent (ADR 0170): a
/// chat icon and "From" and the chat's title, on the accent's solid fill so
/// it never reads as the user's own message, the chat's live title (the
/// message's, from when it was sent, while the app has none). A press
/// opens that chat, archived or not. Once that chat is deleted it is the
/// same solid pill saying so, but no button: the message is still another
/// agent's. [compact], a size down, in the queue, where the title alone
/// goes beside the icon, its tooltip saying "From".
class FromChatPill extends StatelessWidget {
  const new(this.from, this.daemon, {super.key, this.compact = false});

  final FromChat from;
  final Daemon daemon;
  final bool compact;

  @override
  Widget build(BuildContext context) =>
      ChatWatch(daemon, from.id, builder: _build);

  Widget _build(BuildContext context) {
    final title = chatTitleOf(daemon, from.id, fallback: from.title);
    final label = compact ? title : 'From $title';
    if (chatGone(daemon, from.id)) {
      return NotePill(
        '$label, deleted',
        tone: NoteTone.solid,
        icon: chatIcon,
        body: !compact,
        tip: compact
            ? 'From $title, a chat since deleted'
            : 'That chat was deleted',
      );
    }
    return NotePill(
      label,
      tone: NoteTone.solid,
      icon: chatIcon,
      body: !compact,
      tip: compact ? 'From $title: open that chat' : 'Open $title',
      onTap: () => goToChat(context, daemon, from.id),
    );
  }
}

/// What a label of a turn another chat was told ended says after the
/// chat's title: how it ended there and when, "finished, 14:02".
String endedWords(Item item) {
  final how = item.fromChat.ended == 'failed' ? 'failed' : 'finished';
  final at = msTime(item.sent.toInt());
  if (at == null) return how;
  return '$how, ${two(at.hour)}:${two(at.minute)}';
}

/// The label of a turn a chat was told ended (ADR 0170, notify): a chat
/// icon, the chat's live title as a link to it, then "finished, 14:02"
/// or "failed" (in the failure's ink), in the column's flow as a
/// schedule's label is, on the Mac and the phone. A deleted chat's title
/// is plain text.
class ChatEndedLabel extends StatelessWidget {
  const new(this.item, this.daemon, {super.key});

  final Item item;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) =>
      ChatWatch(daemon, item.fromChat.id, builder: _build);

  Widget _build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final from = item.fromChat;
    final title = chatTitleOf(daemon, from.id, fallback: from.title);
    final failed = from.ended == 'failed';
    final gone = chatGone(daemon, from.id);
    final style = theme.ui(t.textMuted, size: 12);
    return Row(
      spacing: 6,
      children: [
        Icon(chatIcon, size: 14, color: failed ? t.crashed : t.textMuted),
        Flexible(
          child: gone
              ? Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: style,
                )
              : oneLine(
                  LinkText(
                    title,
                    size: 12,
                    tooltip: 'Open $title',
                    onTap: () => goToChat(context, daemon, from.id),
                  ),
                ),
        ),
        Text(
          endedWords(item),
          maxLines: 1,
          softWrap: false,
          style: failed ? theme.ui(t.crashed, size: 12) : style,
        ),
      ],
    );
  }
}

/// [child]'s text on one line, cut with an ellipsis: a link in a row.
Widget oneLine(Widget child) => DefaultTextStyle.merge(
  maxLines: 1,
  softWrap: false,
  overflow: TextOverflow.ellipsis,
  child: child,
);
