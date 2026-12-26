/// The rows of Nushi's chat tools (ADR 0170 and 0174), named for what they
/// did, the chat they reached a link to it. Their words are
/// chat_tool_words.dart's, and chats_words.dart's for the tools that change
/// several chats.
library;

import 'dart:math' show max, min;

import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart' show capital;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/chat_titles.dart';
import 'package:nushi/transcript/chat_tool_words.dart';
import 'package:nushi/transcript/chats_call.dart';
import 'package:nushi/transcript/chats_words.dart';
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
  Widget build(BuildContext context) =>
      switch ((links, chatToolTarget(item, links: links))) {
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
    final tail = chatToolTail(item);
    final target = chatToolTarget(item, links: links);
    final known = links;
    if (known == null ||
        target == null ||
        title.isEmpty ||
        known.daemon.chatOf(target) == null &&
            !known.daemon.isAssistantChat(target)) {
      final line = [
        head,
        if (title.isNotEmpty) title,
        if (tail.isNotEmpty) tail,
      ].join(' ');
      return Typed(
        TextSpan(text: line, style: style),
        shine: shine,
      );
    }
    // One line. Narrow, the link takes the room the head leaves, but
    // never less than half of it: the head, which says where the chat
    // went, gives way only past that, each to an ellipsis. With words after
    // the link the head is a verb and stays whole, and the link gives way
    // to those words first: they say what changed.
    return LayoutBuilder(
      builder: (context, box) {
        final room = box.maxWidth;
        var most = double.infinity;
        var after = double.infinity;
        if (room.isFinite) {
          final words = TextPainter(
            textDirection: TextDirection.ltr,
            textScaler: MediaQuery.textScalerOf(context),
            maxLines: 1,
          );
          // As it is drawn, and a hair more, so a rounding cuts nothing.
          final drawn = DefaultTextStyle.of(context).style.merge(style);
          double wide(String text) {
            words
              ..text = TextSpan(text: text, style: drawn)
              ..layout();
            return words.width + 1;
          }

          final left = room - wide(head) - 4;
          if (tail.isEmpty) {
            most = max(room / 2, left);
          } else {
            final both = max(0.0, left - 4);
            after = min(wide(tail), max(both * 0.6, both - wide(title)));
            most = both - after;
          }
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
            if (tail.isNotEmpty)
              ConstrainedBox(
                constraints: BoxConstraints(maxWidth: after),
                child: oneLine(Text(tail, style: style)),
              ),
          ],
        );
      },
    );
  }
}

/// What stands under a chat tool's row, as the row's one line has no room
/// for it and it should show without opening the call: the model and
/// effort a new chat is asked for ("On opus at high effort"); of a call
/// that changed several chats their titles, then what the row can't say
/// ([chatsNotes]: "Left alone: Oven timer (it is working)"); and a failed
/// call's refusal, the daemon's words ("No open chat has this id.
/// chats_list lists them.").
class ChatToolNotes extends StatelessWidget {
  const new(this.item, {required this.indent, super.key, this.links});

  /// What names and opens the chats, as [ChatToolTitle.links].
  final ChatToolLinks? links;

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
        spacing: 2,
        children: [
          if (chatToolPicks(item) case final picks?) note(capital(picks), 2),
          if (ChatsCall.of(item) case final call?) ...[
            if (_manyDone(call))
              ChatTitles(
                chatsOf(call, chatNames(links)),
                daemon: call.tool == 'chats_delete' ? null : links?.daemon,
              ),
            for (final words in chatsNotes(call, chatNames(links)))
              note(words, 4),
          ],
          if (chatToolRefused(item)) note(serverOutput(item.text).trim(), 3),
        ],
      ),
    );
  }
}

/// Whether [call] changed more than one chat, so their titles stand under
/// its row, which only counts them.
bool _manyDone(ChatsCall call) => call.done.where((c) => !c.later).length > 1;

/// Whether anything stands under [it]'s row ([ChatToolNotes]).
bool chatToolNoted(Item it) =>
    chatToolRefused(it) ||
    chatToolPicks(it) != null ||
    switch (ChatsCall.of(it)) {
      final call? =>
        _manyDone(call) || chatsNotes(call, chatNames(null)).isNotEmpty,
      null => false,
    };
