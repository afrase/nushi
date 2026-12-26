/// The rows of Nushi's chat tools (ADR 0170): `chat_send`, `chat_new` and
/// `chat_rename`, named for what they did, the chat they reached a link to
/// it. Their words are chat_tool_words.dart's.
library;

import 'dart:math' show max;

import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart' show capital;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/chat_tool_words.dart';
import 'package:nushi/transcript/from_chat_label.dart' show oneLine;
import 'package:nushi/transcript/tool_parts.dart';
import 'package:nushi/transcript/typed.dart';

export 'package:nushi/transcript/chat_tool_words.dart';

/// A chat tool's row's title: what it did, then the chat's title as a
/// link to it where the app has that chat ([links]); typed out as it
/// comes and shining while it runs, as any row's title.
class ChatToolTitle extends StatelessWidget {
  const new(this.item, {required this.shine, super.key, this.links});

  final Item item;
  final ChatToolLinks? links;
  final bool shine;

  @override
  Widget build(BuildContext context) => switch ((links, chatToolTarget(item))) {
    (final links?, final target?) => ChatWatch(
      links.daemon,
      target,
      builder: _build,
    ),
    _ => _build(context),
  };

  Widget _build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.textSecondary);
    final (head, title) = chatToolWords(item, links: links);
    final target = chatToolTarget(item);
    final known = links;
    if (known == null ||
        target == null ||
        title.isEmpty ||
        known.daemon.chatOf(target) == null &&
            !known.daemon.isAssistantChat(target)) {
      final line = title.isEmpty ? head : '$head $title';
      return Typed(
        TextSpan(text: line, style: style),
        shine: shine,
      );
    }
    // One line. Narrow, the link takes the room the head leaves, but
    // never less than half of it: the head, which says where the chat
    // went, gives way only past that, each to an ellipsis.
    return LayoutBuilder(
      builder: (context, box) {
        final room = box.maxWidth;
        var most = double.infinity;
        if (room.isFinite) {
          final words = TextPainter(
            text: TextSpan(text: head, style: style),
            textDirection: TextDirection.ltr,
            textScaler: MediaQuery.textScalerOf(context),
            maxLines: 1,
          )..layout();
          most = max(room / 2, room - words.width - 4);
          words.dispose();
        }
        return Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 4,
          children: [
            Flexible(
              child: Typed(
                TextSpan(text: head, style: style),
                shine: shine,
              ),
            ),
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: most),
              child: oneLine(
                LinkText(
                  title,
                  tooltip: 'Open $title',
                  onTap: () => goToChat(context, known.daemon, target),
                ),
              ),
            ),
          ],
        );
      },
    );
  }
}

/// What stands under a chat tool's row, as the row's one line has no room
/// for it and it should show without opening the call: the model and
/// effort a new chat is asked for ("On opus at high effort"), then a failed
/// call's refusal, the daemon's words ("That chat is archived. Use chat_new
/// for a new one.").
class ChatToolNotes extends StatelessWidget {
  const new(this.item, {required this.indent, super.key});

  final Item item;

  /// Where its row's title starts.
  final double indent;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    Widget note(String words, int lines) => Text(
      words,
      maxLines: lines,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(theme.t.textMuted, size: 12),
    );
    return Padding(
      padding: EdgeInsets.fromLTRB(indent, 0, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (chatToolPicks(item) case final picks?) note(capital(picks), 2),
          if (chatToolRefused(item)) note(serverOutput(item.text).trim(), 3),
        ],
      ),
    );
  }
}
