import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:nushi/keys/composing.dart';

/// Suggestions without a kind display just their label and detail.
enum CompletionKind { field, snippet }

/// What a suggestion shows. Editors keep insertion data in their own subtype.
class CompletionChoice {
  const new({
    required this.label,
    required this.description,
    this.detail = '',
    this.kind,
  });

  final String label;
  final String description;
  final String detail;
  final CompletionKind? kind;
}

/// Offsets of the matching letters in the label, in display order.
typedef CompletionMatch<T extends CompletionChoice> = ({
  T choice,
  List<int> at,
});

/// One editor's suggestion session. The editor supplies its caret, when to
/// trigger and what to insert. The list owns navigation, not document edits.
abstract class CompletionController<T extends CompletionChoice>
    extends ChangeNotifier {
  ValueListenable<Rect?> get caretRect;
  Rect? globalRectOfCaret() => caretRect.value;
  bool get enabled;
  void openHere();
  void accept([int? index]);

  /// Optional Tab stop after accepting a snippet.
  bool get inSnippet => false;
  void leaveSnippet({required bool advance}) {}

  int get shownRows => 12;
  bool _enterHeld = false;
  bool _open = false;
  int _session = 0;
  List<CompletionMatch<T>> _shown = const [];
  int _picked = 0;

  bool get isOpen => _open;
  List<CompletionMatch<T>> get shown => _shown;
  int get picked => _picked;
  int get session => _session;

  /// A new session anchors at the caret. Filtering keeps that anchor.
  @protected
  void present(List<CompletionMatch<T>> rows, {bool restart = false}) {
    if (!_open || restart) _session++;
    _open = true;
    _shown = rows;
    _picked = 0;
    notifyListeners();
  }

  void pick(int index) {
    if (!_open || index == _picked || index >= _shown.length) return;
    _picked = index;
    notifyListeners();
  }

  void close() {
    if (!_open) return;
    _open = false;
    _shown = const [];
    notifyListeners();
  }

  void end() {
    leaveSnippet(advance: false);
    close();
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
    if (e is KeyUpEvent || !enabled) {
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
    if (inSnippet && plain && !k.isShiftPressed) {
      return key == LogicalKeyboardKey.tab || key == LogicalKeyboardKey.escape;
    }
    return false;
  }

  /// Acts on a key [wants] took; any other passes on.
  KeyEventResult onKey(KeyEvent e) {
    final ime = composingKey(e);
    if (ime != null) return ime;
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
    } else {
      leaveSnippet(advance: key == LogicalKeyboardKey.tab);
    }
    return KeyEventResult.handled;
  }

  void _move(LogicalKeyboardKey key) {
    final n = _shown.length;
    final page = (n < shownRows ? n : shownRows) - 1;
    pick(switch (key) {
      LogicalKeyboardKey.arrowDown => (_picked + 1) % n,
      LogicalKeyboardKey.arrowUp => (_picked - 1) % n,
      LogicalKeyboardKey.pageDown => (_picked + (page < 1 ? 1 : page)).clamp(
        0,
        n - 1,
      ),
      _ => (_picked - (page < 1 ? 1 : page)).clamp(0, n - 1),
    });
  }
}
