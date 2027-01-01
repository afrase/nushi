part of 'streaming_markdown.dart';

// flutter_markdown_plus scrolls only fixed and intrinsic columns. Give
// flex columns the viewport as their minimum total width, so they fill it
// as before but can scroll when their minimum widths add up to more.
class _TableBuilder extends MarkdownElementBuilder {
  @override
  Widget wrapBlockWidget(
    BuildContext context,
    md.Element element,
    Widget child,
  ) => LayoutBuilder(
    builder: (context, constraints) {
      if (!constraints.hasBoundedWidth) return child;
      // As with code blocks, keep the cells in the surrounding selection
      // without letting the scroll view start a selection of its own.
      final selection = SelectionContainer.maybeOf(context);
      final scroll = SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: ConstrainedBox(
          constraints: BoxConstraints(minWidth: constraints.maxWidth),
          // The intrinsic width is the sum of the word widths below.
          // Give flex a tight target or it can grow past the viewport
          // even when all the words fit.
          child: IntrinsicWidth(
            child: selection == null
                ? child
                : SelectionRegistrarScope(registrar: selection, child: child),
          ),
        ),
      );
      return selection == null
          ? scroll
          : SelectionContainer.disabled(child: scroll);
    },
  );
}

/// A table's column given a share of the table's room by its content:
/// its flex is its widest cell's natural width (48 to 480 points), so a
/// column of short cells stays narrow and long cells wrap. Only the
/// words can force scrolling. A column is never narrower than its
/// longest word ([wordRoom] at most), whatever its share: beside three
/// columns of sentences a column of names got so little that each name
/// broke every two letters.
class ContentFlexColumnWidth extends TableColumnWidth {
  /// The one way it sizes columns.
  const new();

  /// The most a column keeps for its longest word; a longer one (a URL, a
  /// path) breaks where it must.
  static const wordRoom = 180.0;

  double _word(Iterable<RenderBox> cells) {
    var widest = 0.0;
    for (final c in cells) {
      widest = max(widest, c.getMinIntrinsicWidth(double.infinity));
    }
    return min(widest, wordRoom);
  }

  @override
  double minIntrinsicWidth(Iterable<RenderBox> cells, double containerWidth) =>
      _word(cells);

  @override
  double maxIntrinsicWidth(Iterable<RenderBox> cells, double containerWidth) =>
      _word(cells);

  @override
  double flex(Iterable<RenderBox> cells) {
    var widest = 0.0;
    for (final c in cells) {
      widest = max(widest, c.getMaxIntrinsicWidth(double.infinity));
    }
    return widest.clamp(48, 480);
  }
}
