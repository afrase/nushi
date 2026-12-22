import 'package:connectrpc/connect.dart';
import 'package:nushi/assistant/todo_words.dart'
    show notesOutsideWords, validNote;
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

  /// The side chats open, by id, to the chat they're beside, and each
  /// chat's items (`FakeDaemon`'s).
  Map<String, String> get sides;
  Map<String, List<Item>> get chatItems;

  /// Each OpenTodoFocus asked for; the focus chats it opened, by id, to
  /// their item's note and their title; and whether the next one is
  /// picked up from its notes (an archived one couldn't come back).
  final todoFocusAsks = <OpenTodoFocusRequest>[];
  final focusNotes = <String, String>{};
  final focusTitles = <String, String>{};
  bool focusPicked = false;

  /// The list's items, in the page's order, and its day.
  List<TodoEntry> todoEntries = [];
  String todoDay = todoFixtureDay;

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
    problem: todoProblem,
  );

  /// The fake's answer to one of the list's calls, else null.
  Object? answerTodo(Object input) => switch (input) {
    _ when api < todoApi => null,
    ListTodoRequest() => _listTodo(),
    final AddTodoRequest r => _add(r),
    final ChangeTodoRequest r => _change(r),
    final OpenTodoFocusRequest r => _focus(r),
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
    }
    final e = todoEntries
        .where((e) => e.index == r.index && e.line == r.line)
        .firstOrNull;
    if (e == null) {
      return ChangeTodoResponse(list: todoList(), changed: true);
    }
    if (r.op == 'body') return _body(e, r);
    final id = _remember();
    final why = _apply(e, r.op, r.value);
    if (why.isNotEmpty) {
      _before.remove(id);
      return refuse(why);
    }
    _line(e);
    _wrote();
    return ChangeTodoResponse(list: todoList(), undo: id);
  }

  /// ChangeTodo's body op on [e], roughly as the daemon does it: refused
  /// when done, outside todo/, or when its note changed since the
  /// version named; else its notes, its note made when missing. Not kept
  /// for Undo.
  ChangeTodoResponse _body(TodoEntry e, ChangeTodoRequest r) {
    ChangeTodoResponse refuse(String why) =>
        ChangeTodoResponse(list: todoList(), refused: why);
    if (e.done) return refuse("It's done already.");
    if (e.note.isNotEmpty && !validNote(e.note)) {
      return refuse(notesOutsideWords);
    }
    if (r.bodyVersion != e.bodyVersion) {
      return refuse('These notes changed since you opened them.');
    }
    if (e.note.isEmpty) {
      if (r.value.isEmpty) return ChangeTodoResponse(list: todoList());
      e.note = 'todo/$todoDay-item-${e.index}.md';
    }
    setTodoBody(e, r.value);
    return ChangeTodoResponse(list: todoList());
  }

  /// Writes [body] as [e]'s notes, as the agent or a save does: a new
  /// version, its summary its first line; `todo_changed` sent.
  void setTodoBody(TodoEntry e, String body) {
    e
      ..body = body
      ..summary = body.split('\n').first
      ..bodyVersion = 'sha256:${e.note}-${++_bodies}';
    _wrote();
  }

  int _bodies = 0;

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
          ..group = 'next';
      case 'edit':
        if (value.trim().isEmpty) return 'Write what the item is.';
        // On one line, as the daemon writes it.
        e.text = value.trim().replaceAll(RegExp(r'\s+'), ' ');
      case 'due':
        e
          ..due = value
          ..overdue = value.isNotEmpty && value.compareTo(todoDay) < 0;
      case 'someday':
        if (e.someday) return "It's in Someday already.";
        e
          ..someday = true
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
      case 'remove':
        todoEntries.remove(e);
    }
    return '';
  }

  /// OpenTodoFocus as the daemon answers it, roughly: the item's note
  /// made when missing, its focus chat open already, else a new one
  /// beside the assistant's chat (refused while another side chat is
  /// there). Nothing is sent to it.
  OpenTodoFocusResponse _focus(OpenTodoFocusRequest r) {
    todoFocusAsks.add(r);
    var note = r.note;
    TodoEntry? e;
    if (r.line.isNotEmpty) {
      e = todoEntries
          .where((x) => x.index == r.index && x.line == r.line)
          .firstOrNull;
      if (e == null) {
        return OpenTodoFocusResponse(changed: true, list: todoList());
      }
      if (e.note.isEmpty) {
        e.note = 'todo/$todoDay-item-${e.index}.md';
        _wrote();
      }
      note = e.note;
    } else {
      e = todoEntries.where((x) => x.note == note).firstOrNull;
    }
    for (final MapEntry(:key, :value) in focusNotes.entries) {
      if (value == note && sides.containsKey(key)) {
        return OpenTodoFocusResponse(chatId: key, list: todoList());
      }
    }
    if (sides.values.contains('assistant')) {
      throw ConnectException(
        Code.failedPrecondition,
        'Another side chat is open. Close it first.',
      );
    }
    final id = 'focus${focusNotes.length + 1}';
    sides[id] = 'assistant';
    focusNotes[id] = note;
    focusTitles[id] = 'To do: ${e?.text ?? ''}';
    return OpenTodoFocusResponse(
      chatId: id,
      picked: focusPicked,
      list: todoList(),
    );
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
