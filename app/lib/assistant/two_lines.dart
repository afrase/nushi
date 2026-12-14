import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// [text] in [style] on at most two lines, then cut with an ellipsis, the
/// whole of it in a tooltip only when it was cut: what Today's cards say
/// of an item, a schedule or a note wraps rather than being cut at the
/// column's width.
class TwoLines extends StatelessWidget {
  const new(this.text, {required this.style, super.key, this.align});

  final String text;
  final TextStyle style;
  final TextAlign? align;

  @override
  Widget build(BuildContext context) {
    final shown = Text(
      text,
      maxLines: 2,
      overflow: TextOverflow.ellipsis,
      textAlign: align,
      style: style,
    );
    return LayoutBuilder(
      builder: (context, box) {
        final cut = (TextPainter(
          text: TextSpan(text: text, style: style),
          maxLines: 2,
          textDirection: Directionality.of(context),
          textScaler: MediaQuery.textScalerOf(context),
        )..layout(maxWidth: box.maxWidth)).didExceedMaxLines;
        return cut ? tooltip(context, text, shown) : shown;
      },
    );
  }
}
