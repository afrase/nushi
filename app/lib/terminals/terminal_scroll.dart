import 'package:flutter/widgets.dart';
import 'package:xterm2/xterm.dart';

/// One session's scrollback. Only the active tab has a view. xterm starts
/// each new view at the bottom, even with a saved pixel offset.
class TerminalScroll extends ScrollController {
  new() : super(keepScrollOffset: false);

  GlobalKey<TerminalViewState>? _view;
  CellAnchor? _top;
  double _fraction = 0;

  /// Follow the output unless the reader left partway through the buffer.
  /// Restore after xterm has sized (and possibly reflowed) the new view.
  void show(GlobalKey<TerminalViewState> view) {
    _view = view;
    if (_top == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_view != view) return;
      final top = _top;
      _top = null;
      final state = view.currentState;
      if (top == null) return;
      if (state != null && state.widget.terminal.buffer.ownsAnchor(top)) {
        _jump((top.y + _fraction) * state.renderTerminal.lineHeight);
      }
      top.dispose();
    });
  }

  /// Anchor the top row to its text, so new output can push older lines
  /// out of scrollback while another tab is showing.
  void hide(GlobalKey<TerminalViewState> view) {
    if (_view != view) return;
    _view = null;
    _top?.dispose();
    _top = null;
    final state = view.currentState;
    if (state == null ||
        !hasClients ||
        !position.hasContentDimensions ||
        position.extentAfter == 0 ||
        state.widget.terminal.isUsingAltBuffer) {
      return;
    }
    final buffer = state.widget.terminal.buffer;
    final row = offset / state.renderTerminal.lineHeight;
    if (row < 0 || row >= buffer.lines.length) return;
    _top = buffer.lines[row.floor()].createAnchor(0);
    _fraction = row - row.floor();
  }

  /// Use the actual cell height: rounding even a fraction of a pixel per
  /// row can put a search hit several screens away in a long log.
  void center(int row) {
    final state = _view?.currentState;
    if (state == null || !hasClients) return;
    _jump(
      (row + 0.5) * state.renderTerminal.lineHeight -
          position.viewportDimension / 2,
    );
  }

  void _jump(double to) => jumpTo(to.clamp(0, position.maxScrollExtent));

  @override
  void dispose() {
    _view = null;
    _top?.dispose();
    _top = null;
    super.dispose();
  }
}
