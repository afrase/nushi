import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_colors.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/inbox.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/sidebar/assistant_row.dart' show assistantIcon;
import 'package:nushi/text/path_name.dart';
import 'package:nushi/theme/theme.dart';

/// Whether the screen has little room for its text's size (a small phone,
/// or large text): a row's state then goes under its title.
bool inboxNarrow(BuildContext context) {
  final mq = MediaQuery.of(context);
  return mq.size.width / mq.textScaler.scale(1) < 300;
}

/// A chat in the list: its agent's mark, its title over its project, and
/// its state, the dot and the word the Mac has for it ([phaseWord]); its
/// color a chip before them ([ColorChip]), as on the Mac, which is where
/// one is set. The assistant's chat ([assistant]) shows its icon and its
/// name, as its row in the Mac's sidebar does, and why it needs the user.
class ChatRow extends StatelessWidget {
  const new(
    this.chat, {
    required this.onTap,
    super.key,
    this.assistant = false,
    this.pin = false,
    this.before = '',
  });

  final ChatState chat;
  final VoidCallback onTap;

  /// Whether [chat] is the assistant's (ADR 0168).
  final bool assistant;

  /// Whether a pinned chat says so (Recent, which has both).
  final bool pin;

  /// What goes before its project's name ([Inbox.before]).
  final String before;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ListenableBuilder(
      listenable: chat.look, // not at each streamed chunk
      builder: (context, _) {
        final asleep = recedes(chat);
        final title = phoneText(context, size: 15, weight: FontWeight.w500);
        // Asleep, its title and mark recede; where it is stays readable.
        final small = asleep ? t.textMuted : t.textSecondary;
        final narrow = inboxNarrow(context);
        final state = _State(chat);
        final under = assistant
            ? switch (NeedsWhy.of(chat)) {
                final why? => _whyLine(context, why, size: 12),
                null => null,
              }
            : Row(
                children: [
                  if (pin && chat.pin > 0) ...[
                    Icon(
                      Icons.push_pin,
                      size: 12,
                      color: small,
                      semanticLabel: 'Pinned',
                    ),
                    const SizedBox(width: 4),
                  ],
                  Flexible(
                    child: _Project(chat, before: before, color: small),
                  ),
                ],
              );
        return PhoneRow(
          onTap: onTap,
          minHeight: touch + 20,
          vertical: 10,
          child: Row(
            children: [
              _Mark(chat, fill: t.raised, assistant: assistant),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      assistant ? 'Assistant' : chat.shownTitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      // Asleep, it recedes, as on the Mac.
                      style: asleep ? recededTitle(title, t) : title,
                    ),
                    if (under != null) ...[const SizedBox(height: 2), under],
                    if (narrow) ...[const SizedBox(height: 4), state],
                  ],
                ),
              ),
              if (!narrow) ...[const SizedBox(width: 10), state],
            ],
          ),
        );
      },
    );
  }
}

/// A chat that needs the user, on the Needs you card: its project, its
/// title and why ([NeedsWhy]). Tap to open the chat and answer
/// the prompt. Once the chat no longer needs the user the row goes,
/// and as it fades it still says why it was there.
class NeedsRow extends StatefulWidget {
  const new(this.chat, {required this.onTap, super.key, this.before = ''});

  final ChatState chat;
  final VoidCallback onTap;

  /// [ChatRow.before].
  final String before;

  @override
  State<NeedsRow> createState() => _NeedsRowState();
}

class _NeedsRowState extends State<NeedsRow> {
  /// Why it needs the user, as last known: kept as the row goes.
  NeedsWhy _why = NeedsWhy.answer;

  @override
  Widget build(BuildContext context) {
    final NeedsRow(:chat, :before) = widget;
    final t = NushiTheme.of(context).t;
    return ListenableBuilder(
      listenable: chat.look,
      builder: (context, _) {
        _why = NeedsWhy.of(chat) ?? _why;
        return PhoneRow(
          onTap: widget.onTap,
          minHeight: touch + 20,
          vertical: 12,
          child: Row(
            children: [
              _Mark(chat, fill: t.base),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Icon(
                          switch (_why) {
                            .answer => Icons.help_outline,
                            .checks => Icons.error_outline,
                          },
                          size: 14,
                          color: t.needs,
                        ),
                        const SizedBox(width: 5),
                        Flexible(
                          child: _Project(
                            chat,
                            before: before,
                            color: t.textSecondary,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 2),
                    Text(
                      chat.shownTitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: phoneText(
                        context,
                        size: 15,
                        weight: FontWeight.w600,
                      ),
                    ),
                    const SizedBox(height: 2),
                    _whyLine(context, _why, size: 13),
                  ],
                ),
              ),
              if (chat.color case final c?) ...[
                const SizedBox(width: 10),
                ColorChip(c),
              ],
              if (!inboxNarrow(context)) ...[
                const SizedBox(width: 8),
                Icon(Icons.chevron_right, size: 18, color: t.needs),
              ],
            ],
          ),
        );
      },
    );
  }
}

/// Why a chat needs the user ([why]), under its title. It wraps where the
/// text is large: cut, it wouldn't say what for.
Widget _whyLine(BuildContext context, NeedsWhy why, {required double size}) =>
    Text(
      why.words,
      style: phoneText(
        context,
        size: size,
        color: NushiTheme.of(context).t.textSecondary,
      ),
    );

/// A chat's color, its dot and its state in a word.
class _State extends StatelessWidget {
  const new(this.chat);

  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final (word, color) = phaseWord(chat.phase, NushiTheme.of(context).t);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (chat.color case final c?) ...[
          ColorChip(c),
          const SizedBox(width: 8),
        ],
        ChatDot(chat: chat, sparks: true),
        const SizedBox(width: 5),
        Text(word, style: phoneText(context, color: color, size: 13)),
      ],
    );
  }
}

/// A chat's agent's mark on a disc of [fill]; the assistant's icon.
class _Mark extends StatelessWidget {
  const new(this.chat, {required this.fill, this.assistant = false});

  static const _disc = 36.0;
  static const _mark = 20.0;

  final ChatState chat;
  final Color fill;
  final bool assistant;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final asleep = recedes(chat) ? recededColor(t) : null;
    return Container(
      width: _disc,
      height: _disc,
      alignment: Alignment.center,
      decoration: BoxDecoration(color: fill, shape: BoxShape.circle),
      child: assistant
          ? Icon(assistantIcon, size: _mark, color: asleep ?? t.textSecondary)
          : AgentMark(chat.agent, size: _mark, color: asleep),
    );
  }
}

/// The project a chat is in, by its folder's name, after what tells it
/// from another of that name ([before]).
class _Project extends StatelessWidget {
  const new(this.chat, {required this.before, required this.color});

  final ChatState chat;
  final String before;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final style = phoneText(context, size: 12, color: color);
    return PathName(
      before,
      folderParts(chat.home, scratch: chat.scratch).$1,
      style: style,
      parentStyle: style,
    );
  }
}
