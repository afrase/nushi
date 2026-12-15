import 'dart:math' show max;

import 'package:flutter/services.dart';
import 'package:nushi/actions/run_action.dart';
import 'package:nushi/assistant/todo_capture.dart';
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_ops.dart';
import 'package:nushi/assistant/todo_page_parts.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/theme/theme.dart';

/// The folded sections opened while the app runs (not kept past it).
final Set<TodoSection> todoFoldsOpen = runSet();

/// The To do page's last line.
const todoFooter =
    'Open gives the item its own focus chat, with its notes, to talk it '
    'through. Your main chat gets its result.';

/// The assistant's To do page (the Mac's, API 173): one calm list of its
/// home's TODO.md, as the daemon lists it ([Daemon.todo]). The box to add
/// to it, what was added on this visit, Today's three (a size larger,
/// each with its first step), Next (the late
/// first), then Waiting, Later and Someday, and Done, folded. A row
/// changed here stays where it was, in its new state with an Undo, until
/// the page is left; a listing another's change caused waits until the
/// pointer is off the rows. The rows are one focus stop: ↑ and ↓ move the
/// selection, Space ticks, E edits, L opens Later, T toggles Today,
/// Delete removes, `.` opens ⋯, Esc lets go.
class TodoPage extends StatefulWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;

  /// The assistant's chat, whose home holds the list's notes.
  final ChatState chat;

  /// The content's widest; narrower windows give it all their width.
  static const maxWidth = 840.0;

  @override
  State<TodoPage> createState() => _TodoPageState();
}

class _TodoPageState extends State<TodoPage> with TodoOps {
  @override
  final rows = TodoRows();

  /// The keyboard's row, the row whose detail shows, the row edited.
  int? _selected;
  int? _detail;
  int? _editing;

  /// Whether the pointer is over the rows, and whether a listing waits
  /// for it to leave.
  bool _pointerIn = false;
  bool _pending = false;

  final _listFocus = FocusNode(debugLabel: 'todo list');
  final _scroll = ScrollController();
  final _keys = <int, GlobalKey>{};
  final _menus = <int, MenuController>{};
  final _laters = <int, MenuController>{};

  @override
  void initState() {
    super.initState();
    watch.addListener(_listed);
    if (watch.list case final l?) _take(l);
  }

  @override
  void dispose() {
    watch.removeListener(_listed);
    _listFocus.dispose();
    _scroll.dispose();
    super.dispose();
  }

  /// A new list (or its failure): placed now when it's a write's answer
  /// or the pointer is off the rows, else as it leaves them.
  void _listed() {
    final l = watch.list;
    if (l != null && l != rows.list && !watch.byWrite && _pointerIn) {
      _pending = true;
      return;
    }
    setState(() {
      if (l != null) _take(l);
    });
  }

  /// Places [l]'s items, and selects the one Today's card asked to show,
  /// its detail open, once it's among them.
  void _take(TodoList l) {
    rows.take(l);
    final e = todoToShow.value;
    if (e == null) return;
    final r =
        rows.all
            .where((r) => r.entry.index == e.index && r.entry.line == e.line)
            .firstOrNull ??
        rows.all.where((r) => r.entry.text == e.text).firstOrNull;
    if (r == null) return;
    todoToShow.value = null;
    final s = rows.sectionOfRow(r);
    if (s != null && _folds(s)) todoFoldsOpen.add(s);
    _selected = _detail = r.id;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      _listFocus.requestFocus();
      if (_keys[r.id] case final key?) revealRow(key, down: true);
    });
  }

  void _pointer({required bool inside}) {
    _pointerIn = inside;
    if (!inside && _pending) {
      _pending = false;
      _listed();
    }
  }

  @override
  void placeAgain() {
    if (watch.list case final l?) setState(() => rows.take(l));
  }

  @override
  void pressRow(TodoRow r) {
    _listFocus.requestFocus();
    setState(() {
      final open = _detail == r.id;
      _selected = open ? null : r.id;
      _detail = open ? null : r.id;
    });
  }

  @override
  void startEdit(TodoRow r) => setState(() {
    _editing = r.id;
    _selected = r.id;
  });

  @override
  void stopEdit() {
    if (!mounted) return;
    setState(() => _editing = null);
    _listFocus.requestFocus();
  }

  /// The rows the keyboard walks: every shown one, top to bottom.
  List<TodoRow> get _shown => [
    for (final s in TodoSection.values)
      if (!_folds(s) || todoFoldsOpen.contains(s)) ...rows.sections[s]!,
  ];

  static bool _folds(TodoSection s) =>
      s == TodoSection.waiting ||
      s == TodoSection.later ||
      s == TodoSection.done;

  void _select(TodoRow r, {required bool down}) {
    setState(() {
      if (_detail != r.id) _detail = null;
      _selected = r.id;
    });
    if (_keys[r.id] case final key?) revealRow(key, down: down);
  }

  /// Shows the open item at line [index]: its fold opened, selected and
  /// scrolled to.
  void _show(int index) {
    final r = rows.all.where((r) => r.entry.index == index).firstOrNull;
    if (r == null) return;
    final s = rows.sectionOfRow(r);
    if (s != null && _folds(s)) todoFoldsOpen.add(s);
    _listFocus.requestFocus();
    _select(r, down: true);
  }

  /// Tab from the box into the rows selects the first.
  void _focused(bool on) {
    // The rows' own controls (⋯) taking the focus select nothing.
    if (!on || !_listFocus.hasPrimaryFocus) return;
    if (_selected != null || _shown.isEmpty) return;
    _select(_shown.first, down: false);
  }

  KeyEventResult _key(FocusNode _, KeyEvent e) {
    if (e is! KeyDownEvent && e is! KeyRepeatEvent || _editing != null) {
      return KeyEventResult.ignored;
    }
    final shown = _shown;
    final r = rows.byId(_selected);
    final at = r == null ? -1 : shown.indexOf(r);
    final key = e.logicalKey;
    if (key == LogicalKeyboardKey.arrowDown ||
        key == LogicalKeyboardKey.arrowUp) {
      if (shown.isEmpty) return KeyEventResult.handled;
      final down = key == LogicalKeyboardKey.arrowDown;
      final to = at < 0
          ? (down ? 0 : shown.length - 1)
          : (at + (down ? 1 : -1)).clamp(0, shown.length - 1);
      _select(shown[to], down: down);
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.escape) {
      if (_selected == null && _detail == null) return KeyEventResult.ignored;
      setState(() => _selected = _detail = null);
      return KeyEventResult.handled;
    }
    if (r == null || e is KeyRepeatEvent) return KeyEventResult.ignored;
    void run(Future<void> Function() call, String running) =>
        PressPlace.of(context).run(call, running: running);
    switch (key) {
      case LogicalKeyboardKey.space:
        run(() => tick(r), '');
      case LogicalKeyboardKey.enter || LogicalKeyboardKey.numpadEnter
          when r.mark == null:
        if (focusWhy(daemon, r.entry).isNotEmpty) {
          return KeyEventResult.handled;
        }
        run(() => open(r), '');
      case LogicalKeyboardKey.keyE when r.mark != TodoMark.removed:
        startEdit(r);
      case LogicalKeyboardKey.keyL when r.mark == null && !r.entry.done:
        _laters[r.id]?.open();
      case LogicalKeyboardKey.keyT when r.mark == null && !r.entry.done:
        run(() => toggleToday(r), 'Changing today’s three…');
      case LogicalKeyboardKey.delete || LogicalKeyboardKey.backspace
          when r.mark == null:
        run(() => remove(r), '');
      case LogicalKeyboardKey.period when r.mark != TodoMark.removed:
        _menus[r.id]?.open();
      default:
        return KeyEventResult.ignored;
    }
    return KeyEventResult.handled;
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ColoredBox(color: t.base, child: _body(context));
  }

  Widget _body(BuildContext context) {
    final theme = NushiTheme.of(context);
    final list = rows.list;
    if (list == null) {
      if (watch.error.isNotEmpty) {
        return TodoPageNote.failed(watch.error, onRetry: watch.refresh);
      }
      return const TodoSkeleton();
    }
    if (list.problem.isNotEmpty) return const TodoPageNote.held();
    return SingleChildScrollView(
      controller: _scroll,
      padding: const EdgeInsets.fromLTRB(
        NushiTheme.gutter,
        20,
        NushiTheme.gutter,
        NushiTheme.gutter,
      ),
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: TodoPage.maxWidth),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              TodoCapture(
                watch: watch,
                onAdded: (a) =>
                    setState(() => rows.take(a.list, added: a.index)),
                onShow: _show,
              ),
              Focus(
                focusNode: _listFocus,
                onKeyEvent: _key,
                onFocusChange: _focused,
                child: MouseRegion(
                  onEnter: (_) => _pointer(inside: true),
                  onExit: (_) => _pointer(inside: false),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: _sections(context),
                  ),
                ),
              ),
              const SizedBox(height: 14),
              Text(todoFooter, style: theme.ui(theme.t.textMuted, size: 12)),
            ],
          ),
        ),
      ),
    );
  }

  Widget _row(TodoRow r, {bool large = false}) => TodoRowView(
    key: _keys.putIfAbsent(r.id, GlobalKey.new),
    row: r,
    host: this,
    menu: _menus.putIfAbsent(r.id, MenuController.new),
    laterMenu: _laters.putIfAbsent(r.id, MenuController.new),
    large: large,
    selected: _selected == r.id,
    detail: _detail == r.id,
    editing: _editing == r.id,
  );

  List<Widget> _sections(BuildContext context) {
    final s = rows.sections;
    final list = rows.list!;
    final added = s[TodoSection.added]!;
    final today = s[TodoSection.today]!;
    final next = s[TodoSection.next]!;
    final empty = rows.all.isEmpty;
    return [
      if (added.isNotEmpty) ...[
        const TodoHeading('Just added'),
        for (final r in added) _row(r),
      ],
      if (empty)
        const TodoEmptyLine()
      else ...[
        const TodoHeading('Today'),
        for (final r in today) _row(r, large: true),
        ..._todayEnd(list.picksDone.isNotEmpty, today, next),
        if (next.isNotEmpty) ...[
          const TodoHeading('Next'),
          for (final r in next) _row(r),
        ],
        const SizedBox(height: 10),
        for (final (sec, name) in [
          (TodoSection.waiting, 'Waiting'),
          (TodoSection.later, 'Later and Someday'),
          (TodoSection.done, 'Done'),
        ])
          if (s[sec]!.isNotEmpty) _fold(sec, name, s[sec]!),
      ],
    ];
  }

  /// What follows Today's rows: free slots, or a line and a pick.
  List<Widget> _todayEnd(
    bool doneToday,
    List<TodoRow> today,
    List<TodoRow> next,
  ) {
    final open = today.where((r) => r.mark == null && !r.entry.done).length;
    final canPick = next.any((r) => r.mark == null);
    if (today.isEmpty && !doneToday) {
      return [
        TodayPickLine(
          words: 'Nothing picked for today.',
          label: 'Pick three',
          onPick: canPick ? () => pick(3) : null,
        ),
      ];
    }
    if (open == 0) {
      final done = today
          .where((r) => r.entry.done || r.mark == TodoMark.ticked)
          .length;
      return [
        TodayPickLine(
          words: picksDoneWords(max(done, rows.list?.picksDone.length ?? 0)),
          label: 'Pick one more',
          onPick: canPick ? () => pick(1) : null,
        ),
      ];
    }
    return [for (var i = today.length; i < 3; i++) const TodoFreeSlot()];
  }

  Widget _fold(TodoSection sec, String name, List<TodoRow> of) {
    final open = todoFoldsOpen.contains(sec);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        TodoFoldHeading(
          name,
          open: open,
          onTap: () => setState(() {
            if (!todoFoldsOpen.remove(sec)) todoFoldsOpen.add(sec);
          }),
        ),
        Disclosure(
          open: open,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [for (final r in of) _row(r)],
          ),
        ),
      ],
    );
  }
}
