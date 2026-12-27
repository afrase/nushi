import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_rows.dart' show todoToShow;
import 'package:nushi/assistant/todo_today_parts.dart';
import 'package:nushi/assistant/todo_watch.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// The To do card's title, which keys its place and its fold.
const todoCardTitle = 'To do';

/// How many items the card shows.
const todoCardItems = 5;

/// Today's To do card: the first card of Today's column, from the list
/// the daemon holds ([Daemon.todo]): its first open items (not waiting,
/// not Someday) in the list's order, a line each. A click on one's title
/// shows it on the To do page; See all goes there. No counts. Null on
/// the phone, and while the assistant is off.
PanelWidget? todoTodayCard(Daemon daemon) {
  final watch = daemon.todo;
  if (!daemon.showsTodo || !watch.here) return null;
  return PanelWidget(
    title: todoCardTitle,
    action: LinkText(
      'See all',
      size: PanelType.detail,
      tooltip: 'Open the To do page',
      onTap: () => daemon.go(const AssistantPlace(AssistantPage.todo)),
    ),
    rows: [(null, TodoTodayBody(key: const ValueKey('todo-today'), daemon))],
  );
}

/// Whether [e] is open on the list: not done, not waiting, not Someday.
bool _open(TodoEntry e) =>
    !e.done && e.group != TodoGroup.waiting && e.group != TodoGroup.later;

/// The card's rows, in each of the list's states: listing, failed, the
/// home moving, nothing open, or the items. An item ticked here stays in
/// its place, struck, with an Undo, until the card is built again once
/// the user leaves Today.
class TodoTodayBody extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  State<TodoTodayBody> createState() => _TodoTodayBodyState();
}

class _TodoTodayBodyState extends State<TodoTodayBody> {
  TodoWatch get _watch => widget.daemon.todo;

  /// The items shown, by text, in their order: those ticked here keep
  /// their place among them.
  var _order = <String>[];

  /// The items ticked here, by text.
  final _ticked = <String, TickedItem>{};

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: _watch,
    builder: (context, _) {
      final watch = _watch;
      final list = watch.list;
      if (list == null) {
        if (watch.error.isNotEmpty) {
          return TodoCardLine(
            words: "Couldn't read your list.",
            failed: true,
            label: 'Try again',
            onPress: watch.refresh,
          );
        }
        return const TodoCardLoading();
      }
      if (list.problem.isNotEmpty) {
        return const TodoCardLine(
          words: "Your list shows once the home's move is done.",
        );
      }
      final items = _items(list);
      if (items.isEmpty) {
        return TodoCardLine(
          words: list.entries.isEmpty
              ? 'Nothing on your list'
              : 'No open items',
        );
      }
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final i in items)
            TodoCardItem(
              entry: i.entry,
              day: list.day,
              ticked: i.ticked != null,
              onTick: () => _tick(i),
              onUndo: i.ticked?.undo.isEmpty ?? true
                  ? null
                  : () => _undo(i.ticked!),
              onShow: () => _show(i.entry),
            ),
        ],
      );
    },
  );

  /// The items shown: those ticked here where they were, the others
  /// filled in from the list's open items in its order.
  List<({TodoEntry entry, TickedItem? ticked})> _items(TodoList list) {
    final open = list.entries
        .where((e) => _open(e) && !_ticked.containsKey(e.text))
        .iterator;
    final items = <({TodoEntry entry, TickedItem? ticked})>[];
    for (var at = 0; items.length < todoCardItems; at++) {
      final ticked = at < _order.length ? _ticked[_order[at]] : null;
      if (ticked != null) {
        items.add((entry: ticked.entry, ticked: ticked));
      } else if (open.moveNext()) {
        items.add((entry: open.current, ticked: null));
      } else if (at >= _order.length) {
        break;
      }
    }
    _order = [for (final i in items) i.entry.text];
    return items;
  }

  /// Shows [e] on the To do page, selected with its detail open.
  void _show(TodoEntry e) {
    todoToShow.value = e;
    widget.daemon.go(const AssistantPlace(AssistantPage.todo));
  }

  /// Ticks [i]'s item, or undoes a tick made here. The check shows at
  /// once; the item stays in its place, struck, with its Undo (the one
  /// Undo: no toast).
  Future<void> _tick(({TodoEntry entry, TickedItem? ticked}) i) async {
    if (i.ticked case final t?) return await _undo(t);
    final e = i.entry;
    final ticked = TickedItem(e);
    setState(() => _ticked[e.text] = ticked);
    final TodoChanged c;
    try {
      c = await _watch.change(e, 'tick');
    } on Object {
      if (mounted) setState(() => _ticked.remove(e.text));
      rethrow;
    }
    if (_refused(c)) {
      if (mounted) setState(() => _ticked.remove(e.text));
      return;
    }
    if (!mounted) return;
    setState(() => ticked.undo = c.undo);
  }

  /// Undoes the tick [t] made here: the item is open again where it was.
  Future<void> _undo(TickedItem t) async {
    if (t.undo.isEmpty) return;
    final c = await _watch.undo(t.undo);
    if (_refused(c) || !mounted) return;
    setState(() => _ticked.remove(t.entry.text));
  }

  /// Says [c]'s refusal in a toast, if it was one; whether it was.
  bool _refused(TodoChanged c) {
    final why = c.changed ? todoChangedWords : c.refused;
    if (why.isEmpty) return false;
    if (mounted) showToast(Toasts.maybeOf(context), why, replace: true);
    return true;
  }
}
