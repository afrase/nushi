part of 'session_inspector.dart';

/// A large dialog, but never taller than the window has room for.
Widget _dialog(BuildContext context, String title, List<Widget> children) {
  final room = MediaQuery.sizeOf(context).height - 180;
  return nushiDialog(
    title,
    SizedBox(
      height: room.clamp(260, 640),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: children,
      ),
    ),
    const [],
    width: 900,
    onClose: () => Navigator.pop(context),
  );
}

/// What a tab says first: its answer, large, and a sentence to it.
class _Answer extends StatelessWidget {
  const new(this.answer, this.words);
  final String answer;
  final String words;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 4,
      children: [
        Text(
          answer,
          style: tabular(
            // design: the one figure that a tab is about
            theme.ui(theme.t.text, size: 32, weight: FontWeight.w600),
          ),
        ),
        Text(words, style: theme.ui(theme.t.textSecondary)),
      ],
    );
  }
}

/// What the rows under it are, and what changes them.
class _Heading extends StatelessWidget {
  const new(this.text, {this.end});
  final String text;
  final Widget? end;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 24, bottom: 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              text,
              style: theme.ui(theme.t.text, weight: FontWeight.w600),
            ),
          ),
          ?end,
        ],
      ),
    );
  }
}

/// A row that opens. Its details are built only then. What is open stays so
/// under its key while the dialog is, wherever the row goes.
class _Fold extends StatefulWidget {
  const new({
    required this.title,
    required this.body,
    required ValueKey<Object> super.key,
    this.value = '',
    this.note,
    this.toolIcon,
    this.share,
    this.color,
  });

  final String title;
  final String value;
  final String? note;
  final IconData? toolIcon;

  /// How long its bar is beside those of the other rows; null: none.
  final double? share;

  /// Its part's color in the bar above the rows.
  final Color? color;
  final WidgetBuilder body;

  @override
  State<_Fold> createState() => _FoldState();
}

class _FoldState extends State<_Fold> {
  late bool _open =
      PageStorage.of(context).readState(context, identifier: widget.key) ==
      true;

  void _toggle() {
    setState(() => _open = !_open);
    PageStorage.of(context).writeState(context, _open, identifier: widget.key);
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final wide = MediaQuery.sizeOf(context).width >= 800;
    final title = Text(
      widget.title,
      style: theme.ui(t.text, weight: _open ? FontWeight.w600 : null),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          expanded: _open,
          child: Tap(
            onTap: _toggle,
            padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 8),
            child: Row(
              children: [
                if (widget.color case final color?) ...[
                  Container(
                    width: 10,
                    height: 10,
                    decoration: BoxDecoration(
                      color: color,
                      borderRadius: BorderRadius.circular(NushiTheme.tag),
                    ),
                  ),
                  const SizedBox(width: 10),
                ],
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    spacing: 2,
                    children: [
                      if (widget.toolIcon case final icon?)
                        _toolTitle(
                          title,
                          icon,
                          _open ? t.accentInk : t.textSecondary,
                        )
                      else
                        title,
                      if (widget.note case final note?)
                        Text(
                          note,
                          style: theme.ui(t.textMuted, size: 12),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                    ],
                  ),
                ),
                if (widget.share case final share? when wide) ...[
                  const SizedBox(width: 16),
                  SizedBox(width: 120, child: _Bar([(t.accent, share)])),
                ],
                const SizedBox(width: 16),
                ConstrainedBox(
                  constraints: const BoxConstraints(minWidth: 64),
                  child: Text(
                    widget.value,
                    textAlign: TextAlign.end,
                    style: tabular(theme.ui(t.text, weight: FontWeight.w600)),
                  ),
                ),
                const SizedBox(width: 10),
                TurnChevron(open: _open),
              ],
            ),
          ),
        ),
        Disclosure(
          open: _open,
          child: Container(
            margin: const EdgeInsets.fromLTRB(8, 2, 8, 10),
            padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 14),
            decoration: BoxDecoration(
              color: t.codeBlock,
              borderRadius: BorderRadius.circular(NushiTheme.control),
            ),
            child: widget.body(context),
          ),
        ),
      ],
    );
  }
}

/// Parts of a whole, each with its color and its share.
class _Bar extends StatelessWidget {
  const new(this.parts, {this.height = 6, this.mark});
  final List<(Color, double)> parts;
  final double height;

  /// Where a line stands across the bar, as a share of it.
  final double? mark;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ClipRRect(
      borderRadius: BorderRadius.circular(NushiTheme.control),
      child: SizedBox(
        height: height,
        child: ColoredBox(
          color: t.lifted,
          child: LayoutBuilder(
            builder: (context, box) {
              var from = 0.0;
              return Stack(
                children: [
                  for (final (color, share) in parts)
                    if (share > 0)
                      PositionedDirectional(
                        start: (() {
                          final at = from;
                          from += share;
                          return at * box.maxWidth;
                        })(),
                        top: 0,
                        bottom: 0,
                        width: max(1.5, share * box.maxWidth),
                        child: ColoredBox(color: color),
                      ),
                  if (mark case final at?)
                    PositionedDirectional(
                      start: at.clamp(0, 1) * (box.maxWidth - 2),
                      top: 0,
                      bottom: 0,
                      width: 2,
                      child: ColoredBox(color: t.text),
                    ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }
}

/// A rule across the whole row keeps a distant value with its label.
Widget _ruled(List<Widget> rows) => Column(
  crossAxisAlignment: CrossAxisAlignment.stretch,
  children: [
    for (final (i, row) in rows.indexed) ...[
      if (i > 0) const Divider(height: 13, thickness: 1),
      row,
    ],
  ],
);

/// Names on the left and what each comes to on the right.
class _Facts extends StatelessWidget {
  const new(this.facts, {this.note});
  final List<(String, String)> facts;
  final String? note;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return _ruled([
      for (final (name, value) in facts)
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 24,
          children: [
            Expanded(child: Text(name, style: theme.ui(t.textSecondary))),
            Expanded(
              child: Text(
                value,
                textAlign: TextAlign.end,
                style: tabular(theme.ui(t.text)),
              ),
            ),
          ],
        ),
      if (note case final note?) _Note(note),
    ]);
  }
}

class _Note extends StatelessWidget {
  const new(this.text);
  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(text, style: theme.ui(theme.t.textMuted, size: 12));
  }
}

/// A line of an open row, with a button for the whole text behind it.
class _Line extends StatelessWidget {
  const new(this.title, {this.note, this.value = '', this.onView});
  final String title;
  final String? note;
  final String value;
  final Future<void> Function()? onView;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        spacing: 12,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: theme.ui(t.textSecondary),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                if (note case final note?)
                  Text(
                    note,
                    style: theme.ui(t.textMuted, size: 12),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
              ],
            ),
          ),
          if (value.isNotEmpty) Text(value, style: tabular(theme.ui(t.text))),
          if (onView case final view?) Button(label: 'View', onPressed: view),
        ],
      ),
    );
  }
}

/// The first of many lines, until all are asked for.
class _Lines extends StatefulWidget {
  const new(this.count, this.line);
  final int count;
  final Widget Function(int) line;

  static const first = 12;

  @override
  State<_Lines> createState() => _LinesState();
}

class _LinesState extends State<_Lines> {
  bool _all = false;

  @override
  Widget build(BuildContext context) {
    final n = widget.count;
    final shown = _all || n <= _Lines.first ? n : _Lines.first;
    return _ruled([
      for (var i = 0; i < shown; i++) widget.line(i),
      if (shown < n)
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: LinkText(
            'Show all $n',
            onTap: () => setState(() => _all = true),
          ),
        ),
    ]);
  }
}

String _tokens(Int64 n) => '${tokens(n.toInt())} tokens';

String _times(Int64 n) => counted(n.toInt(), 'time');

String _time(Int64 ms) =>
    ms < 1000 ? 'under 1s' : elapsed(Duration(seconds: ms.toInt() ~/ 1000));
