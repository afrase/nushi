import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/theme/theme.dart';

/// A waiting question's options and the preview of the one in focus
/// (Option.preview: what the choice means, drawn): beside them, as Claude
/// Code has it, or under them where the card is narrow (a phone's).
class OptionsAndPreview extends StatelessWidget {
  const new({
    required this.rows,
    required this.options,
    required this.at,
    super.key,
  });

  /// The options as they are picked from.
  final List<Widget> rows;
  final List<Option> options;

  /// The one in focus: the pick, else the one the keys are on.
  final Option at;

  /// Whether a question with [options] has any preview to show.
  static bool shows(List<Option> options) =>
      options.any((o) => o.preview.isNotEmpty);

  /// The narrowest card that holds a preview beside the options.
  static const besideWidth = 560.0;

  @override
  Widget build(BuildContext context) {
    final list = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 8,
      children: rows,
    );
    // One height for all of them, so the card stays as the focus moves.
    final preview = SizedBox(
      height: MediaQuery.textScalerOf(context).scale(_height(options)),
      child: _WaitingPreview(at, key: ValueKey(at.id)),
    );
    return LayoutBuilder(
      builder: (context, box) =>
          box.maxWidth >= MediaQuery.textScalerOf(context).scale(besideWidth)
          ? Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 12,
              children: [
                Expanded(flex: 2, child: list),
                Expanded(flex: 3, child: preview),
              ],
            )
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 8,
              children: [list, preview],
            ),
    );
  }

  /// Room for the longest of the previews by its lines, within bounds; a
  /// picture, whose size isn't known yet, takes the most.
  static double _height(List<Option> options) {
    var lines = 0;
    for (final o in options) {
      if (_picture.hasMatch(o.preview)) return _most;
      final n = '\n'.allMatches(o.preview.trim()).length + 1;
      if (n > lines) lines = n;
    }
    return (lines * 20.0 + 60).clamp(120, _most);
  }

  static const _most = 260.0;
}

/// The preview of the option in focus, under its name.
class _WaitingPreview extends StatelessWidget {
  const new(this.option, {super.key});

  final Option option;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final muted = theme.ui(theme.t.textMuted, size: 12);
    return PreviewBox(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 6,
        children: [
          Text(
            option.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: muted,
          ),
          Expanded(
            child: option.preview.isEmpty
                ? Center(child: Text('No preview', style: muted))
                : PreviewText(option.preview),
          ),
        ],
      ),
    );
  }
}

/// The preview of an option that was picked, on the opened answered card:
/// as high as it is, a long one no higher than a waiting card's.
class PickedPreview extends StatelessWidget {
  const new(this.preview, {super.key});

  final String preview;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: BoxConstraints(
      maxHeight: MediaQuery.textScalerOf(context)
          .scale(OptionsAndPreview._most),
    ),
    child: PreviewBox(child: PreviewText(preview)),
  );
}

/// The surface a preview is on, inside a question's card.
class PreviewBox extends StatelessWidget {
  const new({required this.child, super.key});

  final Widget child;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.fromLTRB(12, 8, 4, 8),
    decoration: BoxDecoration(
      color: NushiTheme.of(context).t.base,
      borderRadius: BorderRadius.circular(NushiTheme.control),
    ),
    child: child,
  );
}

/// A preview, scrolling in itself when it is longer than its place: as it
/// was written, in the code font, where its lines matter ([writtenByLine]),
/// else its Markdown. A picture by its path shows as in a message: from
/// the chat's folder, and on the phone as its words.
class PreviewText extends StatelessWidget {
  const new(this.preview, {super.key});

  final String preview;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    Widget lines({required bool wrap}) => Text(
      preview.trimRight(),
      softWrap: wrap,
      style: theme.code(theme.t.text, size: 12),
    );
    return SingleChildScrollView(
      primary: false,
      padding: const EdgeInsets.only(right: 8),
      child: !writtenByLine(preview)
          ? AgentMarkdown(preview)
          // No line of a drawing or of code wraps: a wide one scrolls
          // sideways.
          : _drawn.hasMatch(preview) || _isCode(preview)
          ? SingleChildScrollView(
              primary: false,
              scrollDirection: Axis.horizontal,
              child: lines(wrap: false),
            )
          : lines(wrap: true),
    );
  }
}

final _picture = RegExp(r'!\[[^\]]*\]\(');

/// Lines drawn with characters: a box, or a rule of `+--`.
final _drawn = RegExp(r'[\u2500-\u259f]|^\s*\+[-=]{2}', multiLine: true);

/// A list's item, whose further lines are set in too.
final _item = RegExp(r'^\s*(?:[-*+]|\d+[.)])\s');

/// What only Markdown has: a heading, a list, a quote, a table, bold, code
/// in a line, a link.
final _marked = RegExp(
  r'^\s*(?:#{1,6} |[-*+] |\d+[.)] |> |\|.*\|\s*$)|\*\*|`|\]\(',
  multiLine: true,
);

/// A line right under another, which Markdown would join to it.
final _under = RegExp(r'\S[^\n]*\n[^\n]*\S');

/// Whether [text] has a line set in from the left that is no part of a
/// list: code without a fence.
bool _isCode(String text) {
  var inList = false;
  for (final line in text.split('\n')) {
    if (line.trim().isEmpty) continue;
    if (_item.hasMatch(line)) {
      inList = true;
    } else if (!line.startsWith('  ') && !line.startsWith('\t')) {
      inList = false;
    } else if (!inList) {
      return true;
    }
  }
  return false;
}

/// Whether [preview] is to stand as it was written. Claude Code shows a
/// preview in a terminal, so what models write for it leans on every
/// character having one width and every line staying a line: a layout drawn
/// with characters, code without a fence, plain lines. The rest is Markdown.
bool writtenByLine(String preview) {
  final text = preview.trimRight();
  if (text.contains('```') || _picture.hasMatch(text)) return false;
  return _drawn.hasMatch(text) ||
      _isCode(text) ||
      _under.hasMatch(text) && !_marked.hasMatch(text);
}
