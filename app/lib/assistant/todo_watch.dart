import 'package:connectrpc/connect.dart' as connect;
import 'package:flutter/foundation.dart';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/daemon/daemon.dart';

/// The assistant's To do list as the daemon last listed it, kept current
/// while the assistant is on, on the Mac, from a daemon with [todoApi]
/// ([DaemonTodo.showsTodo]): the daemon holds one ([Daemon.todo]), so the
/// To do page, Today's card and the sidebar's count share it. It lists as
/// the assistant comes on and as each events subscription starts
/// ([sync]), and again on every `todo_changed` ([changed]); one listing
/// at a time, a change during one listing once more after it. Writes go
/// through it and take the list they answer.
class TodoWatch extends ChangeNotifier {
  new(this.daemon);

  final Daemon daemon;

  /// The list; null until the first answer, and while there's none to
  /// show (the assistant off, the phone, an older daemon).
  TodoList? list;

  /// Why the last listing failed; empty once one goes.
  String error = '';

  /// Whether [list] is the answer of a write made here (an add, a
  /// change), not a listing: the page applies those at once, and a
  /// listing another's change caused once the pointer is off its rows.
  bool byWrite = false;

  /// The listings going: one, then once more for a change during it.
  Future<void>? _listing;
  bool _again = false;

  /// Counts the writes answered, so a listing asked before one doesn't
  /// put back the list it changed.
  int _writes = 0;

  bool _disposed = false;

  /// Whether the list shows now.
  bool get here => daemon.showsTodo && (daemon.assistant.value?.on ?? false);

  /// Whether the first listing is still on its way.
  bool get loading => here && list == null && error.isEmpty;

  /// Lists the list while it shows, or lets it go while it doesn't.
  void sync() {
    if (!here) return _drop();
    _fetch();
  }

  /// The list changed (`todo_changed`): it's listed again.
  void changed() {
    if (here) _fetch();
  }

  /// Lists it again now (Try again); ends once the listing has.
  Future<void> refresh() {
    _fetch();
    return _listing ?? Future.value();
  }

  /// Adds [text] (AddTodo).
  Future<TodoAdded> add(String text) async {
    final a = await daemon.addTodo(text);
    _took(a.list);
    return a;
  }

  /// Changes [e] by [op] (ChangeTodo), as it was listed in [from] (the
  /// list its row shows, [list] when null).
  Future<TodoChanged> change(
    TodoEntry e,
    String op, {
    String value = '',
    TodoList? from,
  }) => _change(
    op: op,
    version: (from ?? list)?.version ?? '',
    index: e.index,
    line: e.line,
    value: value,
  );

  /// Answers the day's question [q] by [op] (keep, someday, remove,
  /// not_now).
  Future<TodoChanged> answer(TodoAsk q, String op) => _change(
    op: op,
    version: list?.version ?? '',
    index: q.index,
    line: q.line,
    question: true,
  );

  /// Gives [e] (as listed in [from], [list] when null), or the item of
  /// [note], its focus chat (OpenTodoFocus); [doIt] starts it on it.
  Future<TodoFocused> focus({
    TodoEntry? e,
    String note = '',
    bool doIt = false,
    TodoList? from,
  }) async {
    final f = await daemon.openTodoFocus(
      version: e == null ? '' : (from ?? list)?.version ?? '',
      index: e?.index ?? 0,
      line: e?.line ?? '',
      note: e == null ? note : '',
      doIt: doIt,
    );
    _took(f.list);
    return f;
  }

  /// Picks [n] more of the day's three by Nushi's rule.
  Future<TodoChanged> pick(int n) => _change(op: 'pick', value: '$n');

  /// Undoes the change [id] (an add's or a change's).
  Future<TodoChanged> undo(String id) => _change(op: 'undo', value: id);

  Future<TodoChanged> _change({
    required String op,
    String version = '',
    int index = 0,
    String line = '',
    String value = '',
    bool question = false,
  }) async {
    final c = await daemon.changeTodo(
      op: op,
      version: version,
      index: index,
      line: line,
      value: value,
      question: question,
    );
    _took(c.list);
    return c;
  }

  /// Takes [now], a write's answer.
  void _took(TodoList now) {
    if (_disposed) return;
    _writes++;
    error = '';
    list = now;
    byWrite = true;
    notifyListeners();
  }

  void _fetch() {
    if (_listing != null) {
      _again = true;
      return;
    }
    _listing = _lists().whenComplete(() => _listing = null);
  }

  Future<void> _lists() async {
    do {
      _again = false;
      await _list();
    } while (_again && !_disposed && here);
  }

  Future<void> _list() async {
    final writes = _writes;
    try {
      final now = await daemon.listTodo();
      // A write answered meanwhile has the newer list; and one gone off.
      if (_disposed || !here || writes != _writes) return;
      error = '';
      byWrite = false;
      if (now == list) return;
      list = now;
    } on connect.ConnectException catch (e) {
      if (_disposed || !here) return;
      error = e.message;
    }
    notifyListeners();
  }

  /// Nothing to show: the assistant went off, or there's no list here.
  void _drop() {
    if (list == null && error.isEmpty) return;
    list = null;
    error = '';
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
