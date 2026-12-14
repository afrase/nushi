import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// [text] in [style] on at most two lines, then cut with an ellipsis, the
/// whole of it in a tooltip only when it was cut: what Today's cards say
/// of an item, a schedule or a note wraps rather than being cut at the
/// column's width. [lead] goes before it, in its own style (a label).
/// With [tip] false it has no tooltip of its own: what it's in says it
/// ([cut] tells whether it would be cut).
class TwoLines extends StatelessWidget {
  const new(
    this.text, {
    required this.style,
    super.key,
    this.align,
    this.lead,
    this.tip = true,
  });

  final String text;
  final TextStyle style;
  final TextAlign? align;
  final TextSpan? lead;
  final bool tip;

  /// Whether [text] after [lead] in [style] takes more than two lines
  /// [width] wide.
  static bool cut(
    BuildContext context,
    String text,
    TextStyle style,
    double width, {
    TextSpan? lead,
  }) => (TextPainter(
    text: TextSpan(
      style: style,
      children: [
        ?lead,
        TextSpan(text: text),
      ],
    ),
    maxLines: 2,
    textDirection: Directionality.of(context),
    textScaler: MediaQuery.textScalerOf(context),
  )..layout(maxWidth: width)).didExceedMaxLines;

  @override
  Widget build(BuildContext context) {
    final shown = Text.rich(
      TextSpan(
        children: [
          ?lead,
          TextSpan(text: text),
        ],
      ),
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
      textAlign: align,
      style: style,
    );
    if (!tip) return shown;
    return LayoutBuilder(
      builder: (context, box) =>
          cut(context, text, style, box.maxWidth, lead: lead)
          ? tooltip(context, text, shown)
          : shown,
    );
  }
}
