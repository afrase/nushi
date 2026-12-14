import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/new_chat.dart';
import 'package:nushi/chats/side_chat.dart' show showSide;
import 'package:nushi/chats/side_slot.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

// Open on a To do item (the page's rows, Today's card, a result's notice
// in the main chat): the item's focus chat beside the assistant's chat
// (OpenTodoFocus, API 173), a fresh session of its own that reads the
// item's note; nothing is sent, the user says what to do. Its result
// comes back to the main chat. An item with a project is coding work:
// its row's menu also opens a new chat in that project with the item in
// the box, never sent. The Mac's only.

/// Why Open on [e] can't act now, in a tooltip's words; empty when it
/// can.
String focusWhy(Daemon daemon, TodoEntry e) {
  if ((daemon.todo.list?.problem ?? '').isNotEmpty) {
    return "The assistant's home is moving.";
  }
  return '';
}

/// Open's tooltip on [e].
String openTip(Daemon daemon, TodoEntry e) {
  final why = focusWhy(daemon, e);
  return why.isNotEmpty ? why : 'Talk about it in its focus chat';
}

/// What Open says on an item changed here (ticked, snoozed, removed):
/// the row stands for the list as it was, so Open waits for the Undo or
/// the next visit.
const openAfterChange = 'Changed here. Undo it first to open this item.';

/// What a project item's new chat starts with in its box: its text, then
/// its first step and last result.
String projectDraft(TodoEntry e) => [
  e.text,
  if (e.step.isNotEmpty || e.result.isNotEmpty) '',
  if (e.step.isNotEmpty) 'First step: ${e.step}',
  if (e.result.isNotEmpty) 'Last result: ${e.result}',
].join('\n');

/// Why a new chat in [e]'s project can't start; empty when it can.
String projectChatWhy(TodoEntry e) {
  final why = e.e.projectWhy;
  if (why.isNotEmpty || e.e.projectFolder.isNotEmpty) return why;
  return "Nushi doesn't know its project's folder.";
}

/// A new chat in [e]'s project with the item in its box, unsent: the
/// project item's coding work, from its row's menu.
Future<void> todoProjectChat(
  BuildContext context,
  Daemon daemon,
  TodoEntry e,
) async {
  if (e.project.isEmpty || projectChatWhy(e).isNotEmpty) return;
  await newChat(context, daemon, e.e.projectFolder, draft: projectDraft(e));
}

/// Open on [e], as listed in [from]: its focus chat, the keyboard in its
/// box; nothing is sent.
Future<void> todoOpen(
  BuildContext context,
  Daemon daemon,
  TodoEntry e, {
  TodoList? from,
}) => _focus(context, daemon, entry: e, from: from);

/// A result notice's Open: the focus chat of the item whose note is
/// [note], which may be gone from the list.
Future<void> todoOpenNote(BuildContext context, Daemon daemon, String note) =>
    _focus(context, daemon, note: note);

/// The focus chat of [entry] (or of [note]) beside the assistant's chat:
/// shown at once when it's the one there; else, once the one there is
/// closed (asked first), the daemon's answer shown. Ends once its pane
/// shows, so the pressed button spins till then.
Future<void> _focus(
  BuildContext context,
  Daemon daemon, {
  TodoEntry? entry,
  String note = '',
  TodoList? from,
}) async {
  final main = daemon.assistantChat;
  if (main == null) return;
  final of = entry?.note ?? note;
  final there = main.side.value;
  if (there != null && of.isNotEmpty && there.todo == of) {
    showSide(main);
    there.draft.askFocus();
    return;
  }
  final toasts = Toasts.maybeOf(context);
  Future<void> open() async {
    try {
      final f = await daemon.todo.focus(e: entry, note: note, from: from);
      if (f.changed) {
        showToast(toasts, todoChangedWords, replace: true);
        return;
      }
      final item = entry == null
          ? null
          : f.list.entries
                .where((x) => x.index == entry.index && x.text == entry.text)
                .firstOrNull;
      daemon.showFocus(
        main,
        f.chatId,
        todo: item?.note ?? of,
        title: 'To do: ${item?.text ?? entry?.text ?? ''}',
        picked: f.picked,
      );
      showSide(main);
    } on Object catch (e) {
      showFailure(toasts, errorText(e));
    }
  }

  await closeSideFirst(
    context,
    daemon,
    main,
    open,
    item: there == null ? '' : focusItemText(daemon, there),
    opening: entry?.text ?? focusNoteText(daemon, note),
  );
}

/// The item [side], a focus chat, works on, as the list has it now; null
/// when the list doesn't hold it (gone, or not listed yet).
TodoEntry? focusEntry(Daemon daemon, ChatState side) {
  final list = daemon.todo.list;
  if (list == null || side.todo.isEmpty) return null;
  for (final e in list.entries) {
    if (e.note == side.todo) return e;
  }
  return null;
}

/// The item of [note] in words, as listed; empty when the list doesn't
/// hold it.
String focusNoteText(Daemon daemon, String note) =>
    daemon.todo.list?.entries.where((e) => e.note == note).firstOrNull?.text ??
    '';

/// The item [side] works on, in words: as listed, else as its title says.
String focusItemText(Daemon daemon, ChatState side) =>
    focusEntry(daemon, side)?.text ?? focusTitleText(side);

/// The assistant's focus chat open on [e], when it is one; null.
ChatState? focusOn(Daemon daemon, TodoEntry e) {
  final side = daemon.assistantChat?.side.value;
  if (side == null || e.note.isEmpty || side.todo != e.note) return null;
  return side;
}
