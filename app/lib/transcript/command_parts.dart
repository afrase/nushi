import 'dart:convert';

import 'package:markdown_view/markdown_view.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/editor/syntax.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/fold_marks.dart';
import 'package:nushi/transcript/message_actions.dart';

/// The same masked input as recordedCommand in the daemon. The title may
/// be only the first line. Never reconstruct a script by joining argv.
String commandTextOf(Item it) => _scripts[it] ??= _script(it);
final _scripts = Expando<String>();

String _script(Item it) {
  if (it.input.isNotEmpty) {
    try {
      final input = jsonDecode(it.input);
      if (input is Map<String, Object?>) {
        for (final key in ['command', 'cmd', 'CommandLine']) {
          if (input[key] case final String s when s.isNotEmpty) return s;
        }
      }
    } on FormatException {
      // A transcript's raw input can end before the closing quote.
    }
  }
  return it.title;
}

/// Deshi's exit status and toolcall.Fence. Strip only a single enclosing
/// fence. Other harnesses can send rich Markdown, which stays Markdown.
final _exit = RegExp(r'^Exit code -?\d+(?=\n\n|$)');

(String?, String, bool) _output(String raw) {
  final exit = _exit.firstMatch(raw)?.group(0);
  final text = exit == null
      ? raw
      : raw.substring(exit.length).replaceFirst('\n\n', '');
  final end = text.indexOf('\n');
  if (end >= 3) {
    final fence = text.substring(0, end);
    if (RegExp(r'^`+$').hasMatch(fence) &&
        text.endsWith('\n$fence') &&
        text.length >= 2 * end + 2) {
      final body = text.substring(end + 1, text.length - end - 1);
      if (!body.contains(fence)) return (exit, body, true);
    }
  }
  return (exit, text, false);
}

/// Independent disclosures: a large script can be closed without losing
/// its output. No nested code cards for shell text.
class CommandParts extends StatelessWidget {
  const new(this.item, {super.key, this.background = false});
  final bool background;
  final Item item;

  @override
  Widget build(BuildContext context) {
    // Background output is the live terminal tail, not fenced Markdown.
    final (exit, output, plain) = background
        ? (null, item.backgroundCommand.output, true)
        : _output(item.text);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Part(text: commandTextOf(item), command: true, initial: true),
        if (background || item.text.trim().isNotEmpty)
          _Part(
            text: output,
            note: background && output.isEmpty
                ? (item.backgroundCommand.state == 'running'
                      ? 'None yet'
                      : 'None')
                : exit,
            markdown: !plain,
            initial:
                background ||
                item.status == 'failed' ||
                item.backgroundCommand.state == 'failed',
          ),
      ],
    );
  }
}

class _Part extends StatefulWidget {
  const new({
    required this.text,
    required this.initial,
    this.note,
    this.command = false,
    this.markdown = false,
  });
  final String text;
  final String? note;
  final bool initial;
  final bool command;
  final bool markdown;

  @override
  State<_Part> createState() => _PartState();
}

class _PartState extends State<_Part> implements FoldControl {
  bool? _choice;
  @override
  bool get open => _choice ?? widget.initial;
  @override
  set open(bool value) => setState(() => _choice = value);

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final text = widget.text;
    final label = widget.command ? 'Command' : 'Output';
    final lines = widget.command
        ? 0
        : '\n'.allMatches(text).length + (text.endsWith('\n') ? 0 : 1);
    final hasBody = text.isNotEmpty;
    final count = lines == 1 ? '1 line' : '$lines lines';
    final style = theme.ui(t.textSecondary, size: 12);
    return FoldMark(
      this,
      active: hasBody,
      child: DecoratedBox(
        decoration: BoxDecoration(
          border: Border(top: BorderSide(color: t.line)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Expanded(
                  child: FoldedMarks(
                    text: open ? '' : text,
                    builder: (context, found) => Tap(
                      onTap: hasBody ? () => open = !open : null,
                      padding: const EdgeInsets.symmetric(vertical: 8),
                      child: Row(
                        children: [
                          SizedBox(
                            width: 22,
                            child: hasBody
                                ? Align(
                                    alignment: Alignment.centerLeft,
                                    child: TurnChevron(
                                      open: open,
                                      color: t.textSecondary,
                                    ),
                                  )
                                : null,
                          ),
                          Expanded(
                            child: Text(
                              !widget.command && hasBody
                                  ? 'Output ($count)'
                                  : label,
                              style: style,
                            ),
                          ),
                          if (widget.note case final note?)
                            Flexible(
                              child: Align(
                                alignment: Alignment.centerRight,
                                child: Marks(child: Text(note, style: style)),
                              ),
                            ),
                          FoundCount(found),
                        ],
                      ),
                    ),
                  ),
                ),
                if (hasBody)
                  CopyAction(text, tooltip: 'Copy ${label.toLowerCase()}'),
              ],
            ),
            if (hasBody)
              FoldMark(
                this,
                part: FoldPart.body,
                child: Disclosure(
                  open: open,
                  child: Padding(
                    padding: const EdgeInsets.only(left: 22, bottom: 10),
                    child: widget.markdown
                        ? AgentMarkdown(text)
                        : _Code(text, command: widget.command),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _Code extends StatelessWidget {
  const new(this.text, {required this.command});
  final String text;
  final bool command;
  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.code(theme.t.text, size: 12).copyWith(height: 1.45);
    final span = command ? codeHighlighter(theme.t)('bash', text, style) : null;
    return Marks(
      child: span == null
          ? Text(text, style: style)
          : Text.rich(span, style: style),
    );
  }
}
