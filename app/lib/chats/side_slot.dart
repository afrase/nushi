import 'dart:async';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The side chat's slot beside a chat holds one at a time: a plain side
/// chat (Side chat, ⇧⌘B) or, beside the assistant's chat, a focus chat on
/// a To do item (Open). Opening the other kind, or another item's
/// focus chat, while one is there asks first ([closeSideFirst]).

/// What a focus chat's title starts with, before its item's text.
const focusTitlePrefix = 'To do: ';

/// The item a focus chat works on, as its title has it.
String focusTitleText(ChatState side) => side.title.startsWith(focusTitlePrefix)
    ? side.title.substring(focusTitlePrefix.length)
    : side.title;

/// What the sheet says it closes and keeps, of [side] beside a chat:
/// its title, then its body, which also says when closing stops a
/// running turn. [item] is a focus chat's item, in words.
({String title, String body}) closeSideWords(
  ChatState side,
  String item, {
  String opening = '',
}) {
  final focus = side.todo.isNotEmpty;
  final said = side.items.any(
    (it) => it.kind == ItemKind.ITEM_KIND_USER_MESSAGE,
  );
  final kept = !said
      ? 'You haven’t sent a message, so this chat won’t be saved.'
      : focus
      ? 'It stays in Archived and comes back when you open that item.'
      : 'It stays in Archived.';
  final then = opening.isEmpty
      ? 'Then a side chat opens.'
      : 'Then the focus chat on “$opening” opens.';
  return (
    title: focus ? 'Close the focus chat on “$item”?' : 'Close the side chat?',
    body: [
      kept,
      if (side.busy) "It's still working. Closing stops it.",
      then,
    ].join(' '),
  );
}

/// Asks before [chat]'s side chat gives its slot to another, then, once
/// **Close and open** is pressed, ends it as its × does (archived when
/// it has messages) and runs [open], the button spinning through both.
/// Whether it went; with no side chat open, [open] runs at once. [item]
/// names the open focus chat's item, [opening] the one opening (empty
/// for a side chat).
Future<bool> closeSideFirst(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
  Future<void> Function() open, {
  String item = '',
  String opening = '',
}) async {
  final side = chat.side.value;
  if (side == null) {
    await open();
    return true;
  }
  final words = closeSideWords(
    side,
    item.isEmpty ? focusTitleText(side) : item,
    opening: opening,
  );
  final went = await showDialog<bool>(
    context: context,
    builder: (context) => nushiDialog(words.title, Text(words.body), [
      Button(label: 'Cancel', onPressed: () => Navigator.pop(context, false)),
      Button(
        label: 'Close and open',
        kind: ButtonKind.primary,
        autofocus: true,
        runningLabel: 'Close and open',
        onPressed: () async {
          try {
            await daemon.archiveSide(chat);
          } on Object catch (e) {
            // As on its own ×; a no leaves it, and the sheet, as they are.
            if (!context.mounted ||
                !await endUnkept(context, daemon, chat, side, e)) {
              return;
            }
          }
          try {
            await open();
          } finally {
            if (context.mounted) Navigator.pop(context, true);
          }
        },
      ),
    ]),
  );
  return went ?? false;
}

/// Asks before ending [side], [chat]'s side chat, which couldn't be
/// archived ([why]), then deletes it ([DaemonSides.closeSide]). Whether it
/// is gone: ended here, or meanwhile (the daemon's doing).
Future<bool> endUnkept(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
  ChatState side,
  Object why,
) async {
  if (chat.side.value != side) return true;
  if (!await confirm(
    context,
    'End the side chat?',
    "It can't be archived: ${errorText(why)}. Its conversation is deleted; "
        'nothing from it is added to the chat.',
    'End',
    destructive: true,
  )) {
    return false;
  }
  // Waited for: the daemon opens no other while this one is there.
  if (chat.side.value == side) await daemon.closeSide(chat);
  return true;
}
