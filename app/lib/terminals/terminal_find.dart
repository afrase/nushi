import 'dart:async';
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/terminals/terminal_session.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/web/web_page.dart' show openLinkOrSay;
import 'package:xterm2/xterm.dart';

/// The terminal's text: the picked font, then the bundled Nerd Font
/// symbols, so file and prompt icons show whatever font is picked.
TerminalStyle terminalStyle() => TerminalStyle(
  fontFamily: terminalFont.value ?? NushiTheme.codeFont,
  fontFamilyFallback: const ['Symbols Nerd Font Mono', NushiTheme.codeFont],
  fontSize: terminalFontSize.value,
  height: 1.25,
);

/// Characters that end a path or URL in a terminal's text.
final _stop = RegExp(r'''[\s"'`()<>\[\]{}|]''');

/// What a ⌘-click at [at] opens: an OSC 8 link's real target (never the
/// text it shows), else the word under it.
String clickTarget(Terminal terminal, CellOffset at) =>
    terminal.hyperlinkAt(at) ?? wordAt(terminal, at);

/// The word under [at], across soft wraps but never a newline. Split at a
/// cell boundary, not a string index: a character can span two cells.
String wordAt(Terminal terminal, CellOffset at) {
  final buffer = terminal.buffer;
  final row = buffer.getLineBoundary(at);
  if (row == null || !row.contains(at)) return '';
  final line = buffer.lines[at.y];
  final cell = at.x > 0 && line.getWidth(at.x - 1) == 2
      ? CellOffset(at.x - 1, at.y)
      : at;
  final left = buffer.getText(BufferRangeLine(row.begin, cell));
  final right = buffer.getText(BufferRangeLine(cell, row.end));
  final start = left.lastIndexOf(_stop) + 1;
  final end = right.indexOf(_stop);
  return left.substring(start) + (end < 0 ? right : right.substring(0, end));
}

/// What a ⌘-click on [clicked] opens: an http(s) URL, or an existing file or
/// folder (absolute, `~/`, or relative to [folder]), with the line after
/// it, if any (`main.dart:12:5`).
({Uri? url, String? path, int? line}) linkOf(String clicked, String folder) {
  final word = clicked.replaceFirst(RegExp(r'[.,;:!?]+$'), '');
  if (RegExp('^https?://').hasMatch(word)) {
    return (url: Uri.tryParse(word), path: null, line: null);
  }
  final m = RegExp(r'^(.+?)(?::(\d+))?(?::\d+)?$').firstMatch(word);
  if (m == null) return (url: null, path: null, line: null);
  var path = m[1]!;
  if (path.startsWith('file://')) path = Uri.parse(path).toFilePath();
  if (path.startsWith('~/')) {
    path = '${Platform.environment['HOME']}${path.substring(1)}';
  } else if (!path.startsWith('/')) {
    path = '$folder/$path';
  }
  path = File(path).absolute.uri.normalizePath().toFilePath();
  final type = FileSystemEntity.typeSync(path);
  if (type == FileSystemEntityType.notFound) {
    return (url: null, path: null, line: null);
  }
  final line = type == FileSystemEntityType.file
      ? int.tryParse(m[2] ?? '')
      : null;
  return (
    url: null,
    path: path,
    line: line != null && line > 0 && line < 1 << 31 ? line : null,
  );
}

/// A file clicked in the terminal: absolute path and one-based line, or
/// zero when the link didn't name a line.
typedef TerminalLocation = ({String path, int line});

/// Opens a URL in the browser, saying under [context] why when it doesn't
/// open, or shows a file: in the Changes view when [showChange] takes it
/// (a change or a line in the chat's folder), else in the file manager.
Future<void> openLink(
  BuildContext context,
  String word,
  String folder,
  Future<bool> Function(TerminalLocation file) showChange,
) async {
  final link = linkOf(word, folder);
  if (link.url case final url?) {
    await openLinkOrSay(context, url);
  } else if (link.path case final path?) {
    if (!await showChange((path: path, line: link.line ?? 0))) {
      await native.desktop.reveal(path);
    }
  }
}

/// ⌘F over a terminal, in a [FindBar]: finds in its scrollback,
/// highlights every match and scrolls to the current one. A terminal is
/// read from its end, as a chat is, so it reads newest first
/// ([FindOrder.newestFirst]): the latest match is current and counted 1,
/// ⏎ goes up to older output (round from the oldest to the latest), ⇧⏎
/// down. A match is keyed by where it starts.
class TerminalFind extends Find {
  new(this.session) : super(order: .newestFirst);

  /// The session it finds in (its emulator is a new one after each attach).
  final TermSession session;
  Terminal? _visible;
  Timer? _pending;

  /// Watch only the shown emulator. Its buffer may have changed while
  /// hidden, or been replaced entirely by a reconnect.
  void watch(Terminal terminal) {
    _visible?.removeListener(_changed);
    _visible = terminal..addListener(_changed);
    _changed();
  }

  /// The old view can leave after its replacement started watching.
  void pause(Terminal terminal) {
    if (terminal != _visible) return;
    terminal.removeListener(_changed);
    _visible = null;
    _cancel();
  }

  void _cancel() {
    _pending?.cancel();
    _pending = null;
  }

  // Coalesce writes without waiting for the command to go quiet. Never
  // scroll just because a new hit appeared.
  void _changed() {
    if (query?.isNotEmpty != true) return;
    _pending ??= Timer(Waits.typing, () => _search(keep: true));
  }

  @override
  set query(String? q) {
    if (q == query) return;
    super.query = q;
    _search(keep: false);
    _show();
  }

  void _search({required bool keep}) {
    _cancel();
    final terminal = session.terminal;
    final buffer = terminal.buffer;
    final controller = session.controller;
    // xterm's highlights are anchored to the text, even across reflow and
    // eviction. Prefer the hit the reader picked if it still matches.
    final previous = keep && canStep
        ? controller.searchHighlights[at].rangeFor(buffer)?.begin
        : null;
    final matches = terminal.search(query ?? '');
    final index = previous == null
        ? -1
        : matches.indexWhere((m) => m.range.begin == previous);
    foundAt([
      for (final m in matches) '${m.range.begin.y}:${m.range.begin.x}',
    ], index < 0 ? order.start(matches.length) : index);
    controller.setSearchHighlights(buffer, [
      for (final m in matches) m.range,
    ], currentIndex: at);
  }

  @override
  void step(int by) {
    if (_pending != null) _search(keep: true);
    super.step(by);
    if (!canStep) return;
    session.controller.setCurrentSearchHighlight(at);
    _show();
  }

  @override
  void close() {
    _cancel();
    session.controller.clearSearchHighlights();
    super.close();
    session.focus.requestFocus();
  }

  void _show() {
    if (!canStep) return;
    final hit = session.controller.searchHighlights[at];
    final range = hit.rangeFor(session.terminal.buffer);
    if (range != null) session.scroll.center(range.begin.y);
  }

  @override
  void dispose() {
    _visible?.removeListener(_changed);
    _cancel();
    super.dispose();
  }
}
