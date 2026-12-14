import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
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
/// change that moves a row (a tick, a snooze, Someday, a removal) leaves
/// it in place, marked, with an Undo there and in a toast; the rest
/// (Today, a due date, waiting, an edit) take the list as it comes. A
/// refusal shows in a toast: "The list changed. Here it is again." when
/// the item isn't as listed any more.
mixin TodoOps on State<TodoPage> implements TodoRowHost {
  @override
  Daemon get daemon => widget.daemon;
  ChatState get chat => widget.chat;
  TodoWatch get watch => daemon.todo;

  /// The page's rows.
  TodoRows get rows;

  /// Places the rows again from the list now (an Undo's row back).
  void placeAgain();

  @override
  String get day => rows.list?.day ?? '';

  @override
  Future<void> doIt(TodoRow r) =>
      todoDoIt(context, daemon, r.entry, from: rows.list);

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
  /// shows before the answer), with a toast saying [words] and its Undo.
  Future<void> _mark(
    TodoRow r,
    TodoMark mark,
    String op,
    String words, {
    String value = '',
  }) async {
    final was = (r.mark, r.at, r.snoozed, r.undo);
    void back() {
      if (!mounted) return;
      setState(() {
        r
          ..mark = was.$1
          ..at = was.$2
          ..snoozed = was.$3
          ..undo = was.$4;
      });
    }

    setState(() {
      r
        ..mark = mark
        ..at = clock()
        ..snoozed = value
        ..undo = '';
    });
    final TodoChanged c;
    try {
      c = await watch.change(r.entry, op, value: value, from: rows.list);
    } on Object {
      back();
      rethrow;
    }
    if (_refused(c)) return back();
    if (!mounted) return;
    setState(() => r.undo = c.undo);
    showToast(
      Toasts.maybeOf(context),
      words,
      replace: true,
      duration: todoUndoFor,
      action: (
        label: 'Undo',
        // design: the toast goes as it's pressed; the row shows the Undo
        onPressed: () => unawaited(undo(r).catchError((Object _) {})),
      ),
    );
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
      return _mark(
        r,
        TodoMark.unticked,
        'untick',
        'Back on your list: ${r.entry.text}',
      );
    }
    return _mark(r, TodoMark.ticked, 'tick', 'Done: ${r.entry.text}');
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

  /// Snoozes [r] till [date] (YYYY-MM-DD).
  Future<void> snooze(TodoRow r, String date) => _mark(
    r,
    TodoMark.snoozed,
    'snooze',
    'Snoozed till ${shortDate(date)}',
    value: date,
  );

  /// Picks [n] more of the day's three by Nushi's rule.
  Future<void> pick(int n) async => _refused(await watch.pick(n));

  /// Takes [r] off the list.
  Future<void> remove(TodoRow r) =>
      _mark(r, TodoMark.removed, 'remove', 'Removed');

  /// Makes [r] one of Today's three, or not.
  Future<void> toggleToday(TodoRow r) =>
      r.entry.group == TodoGroup.today ? _op(r, 'not_today') : _op(r, 'today');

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

  /// Whether three open items are Today's already.
  bool get _todayFull => (rows.list?.picks.length ?? 0) >= 3;

  @override
  List<MenuEntry> menu(TodoRow r) {
    final e = r.entry;
    final today = e.group == TodoGroup.today;
    return [
      if (!e.done) ...[
        if (e.someday)
          MenuEntry(
            'Back to the list',
            icon: Icons.undo,
            onPick: () => _op(r, 'unsomeday'),
          )
        else
          MenuEntry('Later', icon: Icons.snooze, submenu: later(r)),
        if (today)
          MenuEntry(
            'Not today',
            icon: Icons.wb_sunny_outlined,
            shortcut: 'T',
            onPick: () => _op(r, 'not_today'),
          )
        else
          MenuEntry(
            'Do today',
            icon: Icons.wb_sunny_outlined,
            shortcut: 'T',
            tooltip: _todayFull ? todayFull : '',
            onPick: _todayFull ? null : () => _op(r, 'today'),
          ),
      ],
      MenuEntry(
        'Edit',
        icon: Icons.edit_outlined,
        shortcut: 'E',
        onPick: () => startEdit(r),
      ),
      if (!e.done) ...[
        MenuEntry('Due date…', icon: Icons.event_outlined, submenu: _due(r)),
        MenuEntry(
          'Waiting on…',
          icon: Icons.hourglass_empty,
          onPick: () => _askWaiting(r),
        ),
      ],
      MenuEntry(
        'Open notes',
        icon: Icons.description_outlined,
        tooltip: e.note.isEmpty ? 'No notes yet.' : '',
        onPick: e.note.isEmpty ? null : () => chat.openInFiles(e.note),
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
  List<MenuEntry> later(TodoRow r) {
    final d = laterDays(day);
    return [
      MenuEntry('Tomorrow', onPick: () => snooze(r, d.tomorrow)),
      MenuEntry('Monday', onPick: () => snooze(r, d.monday)),
      MenuEntry('In a week', onPick: () => snooze(r, d.week)),
      MenuEntry('Pick a date…', onPick: () => _askSnooze(r)),
      MenuEntry(
        'Someday',
        onPick: r.entry.someday
            ? null
            : () => _mark(
                r,
                TodoMark.someday,
                'someday',
                'Moved to Someday: ${r.entry.text}',
              ),
      ),
    ];
  }

  List<MenuEntry> _due(TodoRow r) {
    final d = laterDays(day);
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

  /// Why [text] is no date to set: "" when it is one, after the list's
  /// day when [after].
  String? _notADate(String text, {required bool after}) {
    final d = todoDay(text.trim());
    if (d == null) return 'That is not a date.';
    final today = todoDay(day);
    if (after && today != null && !d.isAfter(today)) {
      return 'Snooze it to a day after today.';
    }
    return null;
  }

  // design: waits on the user's answer in a dialog, then on the call
  Future<void> _askSnooze(TodoRow r) async {
    final text = await askText(
      context,
      title: 'Snooze till',
      action: 'Snooze',
      hint: laterDays(day).week,
      note: 'A date as YYYY-MM-DD. The item hides until that day.',
      check: (t) async => _notADate(t, after: true),
    );
    if (text == null || !mounted) return;
    await snooze(r, text.trim());
  }

  Future<void> _askDue(TodoRow r) async {
    final text = await askText(
      context,
      title: 'Due date',
      action: 'Set',
      initial: r.entry.due,
      hint: day,
      note: 'A date as YYYY-MM-DD.',
      check: (t) async => _notADate(t, after: false),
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
