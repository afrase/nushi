import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// A notice in the transcript: [text] after its [icon], with the buttons
/// that help at its end. Two of them go under the text where they would
/// leave it too little room.
class NoticeRow extends StatelessWidget {
  const new(this.icon, this.color, this.text, this.helps, {super.key});

  /// The narrowest row with two buttons beside its text.
  static const _beside = 620.0;

  final IconData icon;
  final Color color;
  final String text;
  final List<Widget> helps;

  @override
  Widget build(BuildContext context) {
    final said = [
      Icon(icon, size: 14, color: color),
      Expanded(
        child: Text(text, style: NushiTheme.of(context).ui(color, size: 12)),
      ),
    ];
    final row = Row(spacing: 6, children: [...said, ...helps]);
    if (helps.length < 2) return row;
    return LayoutBuilder(
      builder: (context, box) => box.maxWidth >= _beside
          ? row
          : Column(
              spacing: 8,
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Row(spacing: 6, children: said),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  alignment: WrapAlignment.end,
                  children: helps,
                ),
              ],
            ),
    );
  }
}
