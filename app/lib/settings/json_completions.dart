import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:nushi/completion/completion_controller.dart';
import 'package:nushi/gen/settings_list.dart';
import 'package:nushi/settings/json_spot.dart';
import 'package:nushi/settings/json_tokens.dart';
import 'package:nushi/settings/setting_choices.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:sumi/sumi.dart';

/// settings.json's completion list, as VS Code's suggest widget decides
/// when it shows (autocomplete-facts §1, §4): it opens as `"` or `:` is
/// typed, or a letter at a word's end, where there is something to
/// offer, and on ⌃Space (⌘I too on a Mac), where it says "No
/// suggestions" if there is nothing; never in a comment or a read-only
/// text. Typing filters it; it closes when the caret leaves the token it
/// opened on, when an automatic list has nothing left, and on Esc, which
/// it takes only while it shows. ↑ ↓ move (round), Page Up and Page Down
/// by a page, ⏎ or ⇥ pick. A pick is one undo step; after one that
/// leaves a default selected, ⇥ goes to the end of what it inserted and
/// Esc ends that, as VS Code's snippet mode. The view's keys reach it
/// through [wants] (sumi's `passThrough`) and [onKey].
class JsonCompletions extends CompletionController<SettingChoice> {
  new(this.controller, {this.list = settingsList}) {
    controller.updates.addListener(_updated);
  }

  final CodeTextController controller;
  final List<SettingInfo> list;

  @override
  ValueListenable<Rect?> get caretRect => controller.caretRect;

  @override
  Rect? globalRectOfCaret() => controller.globalRectOfCaret();

  @override
  bool get enabled => !controller.readOnly && !controller.isComposing;

  bool _manual = false;
  int _anchor = 0;
  bool _inString = false;
  ({int start, int end, int last})? _snippet;
  bool _ours = false;
  final _reader = JsonReader();

  /// The object's other keys as last read whole, for the token at
  /// `start`: kept while edits stay inside that token's line after it.
  ({int start, Set<String> keys})? _known;

  @override
  bool get inSnippet => _snippet != null;

  @override
  void leaveSnippet({required bool advance}) {
    final s = _snippet;
    _snippet = null;
    if (advance && s != null) {
      controller.selection = CodeSelection.caret(s.last);
    }
  }

  /// The document, read a piece at a time: never joined whole.
  JsonText get _source {
    final doc = controller.document;
    return JsonText(
      length: doc.length,
      slice: doc.slice,
      lineStart: (at) => doc.lineStart(doc.lineAt(at)),
    );
  }

  JsonSpot _spotNow() =>
      _reader.spotAt(_source, controller.selection.primary.head);

  /// The rows for [spot]. At a key the object's other keys take rows out,
  /// so they are read (the whole object, once per token) only when there
  /// are rows to take out.
  List<RankedChoice> _rows(JsonSpot spot) {
    final rows = rankChoices(settingChoices(spot, list), spot.typed);
    if (spot.place != JsonPlace.key || !spot.top || rows.isEmpty) return rows;
    var known = _known;
    if (known == null || known.start != spot.start) {
      final head = controller.selection.primary.head;
      final whole = _reader.spotAt(_source, head, keys: true);
      known = _known = (start: spot.start, keys: whole.keys);
    }
    return rankChoices(
      settingChoices(spot.withKeys(known.keys), list),
      spot.typed,
    );
  }

  @override
  void openHere() => _start(manual: true);

  void _start({required bool manual, JsonSpot? at}) {
    if (!enabled) return;
    final spot = at ?? _spotNow();
    if (spot.inComment) return;
    if (spot.place == JsonPlace.none && !manual) return;
    final rows = _rows(spot);
    if (rows.isEmpty && !manual) return;
    _manual = manual;
    _anchor = spot.start;
    _inString = spot.inString;
    present(rows, restart: true);
  }

  void _updated() {
    final u = controller.updates.value;
    if (u == null) return;
    if (u.docChanged) _forget(u);
    if (_ours) return;
    // A fold-only update (a scan landing) moves nothing the list follows.
    if (!u.docChanged && !u.selectionChanged) return;
    _followSnippet(u);
    if (!isOpen && !u.docChanged) return;
    if (isOpen) _refilter(u);
    if (!isOpen && u.docChanged) {
      final typed = _typed(u);
      final spot = typed == null ? null : _triggers(typed);
      if (spot != null) _start(manual: false, at: spot);
    }
  }

  /// Drops what [u]'s changes made stale: the reader's kept reading past
  /// them, and the other keys unless the change stayed inside their
  /// token's line, after its start.
  void _forget(CodeUpdate u) {
    final doc = u.before.doc;
    final known = _known;
    for (final c in u.changes.changes) {
      _reader.edited(c.from);
      if (known != null &&
          (c.from <= known.start ||
              c.insert.contains('\n') ||
              doc.lineAt(c.to) != doc.lineAt(known.start))) {
        _known = null;
      }
    }
  }

  /// The list as the caret now is: closed once it left the token the list
  /// opened on (the caret before it or its opening quote, on another
  /// line, a selection, or a change from disk, undo or redo), else
  /// filtered again.
  void _refilter(CodeUpdate u) {
    final sel = controller.selection.primary;
    final away =
        u.event == EditEvent.undo ||
        u.event == EditEvent.redo ||
        u.event == EditEvent.external ||
        !sel.isEmpty;
    final spot = away ? null : _spotNow();
    if (spot == null ||
        spot.start != _anchor ||
        (_inString && !spot.inString) ||
        sel.head < _anchor ||
        (spot.place == JsonPlace.none && !_manual) ||
        controller.document.lineAt(_anchor) !=
            controller.document.lineAt(sel.head)) {
      close();
      return;
    }
    final rows = _rows(spot);
    if (rows.isEmpty && !_manual) {
      close();
      return;
    }
    present(rows);
  }

  /// The one character [u] typed, the caret after it; null for anything
  /// else (a paste, a deletion, an input method's commit, a move).
  String? _typed(CodeUpdate u) {
    if (u.event != EditEvent.type) return null;
    final changes = u.changes.changes;
    if (changes.length != 1 || changes.first.insert.length != 1) return null;
    final c = changes.first;
    final head = controller.selection.primary.head;
    final at = u.changes.mapPos(c.from);
    return head == at + 1 ? c.insert : null;
  }

  /// Where typing [ch] opens the list, null where it doesn't: `"` or `:`
  /// (JSON's trigger characters), or a letter at the end of a word that
  /// isn't a number (quick suggestions, on in JSON's strings too), never
  /// in a comment. The word is looked at on the caret's line alone.
  JsonSpot? _triggers(String ch) {
    if (ch != '"' && ch != ':') {
      if (!_wordChar(ch.codeUnitAt(0))) return null;
      final doc = controller.document;
      final head = controller.selection.primary.head;
      final line = doc.lineAt(head);
      final text = doc.lineText(line);
      final at = head - doc.lineStart(line);
      if (at < text.length && _wordChar(text.codeUnitAt(at))) return null;
      var from = at;
      while (from > 0 && _wordChar(text.codeUnitAt(from - 1))) {
        from--;
      }
      if (RegExp(r'^\d+$').hasMatch(text.substring(from, at))) return null;
    }
    final spot = _spotNow();
    return spot.inComment || spot.place == JsonPlace.none ? null : spot;
  }

  static bool _wordChar(int c) =>
      (c >= 0x30 && c <= 0x39) ||
      (c >= 0x41 && c <= 0x5a) ||
      (c >= 0x61 && c <= 0x7a) ||
      c == 0x5f ||
      c == 0x24 ||
      c > 0x7f;

  /// Picks the row at [index] (the picked one without): its text in place
  /// of the token at the caret, as one undo step; an enum's key opens the
  /// list again at its value.
  @override
  void accept([int? index]) {
    if (!isOpen || shown.isEmpty) return;
    final choice = shown[index ?? picked].choice;
    final spot = _spotNow();
    final doc = controller.document;
    final line = doc.lineText(doc.lineAt(spot.start));
    final indent = RegExp(r'^[ \t]*').firstMatch(line)![0]!;
    final e = settingEdit(choice, spot, indent: indent);
    close();
    _ours = true;
    final ok = controller.replaceRange(
      CodeRange(e.start, e.end),
      e.text,
      select: CodeRange(e.selectStart, e.selectEnd),
    );
    _ours = false;
    _snippet = ok && e.tabOut
        ? (
            start: e.start + e.selectStart,
            end: e.start + e.selectEnd,
            last: e.start + e.text.length,
          )
        : null;
    if (ok && e.reopen) _start(manual: false);
  }

  /// Keeps the snippet's place through edits, and ends it once the
  /// selection leaves what the pick inserted.
  void _followSnippet(CodeUpdate u) {
    var s = _snippet;
    if (s == null) return;
    if (u.event == EditEvent.undo ||
        u.event == EditEvent.redo ||
        u.event == EditEvent.external) {
      _snippet = null;
      return;
    }
    if (u.docChanged) {
      final c = u.changes;
      s = (
        start: c.mapPos(s.start),
        end: c.mapPos(s.end, assoc: Assoc.after),
        last: c.mapPos(s.last, assoc: Assoc.after),
      );
    }
    final r = controller.selection.primary;
    final inside = r.start >= s.start && r.end <= s.last;
    _snippet = inside ? s : null;
  }

  @override
  void dispose() {
    controller.updates.removeListener(_updated);
    super.dispose();
  }
}
