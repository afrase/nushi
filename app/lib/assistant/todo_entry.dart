import 'package:flutter/foundation.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;

// The assistant's To do list as the daemon lists it (ListTodo, API 176):
// only the daemon reads TODO.md, so these hold what it answered and never
// parse a line.

/// The groups of the To do page, as the daemon names them.
enum TodoGroup {
  next,
  waiting,
  later,
  done;

  /// [name] as the daemon sends it; [next] for one this app doesn't know
  /// (an older daemon's `today`).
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
  String get doneOn => e.doneOn;

  /// Where it came from, as its `from` key has it ("me 2026-10-12").
  String get from => e.from;
  String get waiting => e.waiting;
  String get note => e.note;
  String get project => e.project;
  bool get someday => e.someday;
  bool get overdue => e.overdue;

  /// The project chat it came from, and that chat's title.
  String get fromChat => e.fromChat;
  String get fromTitle => e.fromTitle;

  /// Its note's first line of prose, for its row; empty for none.
  String get summary => e.summary;

  /// Its notes (its note's body, the user's Markdown) and the chat's
  /// text its note quotes, read only; empty for none and for a done item.
  String get body => e.body;
  String get quote => e.quote;

  /// Its note file's version as read, which a save of its notes names.
  String get bodyVersion => e.bodyVersion;

  /// Its note is too long to show or edit here: [body] and [quote] are
  /// left out.
  bool get bodyLong => e.bodyLong;

  @override
  bool operator ==(Object other) => other is TodoEntry && other.e == e;

  @override
  int get hashCode => e.hashCode;
}

/// The list as the daemon answered it: its version (a change names it),
/// its day (YYYY-MM-DD, starting at 04:00), every item in the page's
/// order, and why it can't be read now ([problem]:
/// the assistant's home is moving).
@immutable
final class TodoList {
  new(this.r) : entries = [for (final e in r.entries) TodoEntry(e)];

  final pb.ListTodoResponse r;
  final List<TodoEntry> entries;

  String get version => r.version;
  String get day => r.day;
  String get problem => r.problem;

  @override
  bool operator ==(Object other) => other is TodoList && other.r == r;

  @override
  int get hashCode => r.hashCode;
}
