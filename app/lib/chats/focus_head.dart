import 'dart:async';

import 'package:nushi/actions/acts.dart' show sideChatKey;
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/side_slot.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/panes.dart';

/// A focus chat's header (a side chat of the assistant's chat on one To
/// do item): its item, as the list has it now, with Done once ticked,
/// then
/// a band that says what it is, in plain words, and when it picked up from
/// the item's notes or the item left the list. Its − hides it, its ×
/// archives it, as a side chat's.

/// What the band says a focus chat is.
const focusChatWords =
    "This item's focus chat. It can look back at your main chat. Your main "
    'chat gets its result.';

/// What the band adds for a fresh chat after an archived one couldn't
/// come back, and for an item gone from the list.
const focusPickedWords =
    "The earlier focus chat couldn't reopen, so this one starts from the "
    "item's notes.";
const focusGoneWords = 'This item is no longer on the list.';

/// The state of [side]'s item in the list now: done, gone (the list
/// holds no item of its note), and its text; null text while the list
/// isn't read.
({String? text, bool done, bool gone}) focusItemState(
  Daemon daemon,
  ChatState side,
) {
  final list = daemon.todo.list;
  if (list == null) return (text: null, done: false, gone: false);
  for (final e in list.entries) {
    if (e.note == side.todo) return (text: e.text, done: e.done, gone: false);
  }
  return (text: null, done: false, gone: true);
}

/// The focus chat's top row, in its pane's header: a checklist, the item
/// (two lines, then cut, the whole in a tooltip), Done once ticked, hide
/// and archive.
class FocusRow extends StatelessWidget {
  const new({
    required this.side,
    required this.daemon,
    required this.onHide,
    required this.onClose,
    super.key,
  });

  final ChatState side;
  final Daemon daemon;
  final VoidCallback onHide;
  final FutureOr<void> Function() onClose;

  /// An icon button's box here.
  static const double _button = 15 + 2 * IconTap.header;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ListenableBuilder(
      listenable: daemon.todo,
      builder: (context, _) {
        final item = focusItemState(daemon, side);
        final text = item.text ?? focusTitleText(side);
        final style = theme.ui(t.text, size: 13, weight: FontWeight.w600);
        return LayoutBuilder(
          builder: (context, box) {
            final room = box.maxWidth;
            final title = LayoutBuilder(
              builder: (context, tb) {
                final cut = textWidth(context, text, style) > tb.maxWidth * 2;
                return tooltip(
                  context,
                  cut ? text : '',
                  Text(
                    text,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  ),
                );
              },
            );
            return Row(
              children: [
                if (room >= 140) ...[
                  Icon(Icons.checklist, size: 15, color: t.textSecondary),
                  const SizedBox(width: 8),
                ],
                Expanded(child: title),
                if (item.done && room >= 200) ...[
                  const SizedBox(width: 8),
                  const NotePill(
                    'Done',
                    tone: NoteTone.done,
                    icon: Icons.check,
                    tip: 'Ticked on your list',
                  ),
                ],
                const SizedBox(width: 4),
                if (room >= 2 * _button)
                  IconTap(
                    Icons.remove,
                    tooltip: withKey(
                      'Hide the focus chat',
                      keyLabel(sideChatKey),
                    ),
                    size: 15,
                    padding: IconTap.header,
                    onTap: onHide,
                  ),
                IconTap(
                  Icons.close,
                  tooltip: 'Close the focus chat. It stays in Archived.',
                  size: 15,
                  padding: IconTap.header,
                  onTap: onClose,
                ),
              ],
            );
          },
        );
      },
    );
  }
}

/// The band under a focus chat's header: what it is, in muted ink after
/// an info icon, and when it applies, that it picked up from its item's
/// notes; an item gone from the list puts a "Not on your list" pill at
/// its top, where the narrow pane's title row has no room for one.
class FocusBand extends StatelessWidget {
  const new({required this.side, required this.daemon, super.key});

  final ChatState side;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ListenableBuilder(
      listenable: daemon.todo,
      builder: (context, _) {
        final item = focusItemState(daemon, side);
        final words = [
          focusChatWords,
          if (!item.gone && side.picked) focusPickedWords,
        ].join(' ');
        return DecoratedBox(
          decoration: BoxDecoration(
            color: t.raised,
            border: Border(bottom: BorderSide(color: t.line)),
          ),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(
              NushiTheme.gutter,
              8,
              NushiTheme.gutter,
              8,
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 8,
              children: [
                Padding(
                  padding: const EdgeInsets.only(top: 1),
                  child: Icon(Icons.info_outline, size: 14, color: t.textMuted),
                ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    spacing: 6,
                    children: [
                      if (item.gone)
                        const NotePill(
                          'Not on your list',
                          tone: NoteTone.needs,
                          icon: Icons.remove_circle_outline,
                          tip: focusGoneWords,
                        ),
                      Text(words, style: theme.ui(t.textMuted, size: 12)),
                    ],
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

/// The header of [side], a focus chat: [FocusRow] in a pane header.
Widget focusHeader({
  required ChatState side,
  required Daemon daemon,
  required VoidCallback onHide,
  required FutureOr<void> Function() onClose,
}) => PaneHeader(
  end: PaneHeader.buttonsEnd,
  child: FocusRow(side: side, daemon: daemon, onHide: onHide, onClose: onClose),
);
