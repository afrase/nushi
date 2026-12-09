import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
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
class JsonCompletions extends ChangeNotifier {
  new(this.controller, {this.list = settingsList}) {
    controller.updates.addListener(_updated);
  }

  final CodeTextController controller;
  final List<SettingInfo> list;

  /// How many rows show before the list scrolls (VS Code's 12).
  static const shownRows = 12;

  bool _open = false;
  bool _manual = false;
  int _anchor = 0;
  bool _inString = false;
  int _session = 0;
  List<RankedChoice> _shown = const [];
  int _picked = 0;
  ({int start, int end, int last})? _snippet;
  bool _ours = false;
  bool _enterHeld = false;
  final _reader = JsonReader();

  /// The object's other keys as last read whole, for the token at
  /// `start`: kept while edits stay inside that token's line after it.
  ({int start, Set<String> keys})? _known;

  /// Whether the list shows: rows, or "No suggestions".
  bool get isOpen => _open;

  /// The rows that match, the best first.
  List<RankedChoice> get shown => _shown;

  /// The row ⏎ picks.
  int get picked => _picked;

  /// Moves on each time the list opens: where it sits is taken afresh.
  int get session => _session;

  /// Whether ⇥ goes to the end of the last pick's text.
  bool get inSnippet => _snippet != null;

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

  /// Opens the list at the caret, as ⌃Space does.
  void openHere() => _start(manual: true);

  /// Closes the list; the text stays as it is.
  void close() {
    if (!_open) return;
    _open = false;
    _shown = const [];
    notifyListeners();
  }

  /// Ends what a pick started: the list and the snippet's ⇥ (the view lost
  /// the focus, or went).
  void end() {
    _snippet = null;
    close();
  }

  void _start({required bool manual, JsonSpot? at}) {
    if (controller.readOnly || controller.isComposing) return;
    final spot = at ?? _spotNow();
    if (spot.inComment) return;
    if (spot.place == JsonPlace.none && !manual) return;
    final rows = _rows(spot);
    if (rows.isEmpty && !manual) return;
    _open = true;
    _manual = manual;
    _anchor = spot.start;
    _inString = spot.inString;
    _session++;
    _shown = rows;
    _picked = 0;
    notifyListeners();
  }

  void _updated() {
    final u = controller.updates.value;
    if (u == null) return;
    if (u.docChanged) _forget(u);
    if (_ours) return;
    // A fold-only update (a scan landing) moves nothing the list follows.
    if (!u.docChanged && !u.selectionChanged) return;
    _followSnippet(u);
    if (!_open && !u.docChanged) return;
    if (_open) _refilter(u);
    if (!_open && u.docChanged) {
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
    _shown = rows;
    _picked = 0;
    notifyListeners();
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
  void accept([int? index]) {
    if (!_open || _shown.isEmpty) return;
    final choice = _shown[index ?? _picked].choice;
    final spot = _spotNow();
    final doc = controller.document;
    final line = doc.lineText(doc.lineAt(spot.start));
    final indent = RegExp(r'^[ \t]*').firstMatch(line)![0]!;
    final e = settingEdit(choice, spot, indent: indent);
    _open = false;
    _shown = const [];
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
    notifyListeners();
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

  /// ⌃Space everywhere; on a Mac ⌘I too, as VS Code has them.
  bool _opens(KeyEvent e) {
    final k = HardwareKeyboard.instance;
    if (e.logicalKey == LogicalKeyboardKey.space &&
        k.isControlPressed &&
        !k.isMetaPressed &&
        !k.isAltPressed &&
        !k.isShiftPressed) {
      return true;
    }
    return defaultTargetPlatform == TargetPlatform.macOS &&
        e.logicalKey == LogicalKeyboardKey.keyI &&
        k.isMetaPressed &&
        !k.isControlPressed &&
        !k.isAltPressed &&
        !k.isShiftPressed;
  }

  static bool _enter(KeyEvent e) =>
      e.logicalKey == LogicalKeyboardKey.enter ||
      e.logicalKey == LogicalKeyboardKey.numpadEnter;

  /// Whether the list takes [e] now, before the editor: its keys while it
  /// shows, ⇥ and Esc while a pick's default is out, ⌃Space always, and
  /// the repeats of an Enter that picked. sumi asks it of every key-down,
  /// so a new key-down ends those repeats here.
  bool wants(KeyEvent e) {
    if (e is KeyDownEvent) _enterHeld = false;
    if (e is KeyUpEvent || controller.readOnly || controller.isComposing) {
      return false;
    }
    if (_enterHeld && _enter(e) && e is KeyRepeatEvent) return true;
    if (_opens(e)) return true;
    final k = HardwareKeyboard.instance;
    final plain = !k.isControlPressed && !k.isMetaPressed && !k.isAltPressed;
    final key = e.logicalKey;
    if (_open) {
      if (key == LogicalKeyboardKey.escape) return true;
      if (_shown.isNotEmpty && plain) {
        if (_enter(e) || key == LogicalKeyboardKey.tab) return true;
        if (!k.isShiftPressed &&
            (key == LogicalKeyboardKey.arrowUp ||
                key == LogicalKeyboardKey.arrowDown ||
                key == LogicalKeyboardKey.pageUp ||
                key == LogicalKeyboardKey.pageDown)) {
          return true;
        }
      }
    }
    if (_snippet != null && plain && !k.isShiftPressed) {
      return key == LogicalKeyboardKey.tab || key == LogicalKeyboardKey.escape;
    }
    return false;
  }

  /// Acts on a key [wants] took; any other passes on.
  KeyEventResult onKey(KeyEvent e) {
    if (e is KeyUpEvent && _enter(e)) _enterHeld = false;
    if (!wants(e)) return KeyEventResult.ignored;
    if (e is KeyRepeatEvent && _enter(e) && _enterHeld) {
      return KeyEventResult.handled;
    }
    final key = e.logicalKey;
    if (_opens(e)) {
      if (!_open) openHere();
    } else if (_open && key == LogicalKeyboardKey.escape) {
      close();
    } else if (_open && (_enter(e) || key == LogicalKeyboardKey.tab)) {
      _enterHeld = _enter(e);
      accept();
    } else if (_open) {
      _move(key);
    } else if (_snippet case final s? when key == LogicalKeyboardKey.tab) {
      _snippet = null;
      controller.selection = CodeSelection.caret(s.last);
    } else {
      _snippet = null;
    }
    return KeyEventResult.handled;
  }

  void _move(LogicalKeyboardKey key) {
    final n = _shown.length;
    final page = (n < shownRows ? n : shownRows) - 1;
    _picked = switch (key) {
      LogicalKeyboardKey.arrowDown => (_picked + 1) % n,
      LogicalKeyboardKey.arrowUp => (_picked - 1) % n,
      LogicalKeyboardKey.pageDown => (_picked + (page < 1 ? 1 : page)).clamp(
        0,
        n - 1,
      ),
      _ => (_picked - (page < 1 ? 1 : page)).clamp(0, n - 1),
    };
    notifyListeners();
  }

  @override
  void dispose() {
    controller.updates.removeListener(_updated);
    super.dispose();
  }
}
