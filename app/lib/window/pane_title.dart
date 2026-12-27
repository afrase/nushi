import 'package:flutter/widgets.dart';

import 'package:nushi/text/text_width.dart';

/// The title in a pane's top row. Show the explanatory caption only
/// when the entire phrase fits, then shorten the title itself (ADR 0123).
class PaneTitle extends StatelessWidget {
  const new({required this.title, this.caption, this.gap = 8, super.key});

  final Text title;
  final Text? caption;
  final double gap;

  /// The least room a cut title is shown in.
  static const titleLeast = 24.0;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final room = box.maxWidth;
      double measure(Text t) => textWidth(
        context,
        t.data!,
        t.style ?? const TextStyle(),
      ).ceilToDouble();
      final width = measure(title);
      Text cut(Text t) => Text(
        t.data!,
        style: t.style,
        maxLines: 1,
        softWrap: false,
        overflow: TextOverflow.ellipsis,
      );
      final caption = this.caption;
      if (caption != null && room >= width + gap + measure(caption)) {
        return Row(
          children: [
            title,
            SizedBox(width: gap),
            caption,
          ],
        );
      }
      if (room >= width) return Row(children: [title]);
      if (room >= titleLeast) {
        return Row(children: [Flexible(child: cut(title))]);
      }
      return const SizedBox.shrink();
    },
  );
}
