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

// Do it and Open on a To do item (the page's rows, Today's card, a
// result's notice in the main chat): the item's focus chat beside the
// assistant's chat (OpenTodoFocus, API 173), a fresh session of its own
// that reads the item's note; its result comes back to the main chat. An
// item with a project is coding work: its Do it opens a new chat in that
// project with the item in the box, never sent. The Mac's only.

/// Why Do it and Open on [e] can't act now, in a tooltip's words; empty
/// when they can. Do it on a project item says why it can't open a chat
/// there ([doIt]).
String focusWhy(Daemon daemon, TodoEntry e, {bool doIt = false}) {
  if ((daemon.todo.list?.problem ?? '').isNotEmpty) {
    return "The assistant's home is moving.";
  }
  if (doIt && e.project.isNotEmpty) return e.e.projectWhy;
  return '';
}

/// Do it's tooltip on [e]: what it does, or why it can't.
String doItTip(Daemon daemon, TodoEntry e) {
  final why = focusWhy(daemon, e, doIt: true);
  if (why.isNotEmpty) return why;
  if (e.project.isNotEmpty) return 'New chat in ${e.project}';
  if (e.byAChat) {
    return 'Another chat added this, so its focus chat opens without '
        'starting. Read it first.';
  }
  return 'Start on it in its focus chat';
}

/// Do it's icon on [e]: a new folder on a project item, whose Do it opens
/// a new chat in its project instead of starting its own chat.
IconData? doItIcon(TodoEntry e, {IconData? plain}) =>
    e.project.isNotEmpty ? Icons.create_new_folder_outlined : plain;

/// Open's tooltip on [e].
String openTip(Daemon daemon, TodoEntry e) {
  final why = focusWhy(daemon, e);
  return why.isNotEmpty ? why : 'Talk about it in its focus chat';
}

/// What a project item's new chat starts with in its box: its text, then
/// its first step and last result.
String projectDraft(TodoEntry e) => [
  e.text,
  if (e.step.isNotEmpty || e.result.isNotEmpty) '',
  if (e.step.isNotEmpty) 'First step: ${e.step}',
  if (e.result.isNotEmpty) 'Last result: ${e.result}',
].join('\n');

/// Do it on [e], as listed in [from]: a project item's new chat with it
/// in the box, unsent; else its focus chat, started on it, unless another
/// chat added it.
Future<void> todoDoIt(
  BuildContext context,
  Daemon daemon,
  TodoEntry e, {
  TodoList? from,
}) async {
  if (e.project.isNotEmpty) {
    final folder = e.e.projectFolder;
    if (folder.isEmpty || e.e.projectWhy.isNotEmpty) return;
    await newChat(context, daemon, folder, draft: projectDraft(e));
    return;
  }
  // Another chat's words: opened to read, never started on (the daemon
  // sends nothing either).
  await _focus(context, daemon, entry: e, from: from, doIt: !e.byAChat);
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
  bool doIt = false,
}) async {
  final main = daemon.assistantChat;
  if (main == null) return;
  final of = entry?.note ?? note;
  final there = main.side.value;
  if (there != null && of.isNotEmpty && there.todo == of) {
    showSide(main);
    if (!doIt) there.draft.askFocus();
    return;
  }
  final toasts = Toasts.maybeOf(context);
  Future<void> open() async {
    try {
      final f = await daemon.todo.focus(
        e: entry,
        note: note,
        doIt: doIt,
        from: from,
      );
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
        box: !doIt,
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
