import 'dart:async';

import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_page.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_watch.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/ask_text.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';

/// How long a change's toast, with its Undo, stays.
const todoUndoFor = Duration(seconds: 10);

/// What the To do page's rows do (ChangeTodo through [TodoWatch]): a
/// change that moves a row (a tick, Someday, a removal) leaves
/// it in place, marked, with its Undo there (no toast: one would cover
/// the box at the page's top for its ten seconds); the rest (a due date,
/// waiting, an edit) take the list as it comes. A
/// refusal shows in a toast: "The list changed. Here it is again." when
/// the item isn't as listed any more.
mixin TodoOps on State<TodoPage> implements TodoRowHost {
  @override
  Daemon get daemon => widget.daemon;
  @override
  ChatState get chat => widget.chat;
  TodoWatch get watch => daemon.todo;

  /// The page's rows.
  TodoRows get rows;

  /// Places the rows again from the list now (an Undo's row back).
  void placeAgain();

  @override
  String get day => rows.list?.day ?? '';

  /// Chat about this on [r]'s item: its focus chat, nothing sent; ends
  /// once it shows.
  @override
  Future<void> open(TodoRow r) =>
      todoOpen(context, daemon, r.entry, from: rows.list);

  /// Says [c]'s refusal, if it was one; whether it was.
  bool _refused(TodoChanged c) {
    final why = c.changed ? todoChangedWords : c.refused;
    if (why.isEmpty) return false;
    if (mounted) showToast(Toasts.maybeOf(context), why, replace: true);
    return true;
  }

  /// [op] on [r]'s item, marking it [mark] in place at once (the check
  /// shows before the answer), its Undo beside it once answered.
  Future<void> _mark(TodoRow r, TodoMark mark, String op) async {
    final was = (r.mark, r.at, r.undo);
    void back() {
      if (!mounted) return;
      setState(() {
        r
          ..mark = was.$1
          ..at = was.$2
          ..undo = was.$3;
      });
    }

    setState(() {
      r
        ..mark = mark
        ..at = clock()
        ..undo = '';
    });
    final TodoChanged c;
    try {
      c = await watch.change(r.entry, op, from: rows.list);
    } on Object {
      back();
      rethrow;
    }
    if (_refused(c)) return back();
    if (!mounted) return;
    setState(() => r.undo = c.undo);
  }

  /// [op] on [r]'s item, which takes its place in the list as answered.
  Future<void> _op(TodoRow r, String op, {String value = ''}) async {
    final c = await watch.change(r.entry, op, value: value, from: rows.list);
    _refused(c);
  }

  @override
  Future<void> tick(TodoRow r) {
    if (r.mark == TodoMark.ticked || r.mark == TodoMark.unticked) {
      return undo(r);
    }
    if (r.entry.done) {
      return _mark(r, TodoMark.unticked, 'untick');
    }
    return _mark(r, TodoMark.ticked, 'tick');
  }

  @override
  Future<void> undo(TodoRow r) async {
    if (r.undo.isEmpty) return;
    final c = await watch.undo(r.undo);
    if (_refused(c) || !mounted) return;
    setState(() {
      r
        ..mark = null
        ..at = null
        ..undo = '';
    });
    placeAgain();
  }

  /// Takes [r] off the list.
  Future<void> remove(TodoRow r) => _mark(r, TodoMark.removed, 'remove');

  @override
  Future<void> saveEdit(TodoRow r, String? text) async {
    stopEdit();
    if (text == null || text.isEmpty || text == r.entry.text) return;
    r.edited = text;
    try {
      final c = await watch.change(r.entry, 'edit', value: text);
      if (_refused(c)) r.edited = null;
    } on Object {
      r.edited = null;
      rethrow;
    }
  }

  /// Ends an edit in place.
  void stopEdit();

  @override
  void openChat(String id) => daemon.select(id);

  @override
  bool chatGone(String id) => daemon.chatOf(id) == null;

  @override
  List<MenuEntry> menu(TodoRow r) {
    final e = r.entry;
    final chatWhy = r.mark != null ? openAfterChange : focusWhy(daemon, e);
    return [
      MenuEntry(
        'Edit title',
        icon: Icons.edit_outlined,
        shortcut: 'E',
        onPick: () => startEdit(r),
      ),
      if (!e.done) ...[
        MenuEntry('Due date…', icon: Icons.event_outlined, submenu: dueMenu(r)),
        MenuEntry(
          'Waiting on…',
          icon: Icons.hourglass_empty,
          onPick: () => _askWaiting(r),
        ),
        if (e.someday)
          MenuEntry(
            'Back to the list',
            icon: Icons.undo,
            onPick: () => _op(r, 'unsomeday'),
          )
        else
          MenuEntry(
            'Someday',
            icon: Icons.bedtime_outlined,
            onPick: () => _mark(r, TodoMark.someday, 'someday'),
          ),
      ],
      if (e.project.isNotEmpty)
        MenuEntry(
          'New chat in ${e.project}',
          icon: Icons.create_new_folder_outlined,
          tooltip: projectChatWhy(e),
          onPick: projectChatWhy(e).isEmpty
              ? () => todoProjectChat(context, daemon, e)
              : null,
        ),
      MenuEntry(
        'Chat about this',
        icon: Icons.forum_outlined,
        tooltip: chatWhy,
        onPick: chatWhy.isEmpty ? () => open(r) : null,
      ),
      MenuEntry.divider,
      MenuEntry(
        'Remove',
        icon: Icons.delete_outline,
        danger: true,
        onPick: () => remove(r),
      ),
    ];
  }

  @override
  List<MenuEntry> dueMenu(TodoRow r) {
    final d = dueDays(day);
    return [
      MenuEntry('Today', onPick: () => _op(r, 'due', value: day)),
      MenuEntry('Tomorrow', onPick: () => _op(r, 'due', value: d.tomorrow)),
      MenuEntry('Next Monday', onPick: () => _op(r, 'due', value: d.monday)),
      MenuEntry('Pick a date…', onPick: () => _askDue(r)),
      MenuEntry(
        'No due date',
        onPick: r.entry.due.isEmpty ? null : () => _op(r, 'due'),
      ),
    ];
  }

  /// Why [text] is no date to set; null when it is one.
  String? _notADate(String text) =>
      todoDay(text.trim()) == null ? 'That is not a date.' : null;

  // design: waits on the user's answer in a dialog, then on the call
  Future<void> _askDue(TodoRow r) async {
    final text = await askText(
      context,
      title: 'Due date',
      action: 'Set',
      initial: r.entry.due,
      hint: day,
      note: 'A date as YYYY-MM-DD.',
      check: (t) async => _notADate(t),
    );
    if (text == null || !mounted) return;
    await _op(r, 'due', value: text.trim());
  }

  Future<void> _askWaiting(TodoRow r) async {
    final text = await askText(
      context,
      title: 'Waiting on',
      action: 'Save',
      initial: r.entry.waiting,
      hint: 'Theo',
      note: 'Who it waits on. Empty takes it off.',
      allowEmpty: true,
    );
    if (text == null || !mounted || text == r.entry.waiting) return;
    await _op(r, 'waiting', value: text);
  }
}
