import 'package:flutter/foundation.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;

// The assistant's To do list as the daemon lists it (ListTodo, API 173):
// only the daemon reads TODO.md, so these hold what it answered and never
// parse a line.

/// The groups of the To do page, as the daemon names them.
enum TodoGroup {
  today,
  next,
  waiting,
  later,
  done;

  /// [name] as the daemon sends it; [next] for one this app doesn't know.
  static TodoGroup of(String name) => values.asNameMap()[name] ?? next;
}

/// One item of the list (the daemon's `TodoEntry`), with its line as
/// listed: a change names both.
@immutable
final class TodoEntry {
  const new(this.e);

  final pb.TodoEntry e;

  /// Its line in TODO.md, from 0, and the line as written.
  int get index => e.index;
  String get line => e.line;

  String get text => e.text;
  bool get done => e.done;
  TodoGroup get group => TodoGroup.of(e.group);

  /// Dates, YYYY-MM-DD; empty for none.
  String get due => e.due;
  String get today => e.today;
  String get snooze => e.snooze;
  String get doneOn => e.doneOn;
  String get resultOn => e.resultOn;

  /// Where it came from, as its `from` key has it ("me 2026-10-12").
  String get from => e.from;
  String get step => e.step;
  String get waiting => e.waiting;
  String get note => e.note;
  String get project => e.project;
  bool get someday => e.someday;
  bool get overdue => e.overdue;

  /// Its note's newest Result line's text; empty for none.
  String get result => e.result;

  /// The project chat it came from, and that chat's title.
  String get fromChat => e.fromChat;
  String get fromTitle => e.fromTitle;

  /// Another chat added it (todo_add): its words are that chat's, so its
  /// Do it never starts the assistant's focus chat on them.
  /// ("chat <day>" alone is the assistant's own chat).
  bool get byAChat => e.fromChat.isNotEmpty || e.from.startsWith('chat "');

  @override
  bool operator ==(Object other) => other is TodoEntry && other.e == e;

  @override
  int get hashCode => e.hashCode;
}

/// The day's stale question (the daemon's `TodoQuestion`): the item it
/// asks of, by its index and line, and the question in words.
@immutable
final class TodoAsk {
  const new(this.q);

  final pb.TodoQuestion q;

  int get index => q.index;
  String get line => q.line;
  String get text => q.text;
  String get words => q.words;

  @override
  bool operator ==(Object other) => other is TodoAsk && other.q == q;

  @override
  int get hashCode => q.hashCode;
}

/// The list as the daemon answered it: its version (a change names it),
/// its day (YYYY-MM-DD, starting at 04:00), every item in the page's
/// order, the day's question, and why it can't be read now ([problem]:
/// the assistant's home is moving).
@immutable
final class TodoList {
  new(this.r) : entries = [for (final e in r.entries) TodoEntry(e)];

  final pb.ListTodoResponse r;
  final List<TodoEntry> entries;

  String get version => r.version;
  String get day => r.day;
  String get problem => r.problem;
  TodoAsk? get question => r.hasQuestion() ? TodoAsk(r.question) : null;

  /// Today's picks still open, in pick order.
  List<TodoEntry> get picks => [
    for (final e in entries)
      if (e.group == TodoGroup.today) e,
  ];

  /// The day's picks already done.
  List<TodoEntry> get picksDone => [
    for (final e in entries)
      if (e.done && e.today == day) e,
  ];

  @override
  bool operator ==(Object other) => other is TodoList && other.r == r;

  @override
  int get hashCode => r.hashCode;
}
