import 'dart:math';

import 'package:diff_view/diff_view.dart';
import 'package:flutter/services.dart';
import 'package:nushi/flutter_ui.dart';

/// Changes' diff as one stop for the keyboard: Tab from the file list
/// comes here, and while it has the keys (its own node, or a pane's after
/// a click in the code) ↑ and ↓ scroll a line, Page Up, Page Down, Space
/// and ⇧Space a page, Home and End to the ends. Esc and ⇧Tab go back to
/// [back], the file list; Tab goes on past the diff's panes to what
/// follows (a change's Stage, a comment's buttons, then the commit box).
/// A pane's own keys come first: ⇧↑ and ⇧↓ extend its selection, ⌘C
/// copies it, Esc clears it. Keys in a comment box or on a button inside
/// the diff are theirs. The DiffBox shown says what scrolls ([show]).
class DiffKeys {
  new({required this.back});

  /// Where Esc and ⇧Tab go: the file list.
  final FocusNode back;

  /// The diff's own stop, around its block.
  final node = FocusNode(debugLabel: 'diff');

  /// Whether the diff has the keys: drawn as a ring round its block.
  final ValueNotifier<bool> held = ValueNotifier(false);

  DiffViewController? _controller;
  bool _unified = false;

  /// Follows the focus, for [held].
  void attach() => FocusManager.instance.addListener(_moved);

  void dispose() {
    FocusManager.instance.removeListener(_moved);
    node.dispose();
    held.dispose();
  }

  /// The diff shown, by the box that shows it, in its [unified] view.
  void show(DiffViewController c, {required bool unified}) {
    _controller = c;
    _unified = unified;
  }

  /// The box showing [c] went.
  void left(DiffViewController? c) {
    if (identical(_controller, c)) _controller = null;
  }

  /// Whether there's a diff to scroll: Tab from the list comes only then.
  bool get shown => _controller != null && node.context != null;

  void _moved() => held.value = _holds(FocusManager.instance.primaryFocus);

  /// Whether [n] is the diff's stop or one of its panes.
  bool _holds(FocusNode? n) => n != null && (n == node || _pane(n));

  /// Whether [n] is a pane's own node (diff_view's, taken by a click in
  /// the code), not a field's or a button's in a comment under a line.
  static bool _pane(FocusNode n) {
    var pane = false;
    n.context?.visitAncestorElements((e) {
      final w = e.widget;
      if (w is DiffInlaySlot || w is EditableText) return false;
      if (w is DiffPane || w is UnifiedDiff) {
        pane = true;
        return false;
      }
      return true;
    });
    return pane;
  }

  /// The panes' nodes are no Tab stops of their own: the diff is one.
  void _skipPanes() {
    for (final n in node.descendants) {
      if (_pane(n)) n.skipTraversal = true;
    }
  }

  KeyEventResult key(FocusNode _, KeyEvent e) {
    if (e is KeyUpEvent) return KeyEventResult.ignored;
    if (!_holds(FocusManager.instance.primaryFocus)) {
      return KeyEventResult.ignored;
    }
    final keys = HardwareKeyboard.instance;
    if (keys.isMetaPressed || keys.isControlPressed || keys.isAltPressed) {
      return KeyEventResult.ignored;
    }
    final shift = keys.isShiftPressed;
    switch (e.logicalKey) {
      case LogicalKeyboardKey.tab when shift:
        back.requestFocus();
      case LogicalKeyboardKey.escape when !shift:
        back.requestFocus();
      case LogicalKeyboardKey.tab:
        _skipPanes();
        node.nextFocus();
      case LogicalKeyboardKey.arrowDown when !shift:
        _scroll((p, line) => p.pixels + line);
      case LogicalKeyboardKey.arrowUp when !shift:
        _scroll((p, line) => p.pixels - line);
      case LogicalKeyboardKey.pageDown:
        _scroll((p, line) => p.pixels + _page(p, line));
      case LogicalKeyboardKey.pageUp:
        _scroll((p, line) => p.pixels - _page(p, line));
      case LogicalKeyboardKey.space:
        _scroll((p, line) => p.pixels + (shift ? -1 : 1) * _page(p, line));
      case LogicalKeyboardKey.home:
        _scroll((p, _) => p.minScrollExtent);
      case LogicalKeyboardKey.end:
        _scroll((p, _) => p.maxScrollExtent);
      default:
        return KeyEventResult.ignored;
    }
    return KeyEventResult.handled;
  }

  /// A page: the view's height less a line, so a line stays in sight.
  static double _page(ScrollPosition p, double line) =>
      max(line, p.viewportDimension - line);

  /// Scrolls the view shown to [to] of its position and a line's height:
  /// the unified view, or the pane that leads (the other follows it), or
  /// the other where the leader has no lines (an added file's old side).
  void _scroll(double Function(ScrollPosition p, double line) to) {
    final c = _controller;
    if (c == null) return;
    ScrollController scroll;
    if (_unified) {
      scroll = c.unifiedScroll;
    } else {
      var side = c.master;
      if (c.geometry(side).rowCount == 0) side = side.other;
      c.master = side;
      scroll = c.scroll(side);
    }
    if (!scroll.hasClients) return;
    final p = scroll.position;
    if (!p.hasContentDimensions) return;
    p.jumpTo(
      to(p, c.resources.lineHeight).clamp(p.minScrollExtent, p.maxScrollExtent),
    );
  }
}
