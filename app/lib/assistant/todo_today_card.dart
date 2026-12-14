import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_ops.dart' show todoUndoFor;
import 'package:nushi/assistant/todo_today_parts.dart';
import 'package:nushi/assistant/todo_watch.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/text/clock.dart';

/// The To do today card's title, which keys its place and its fold.
const todoTodayTitle = 'To do today';

/// The pick lit on Today's card, by its text, for the list's day: the
/// one the user clicked there, kept while the app runs; another day's
/// is none.
final ValueNotifier<({String day, String text})?> todoLit = runValue(null);

/// Today's To do today card (focus first): the first card of Today's
/// column, from the list the daemon holds ([Daemon.todo]). One of the
/// day's picks is lit, with its first step and Do it and Open; the
/// others are a line each, and a click on one's text lights it. See all
/// goes to the To do page. No counts. Null on the phone, below
/// [todoApi], and while the assistant is off.
PanelWidget? todoTodayCard(Daemon daemon) {
  final watch = daemon.todo;
  if (!daemon.showsTodo || !watch.here) return null;
  return PanelWidget(
    title: todoTodayTitle,
    action: LinkText(
      'See all',
      size: PanelType.detail,
      tooltip: 'Open the To do page',
      onTap: () => daemon.go(const AssistantPlace(AssistantPage.todo)),
    ),
    rows: [(null, TodoTodayBody(key: const ValueKey('todo-today'), daemon))],
  );
}

/// The card's rows, in each of the list's states: listing, failed, the
/// home moving, an empty list, nothing picked, all done, or the picks.
/// A pick ticked here stays in its place, struck, with an Undo, until
/// the card is built again once the user leaves Today; then the next
/// open pick lights.
class TodoTodayBody extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  State<TodoTodayBody> createState() => _TodoTodayBodyState();
}

class _TodoTodayBodyState extends State<TodoTodayBody> {
  TodoWatch get _watch => widget.daemon.todo;

  /// The picks shown, by text, in their order: those ticked here keep
  /// their place among them.
  var _order = <String>[];

  /// The picks ticked here, by text.
  final _ticked = <String, TickedPick>{};

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([_watch, todoLit]),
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
      final picks = _picks(list);
      if (picks.isEmpty) return _none(list);
      final lit = _lit(list, picks);
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final p in picks)
            if (p.entry.text == lit)
              TodoLitPick(
                entry: p.entry,
                day: list.day,
                ticked: p.ticked,
                onTick: () => _tick(p),
                onUndo: p.ticked?.undo.isEmpty ?? true
                    ? null
                    : () => _undo(p.ticked!),
                doItTip: doItTip(widget.daemon, p.entry),
                openTip: openTip(widget.daemon, p.entry),
                onDoIt: focusWhy(widget.daemon, p.entry, doIt: true).isEmpty
                    ? () =>
                          todoDoIt(context, widget.daemon, p.entry, from: list)
                    : null,
                onOpen: focusWhy(widget.daemon, p.entry).isEmpty
                    ? () =>
                          todoOpen(context, widget.daemon, p.entry, from: list)
                    : null,
              )
            else
              TodoPickLine(
                entry: p.entry,
                day: list.day,
                ticked: p.ticked != null,
                onTick: () => _tick(p),
                onUndo: p.ticked?.undo.isEmpty ?? true
                    ? null
                    : () => _undo(p.ticked!),
                onLight: p.ticked != null
                    ? null
                    : () => todoLit.value = (day: list.day, text: p.entry.text),
              ),
        ],
      );
    },
  );

  /// What the card says with no pick to show: an empty list, nothing
  /// picked, or all three done; with the press that changes it.
  Widget _none(TodoList list) {
    final daemon = widget.daemon;
    if (list.entries.isEmpty) {
      return TodoCardLine(
        words: 'Your list is empty.',
        label: 'Open To do',
        onPress: () => daemon.go(const AssistantPlace(AssistantPage.todo)),
      );
    }
    final canPick = list.entries.any((e) => e.group == TodoGroup.next);
    final allDone = list.picksDone.isNotEmpty;
    final n = allDone ? 1 : 3;
    return TodoCardLine(
      words: allDone
          ? picksDoneWords(list.picksDone.length)
          : 'Nothing picked for today.',
      label: allDone ? 'Pick one more' : 'Pick three',
      tooltip: canPick ? '' : nothingToPick,
      onPress: canPick ? () => _pick(n) : null,
    );
  }

  /// The picks shown: the open ones, and those ticked here where they
  /// were.
  List<({TodoEntry entry, TickedPick? ticked})> _picks(TodoList list) {
    final open = {for (final e in list.picks) e.text: e};
    final order = [
      for (final text in _order)
        if (_ticked.containsKey(text) || open.containsKey(text)) text,
      for (final text in open.keys)
        if (!_order.contains(text)) text,
    ];
    _order = order;
    return [
      for (final text in order)
        switch (_ticked[text]) {
          final t? => (entry: t.entry, ticked: t),
          null => (entry: open[text]!, ticked: null),
        },
    ];
  }

  /// The text of the pick that's lit: the one clicked today while it
  /// shows, else the first open one; the first shown when all are
  /// ticked here.
  String _lit(
    TodoList list,
    List<({TodoEntry entry, TickedPick? ticked})> picks,
  ) {
    final chosen = todoLit.value;
    if (chosen != null &&
        chosen.day == list.day &&
        picks.any((p) => p.entry.text == chosen.text)) {
      return chosen.text;
    }
    return (picks.where((p) => p.ticked == null).firstOrNull ?? picks.first)
        .entry
        .text;
  }

  /// Ticks [p]'s item, or undoes a tick made here. The check shows at
  /// once; the lit one stays lit, struck, with its Undo.
  Future<void> _tick(({TodoEntry entry, TickedPick? ticked}) p) async {
    if (p.ticked case final t?) return await _undo(t);
    final list = _watch.list;
    if (list == null) return;
    final e = p.entry;
    final ticked = TickedPick(e, clock());
    if (_lit(list, _picks(list)) == e.text) {
      todoLit.value = (day: list.day, text: e.text);
    }
    setState(() => _ticked[e.text] = ticked);
    final TodoChanged c;
    try {
      c = await _watch.change(e, 'tick', from: list);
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
    showToast(
      Toasts.maybeOf(context),
      'Done: ${e.text}',
      replace: true,
      duration: todoUndoFor,
      action: (
        label: 'Undo',
        // design: the toast goes as it's pressed; the card shows the Undo
        onPressed: () => unawaited(_undo(ticked).catchError((Object _) {})),
      ),
    );
  }

  /// Undoes the tick [t] made here: the item is open again where it was.
  Future<void> _undo(TickedPick t) async {
    if (t.undo.isEmpty) return;
    final c = await _watch.undo(t.undo);
    if (_refused(c) || !mounted) return;
    setState(() => _ticked.remove(t.entry.text));
  }

  Future<void> _pick(int n) async => _refused(await _watch.pick(n));

  /// Says [c]'s refusal in a toast, if it was one; whether it was.
  bool _refused(TodoChanged c) {
    final why = c.changed ? todoChangedWords : c.refused;
    if (why.isEmpty) return false;
    if (mounted) showToast(Toasts.maybeOf(context), why, replace: true);
    return true;
  }
}
