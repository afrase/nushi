import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// Where the agent sent its model request again (a notice of status
/// `retried`: Freehand's retry line, which it sends as message text): a
/// small grey chip, "Retried" or "Retried 3 times", so it reads as a mark
/// between the agent's words, not as them. What streamed before it may
/// show again after it, which its tooltip says. A selection's copy leaves
/// it out: it is not the answer's text.
class RetriedMark extends StatelessWidget {
  const new(this.text, {super.key});

  /// The daemon's words for it.
  final String text;

  /// Its tooltip.
  static const tip =
      'The agent sent its model request again. Text from before may '
      'show again after.';

  @override
  Widget build(BuildContext context) => SelectionContainer.disabled(
    child: Align(
      alignment: Alignment.centerLeft,
      child: NotePill(
        text,
        icon: Icons.replay,
        tone: NoteTone.muted,
        small: true,
        tip: tip,
      ),
    ),
  );
}
