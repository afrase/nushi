import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';

/// [count] of a details widget's label and value rows while what they say
/// is on its way: a label's line at the left, a value's at the right end,
/// at the rows' type and with the gap between them, so the rows take
/// their place without a move. One row of [PanelWidget]'s (it brings the
/// gap over the first and under the last). [later] as [Shimmer]'s: false
/// where the panel has waited already.
class PanelRowsLoading extends StatelessWidget {
  const new(this.count, {super.key, this.later = true});

  final int count;
  final bool later;

  @override
  Widget build(BuildContext context) => Shimmer(
    later: later,
    child: Column(
      spacing: 2 * PanelType.rowGap,
      children: [
        for (var i = 0; i < count; i++)
          Row(
            children: [
              // Labels of a couple of widths, as "Uncommitted" and "Files".
              Skeleton.line(width: const [76.0, 40.0][i % 2]),
              const Spacer(),
              // Values too: line counts, then a number of files.
              Skeleton.line(width: const [48.0, 28.0][i % 2]),
            ],
          ),
      ],
    ),
  );
}
