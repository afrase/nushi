import 'package:connectrpc/connect.dart';
import 'package:nushi/daemon/daemon.dart' show todoApi;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The day of the fake's list: `fixtureNow`'s (a Thursday).
const todoFixtureDay = '2026-10-29';

/// The assistant's To do list in `FakeDaemon` (API 173): what ListTodo,
/// AddTodo and ChangeTodo answer, held in memory as the daemon's answer
/// is (the fake reads no TODO.md: each op changes the entries' fields as
/// the daemon would, roughly), the calls asked, and `todo_changed`. Empty
/// unless a test fills it ([todoEntries], or `withTodo` in
/// `todo_fixture.dart`).
mixin FakeTodo {
  /// Sends [e] to whoever is subscribed, as the daemon does.
  void send(EventsResponse e);

  /// The daemon's API, as Ping answers it.
  int get api;

  /// The list's items, in the page's order, and its day.
  List<TodoEntry> todoEntries = [];
  String todoDay = todoFixtureDay;

  /// The day's stale question; null for none.
  TodoQuestion? todoQuestion;

  /// Why the list can't be read (the home is moving); empty when it reads.
  String todoProblem = '';

  /// When set, ListTodo fails with it (once each time it's set).
  ConnectException? todoFails;

  /// Each AddTodo and ChangeTodo asked for, and how many ListTodo.
  final todoAdds = <AddTodoRequest>[];
  final todoChanges = <ChangeTodoRequest>[];
  int todoLists = 0;

  /// The list's version: changes with every write.
  int _version = 1;

  /// How many changes were made, for their ids.
  int _changes = 0;

  /// Each change's list before it, by its id, for Undo.
  final _before = <String, List<TodoEntry>>{};

  /// Tells the subscribed app the list changed.
  void sendTodoChanged() => send(EventsResponse(todoChanged: true));

  /// The list as ListTodo answers it.
  ListTodoResponse todoList() => ListTodoResponse(
    version: 'sha256:$_version',
    day: todoDay,
    entries: [for (final e in todoEntries) e.deepCopy()],
    question: todoQuestion,
    problem: todoProblem,
  );

  /// The fake's answer to one of the list's calls, else null.
  Object? answerTodo(Object input) => switch (input) {
    _ when api < todoApi => null,
    ListTodoRequest() => _listTodo(),
    final AddTodoRequest r => _add(r),
    final ChangeTodoRequest r => _change(r),
    _ => null,
  };

  ListTodoResponse _listTodo() {
    todoLists++;
    if (todoFails case final e?) {
      todoFails = null;
      throw e;
    }
    return todoList();
  }

  AddTodoResponse _add(AddTodoRequest r) {
    todoAdds.add(r);
    final text = r.text.trim();
    if (text.isEmpty) {
      throw ConnectException(Code.invalidArgument, 'Write what the item is.');
    }
    final same = todoEntries
        .where((e) => !e.done && _same(e.text, text))
        .firstOrNull;
    if (same != null) {
      return AddTodoResponse(
        list: todoList(),
        index: same.index,
        duplicate: true,
      );
    }
    final id = _remember();
    final index = todoEntries.fold(0, (m, e) => e.index > m ? e.index : m) + 1;
    final e = TodoEntry(
      index: index,
      text: text,
      group: 'next',
      from: 'me $todoDay',
    );
    _line(e);
    todoEntries.add(e);
    _wrote();
    return AddTodoResponse(list: todoList(), index: index, undo: id);
  }

  ChangeTodoResponse _change(ChangeTodoRequest r) {
    todoChanges.add(r);
    ChangeTodoResponse refuse(String why) =>
        ChangeTodoResponse(list: todoList(), refused: why);
    switch (r.op) {
      case 'undo':
        final before = _before.remove(r.value);
        if (before == null) {
          return ChangeTodoResponse(list: todoList(), changed: true);
        }
        todoEntries = before;
        _wrote();
        return ChangeTodoResponse(list: todoList());
      case 'not_now':
        if (r.question) todoQuestion = null;
        return ChangeTodoResponse(list: todoList());
      case 'pick':
        final want = int.tryParse(r.value) ?? 3;
        final free = todoEntries.where((e) => e.group == 'next').take(want);
        if (free.isEmpty) return refuse('Nothing else to pick.');
        final id = _remember();
        for (final e in free.toList()) {
          e
            ..group = 'today'
            ..today = todoDay;
        }
        _wrote();
        return ChangeTodoResponse(list: todoList(), undo: id);
    }
    final e = todoEntries
        .where((e) => e.index == r.index && e.line == r.line)
        .firstOrNull;
    if (e == null) {
      return ChangeTodoResponse(list: todoList(), changed: true);
    }
    final id = _remember();
    final why = _apply(e, r.op, r.value);
    if (why.isNotEmpty) {
      _before.remove(id);
      return refuse(why);
    }
    if (r.question) todoQuestion = null;
    _line(e);
    _wrote();
    return ChangeTodoResponse(list: todoList(), undo: id);
  }

  /// [op] with [value] on [e]; a refusal in words, or ''.
  String _apply(TodoEntry e, String op, String value) {
    switch (op) {
      case 'tick':
        if (e.done) return "It's done already.";
        todoEntries.remove(e);
        e
          ..done = true
          ..doneOn = todoDay
          ..group = 'done';
        final at = todoEntries.indexWhere((x) => x.group == 'done');
        todoEntries.insert(at < 0 ? todoEntries.length : at, e);
      case 'untick':
        if (!e.done) return "It's open already.";
        e
          ..done = false
          ..doneOn = ''
          ..group = e.today == todoDay ? 'today' : 'next';
      case 'edit':
        if (value.trim().isEmpty) return 'Write what the item is.';
        e.text = value.trim();
      case 'due':
        e
          ..due = value
          ..overdue = value.isNotEmpty && value.compareTo(todoDay) < 0;
      case 'snooze':
        if (value.compareTo(todoDay) <= 0) {
          return 'Snooze it to a day after today.';
        }
        e
          ..snooze = value
          ..today = ''
          ..group = 'later';
      case 'someday':
        if (e.someday) return "It's in Someday already.";
        e
          ..someday = true
          ..snooze = ''
          ..today = ''
          ..group = 'later';
      case 'unsomeday':
        if (!e.someday) return "It's not in Someday.";
        e
          ..someday = false
          ..group = 'next';
      case 'waiting':
        e
          ..waiting = value
          ..group = value.isEmpty ? 'next' : 'waiting';
      case 'today':
        final open = todoEntries.where((x) => x.group == 'today').length;
        if (open >= 3) return 'Today holds three. Take one off first.';
        e
          ..today = todoDay
          ..group = 'today';
      case 'not_today':
        e
          ..today = ''
          ..group = e.waiting.isEmpty ? 'next' : 'waiting';
      case 'keep':
        e.asked = todoDay;
      case 'remove':
        todoEntries.remove(e);
    }
    return '';
  }

  /// Keeps the list as it is now under a new change's id.
  String _remember() {
    final id = 'change-${++_changes}';
    _before[id] = [for (final e in todoEntries) e.deepCopy()];
    return id;
  }

  void _wrote() {
    _version++;
    sendTodoChanged();
  }

  /// [e]'s line, made from its text: the fake writes no keys.
  static void _line(TodoEntry e) =>
      e.line = '- [${e.done ? 'x' : ' '}] ${e.text}';

  static bool _same(String a, String b) =>
      a.toLowerCase().replaceAll(' ', '') ==
      b.toLowerCase().replaceAll(' ', '');
}
