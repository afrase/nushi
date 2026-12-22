import 'package:flutter/foundation.dart';
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/run_state.dart';

// Where the To do page's rows stand while it shows: each listing places
// the items again by their groups, but a row the user changed on this
// visit stays where it was, in its new state with an Undo, and what he
// added on this visit stays under Just added, until he leaves the page.

/// The item the To do page shows as it next lists, selected with its
/// detail open (a click on it on Today's card); null for none.
final ValueNotifier<TodoEntry?> todoToShow = runValue(null);

/// The page's sections, top to bottom.
enum TodoSection { added, next, waiting, later, done }

/// What the user did to a row on this visit, which it shows in place.
enum TodoMark { ticked, unticked, someday, removed }

/// A To do item's notes while their box is open: the draft's key, the
/// note's version the save names (as listed when the box opened, then
/// as last refused), and, once a save was refused because they changed
/// meanwhile, the notes as they are now.
class TodoNotes {
  new({required this.draft, required this.version});

  String draft;
  String version;
  String? theirs;
}

/// A row of the page: an item as last listed, and what was done to it here.
class TodoRow {
  new(this.id, this.entry);

  /// Its own, for the page's selection, keys and focus.
  final int id;

  /// The item as last listed; as it was before, once it's gone.
  TodoEntry entry;

  /// What the user did to it here; null for nothing.
  TodoMark? mark;

  /// When it was ticked here, for "Done 09:31".
  DateTime? at;

  /// The change's id for its Undo; empty while the change is on its way.
  String undo = '';

  /// Its text once an edit made here is answered: how the next listing
  /// finds it.
  String? edited;

  /// The title typed in an edit not saved yet, or refused: what the next
  /// Edit title starts from. Null once saved or cancelled.
  String? typed;

  /// Whether the user added it on this visit.
  bool added = false;

  /// Its notes' box, while open: the row stays while it is, in its place
  /// as it was, even once the item is gone from the list ([gone]).
  TodoNotes? notes;

  /// Whether the last listing no longer holds it.
  bool gone = false;

  /// Whether a tick can reach it: not once removed or moved to Someday
  /// here (the tick box and Space alike).
  bool get canTick => mark != TodoMark.removed && mark != TodoMark.someday;

  String get _text => edited ?? entry.text;
}

/// The section an item lists in, by its group.
TodoSection sectionOf(TodoEntry e) => switch (e.group) {
  TodoGroup.next => TodoSection.next,
  TodoGroup.waiting => TodoSection.waiting,
  TodoGroup.later => TodoSection.later,
  TodoGroup.done => TodoSection.done,
};

/// The rows the page shows, section by section, placed again from each
/// listing ([take]).
class TodoRows {
  /// The rows of each section, in order.
  final sections = <TodoSection, List<TodoRow>>{
    for (final s in TodoSection.values) s: <TodoRow>[],
  };

  /// The list the rows were last placed from.
  TodoList? list;

  int _ids = 0;

  /// Every row, top to bottom.
  Iterable<TodoRow> get all => [
    for (final s in TodoSection.values) ...sections[s]!,
  ];

  /// The row [id]; null when it's gone.
  TodoRow? byId(int? id) => all.where((r) => r.id == id).firstOrNull;

  /// The section [row] is in.
  TodoSection? sectionOfRow(TodoRow row) {
    for (final MapEntry(:key, :value) in sections.entries) {
      if (value.contains(row)) return key;
    }
    return null;
  }

  /// Places [now]'s items. A row marked here keeps its section and place,
  /// showing the item it became (or as it was, once gone); what was added
  /// here stays under Just added, the newest first; the rest go to their
  /// groups in the list's order. A row whose notes' box is open stays
  /// where it was once its item is gone. [added] is the line of an item
  /// just added, which joins Just added.
  void take(TodoList now, {int? added}) {
    list = now;
    final old = all.toList();
    final found = _match(old, now.entries);
    final byEntry = {
      for (final MapEntry(:key, :value) in found.entries) value: key,
    };
    final placed = <TodoSection, List<TodoRow>>{
      for (final s in TodoSection.values) s: <TodoRow>[],
    };
    for (final e in now.entries) {
      final row = (byEntry[e] ?? TodoRow(_ids++, e))
        ..entry = e
        ..edited = null;
      if (added != null && e.index == added && !row.added) {
        row.added = true;
        placed[TodoSection.added]!.insert(0, row);
        continue;
      }
      if (row.mark != null && found.containsKey(row)) continue;
      if (row.added) continue;
      placed[sectionOf(e)]!.add(row);
    }
    // What was added here, in the order it was shown: still listed, or
    // marked (a removal shows in place), or with its box open.
    final addedRows = [
      for (final r in sections[TodoSection.added]!)
        if (found.containsKey(r) || _stays(r)) r,
    ];
    placed[TodoSection.added]!.addAll(addedRows);
    // Marked rows where they were, found or gone; and gone ones whose
    // box is open.
    for (final s in TodoSection.values) {
      if (s == TodoSection.added) continue;
      final was = sections[s]!;
      for (final (at, r) in was.indexed) {
        if (r.mark == null && (r.notes == null || found.containsKey(r))) {
          continue;
        }
        final into = placed[s]!;
        into.insert(at.clamp(0, into.length), r);
      }
    }
    for (final s in TodoSection.values) {
      sections[s]!
        ..clear()
        ..addAll(placed[s]!);
    }
    final listed = Set<TodoEntry>.identity()..addAll(now.entries);
    for (final r in all) {
      r.gone = !listed.contains(r.entry);
    }
  }

  /// Whether [r] stays though the listing doesn't hold it: marked here,
  /// or its notes' box open.
  static bool _stays(TodoRow r) => r.mark != null || r.notes != null;

  /// Which item each of [rows] is now: first the same line at the same
  /// index, then the same line, then the same note, then the same text,
  /// an edit's first and then the one before it (the edit was refused),
  /// the nearest to where it was; last, an edited row's line, as the
  /// daemon tidies a title it writes.
  Map<TodoRow, TodoEntry> _match(List<TodoRow> rows, List<TodoEntry> now) {
    final found = <TodoRow, TodoEntry>{};
    final taken = <TodoEntry>{};
    void pass(bool Function(TodoRow r, TodoEntry e) same) {
      for (final r in rows) {
        if (found.containsKey(r)) continue;
        TodoEntry? best;
        for (final e in now) {
          if (taken.contains(e) || !same(r, e)) continue;
          final d = (e.index - r.entry.index).abs();
          if (best == null || d < (best.index - r.entry.index).abs()) best = e;
        }
        if (best != null) {
          found[r] = best;
          taken.add(best);
        }
      }
    }

    pass(
      (r, e) =>
          r.edited == null &&
          e.line == r.entry.line &&
          e.index == r.entry.index,
    );
    pass((r, e) => r.edited == null && e.line == r.entry.line);
    pass((r, e) => r.entry.note.isNotEmpty && e.note == r.entry.note);
    pass((r, e) => e.text == r._text);
    pass((r, e) => e.text == r.entry.text);
    pass((r, e) => r.edited != null && e.index == r.entry.index);
    return found;
  }
}
