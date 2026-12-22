import 'package:flutter/widgets.dart';

import 'package:nushi/theme/theme.dart';

/// `+3 −1`: the lines a change added in green and removed in red, in the
/// code font at [size], a space between. [zeros] false leaves each count
/// out when it's 0; [muted] draws both in the muted ink (a worktree that's
/// gone); [github] draws the added in GitHub's green, beside its states;
/// [lead] goes before the first one shown.
List<TextSpan> lineCountSpans(
  NushiTheme theme,
  int added,
  int removed, {
  double size = 11,
  bool zeros = true,
  bool muted = false,
  bool github = false,
  String lead = '',
}) {
  final t = theme.t;
  final parts = [
    if (zeros || added > 0)
      ('+$added', muted ? t.textMuted : (github ? t.githubGood : t.done)),
    if (zeros || removed > 0) ('−$removed', muted ? t.textMuted : t.crashed),
  ];
  return [
    for (final (i, (text, ink)) in parts.indexed)
      TextSpan(
        text: '${i == 0 ? lead : ' '}$text',
        style: theme.code(ink, size: size),
      ),
  ];
}

/// [lineCountSpans] as a widget, on one line: cut off where there's no
/// room (a narrow Changes bar with Send to agent), never a digit a line.
class LineCounts extends StatelessWidget {
  const new(
    this.added,
    this.removed, {
    super.key,
    this.size = 11,
    this.zeros = true,
    this.github = false,
    this.lead = '',
  });

  final int added;
  final int removed;
  final double size;
  final bool zeros;
  final bool github;
  final String lead;

  @override
  Widget build(BuildContext context) => Text.rich(
    TextSpan(
      children: lineCountSpans(
        NushiTheme.of(context),
        added,
        removed,
        size: size,
        zeros: zeros,
        github: github,
        lead: lead,
      ),
    ),
    maxLines: 1,
    softWrap: false,
    overflow: TextOverflow.clip,
  );
}
