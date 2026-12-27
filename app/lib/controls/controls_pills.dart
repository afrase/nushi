part of 'controls.dart';

/// A pill-shaped button on a card (ADR 0111): [label], an optional leading
/// [icon], on the card's lifted fill, no outline. In the composer's row
/// (Queue, Stop and send); [small], in a tool call's row (Preview, Open),
/// where [on] fills it with the accent's soft tint while what it opens is
/// the one open. Busy, the spinner takes its content's place
/// ([busyFace], ADR 0153). [done] makes it a pill pressed once for good
/// (an assistant's offer sent, a missed run run).
class PillButton extends StatelessWidget {
  const new({
    required this.label,
    required this.onPressed,
    super.key,
    this.icon,
    this.tooltip = '',
    this.small = false,
    this.on = false,
    this.done,
    this.lines = 1,
  });

  final String label;

  /// What a press does; a Future it returns is waited on ([Pressable]).
  final FutureOr<void> Function()? onPressed;

  final IconData? icon;
  final String tooltip;
  final bool small;
  final bool on;

  /// Set for a pill that is pressed once for good: true, it's on the
  /// accent's fill with a check before its label, at full strength and
  /// taking no press; false, its ends keep the check's room, so it is as
  /// wide either way and nothing beside it moves as it's pressed. Null
  /// for any other pill. It takes no [icon].
  final bool? done;

  /// The most lines its label wraps to before it is cut (an offer's
  /// words, read whole before they're sent); past one, the pill grows
  /// from its height to hold them.
  final int lines;

  /// The composer's row's height: its pills, pickers and round buttons.
  static const height = 32.0;

  /// A [small] pill's height.
  static const smallHeight = 24.0;

  /// Whether [label] fits whole, in at most [lines] lines, in a pill no
  /// wider than [width] with no icon and no [done] state: words that
  /// don't fit are cut, so a caller that must show them whole (an offer)
  /// draws them otherwise. A pixel is kept spare for the rounding between
  /// this measure and the pill's own.
  static bool fits(
    BuildContext context,
    String label,
    double width, {
    required int lines,
  }) {
    final theme = NushiTheme.of(context);
    const room = 2 * 12.0 + 1; // its pads
    final painter = TextPainter(
      text: TextSpan(
        text: label,
        style: theme.ui(theme.t.text, size: 13, weight: FontWeight.w500),
      ),
      textDirection: Directionality.of(context),
      textScaler: MediaQuery.textScalerOf(context),
      maxLines: lines,
    )..layout(maxWidth: (width - room).clamp(0, double.infinity));
    final fit = !painter.didExceedMaxLines;
    painter.dispose();
    return fit;
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final finished = done ?? false;
    final baseInk = finished
        ? t.onAccent
        : on
        ? t.accentInk
        : t.text;
    final baseFill = finished
        ? t.accent
        : on
        ? t.accentSoft
        : t.lifted;
    final round = BorderRadius.circular(NushiTheme.pill);
    final mark = small ? 13.0 : 15.0;
    final gap = small ? 5.0 : 6.0;
    final pad = small ? 10.0 : 12.0;
    // Not done yet, its ends hold the check's room.
    final lent = done == false ? (mark + gap) / 2 : 0.0;
    final shownIcon = finished ? Icons.check : icon;
    return Pressable(
      onTap: finished ? null : onPressed,
      tooltip: tooltip,
      ownBusy: true,
      builder: (context, look) {
        final (fg, fill) = _tintedPair(t, look, baseInk, baseFill);
        final tall = small ? smallHeight : height;
        final box = Container(
          height: lines > 1 ? null : tall,
          constraints: lines > 1 ? BoxConstraints(minHeight: tall) : null,
          padding: EdgeInsets.symmetric(
            horizontal: pad + lent,
            vertical: lines > 1 ? 6 : 0,
          ),
          decoration: BoxDecoration(color: fill, borderRadius: round),
          foregroundDecoration: focusRing(t, look, radius: round),
          child: busyFace(
            look,
            ink: fg,
            size: small ? 12 : 14,
            Row(
              mainAxisSize: MainAxisSize.min,
              spacing: gap,
              children: [
                if (shownIcon != null)
                  Icon(
                    shownIcon,
                    size: mark,
                    color: on || finished ? fg : t.textSecondary,
                  ),
                Flexible(
                  child: Text(
                    label,
                    maxLines: lines,
                    overflow: TextOverflow.ellipsis,
                    style: theme.ui(
                      fg,
                      size: small ? 12 : 13,
                      weight: FontWeight.w500,
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
        // Done is a state, not off: at full strength.
        return finished ? box : _faded(look, box);
      },
    );
  }
}

/// What a [RoundButton] is for, which says its fill.
enum RoundKind {
  /// One more thing to do (the composer's +, a pill's action without its
  /// words): the card's lifted fill.
  plain,

  /// The one main action (Send): the accent's fill.
  primary,
}

/// A round icon button on a card (ADR 0111), [PillButton.height] across:
/// [glyph] draws its mark in the color its [kind] gives; busy, the
/// spinner in its place.
class RoundButton extends StatelessWidget {
  const new({
    required this.glyph,
    required this.tooltip,
    required this.onPressed,
    super.key,
    this.kind = RoundKind.plain,
  });

  final Widget Function(Color color) glyph;
  final String tooltip;

  /// What a press does; a Future it returns is waited on ([Pressable]).
  final FutureOr<void> Function()? onPressed;

  final RoundKind kind;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final (fill, fg) = switch (kind) {
      RoundKind.plain => (t.lifted, t.text),
      RoundKind.primary => (t.accent, t.onAccent),
    };
    final round = BorderRadius.circular(NushiTheme.pill);
    return Pressable(
      onTap: onPressed,
      tooltip: tooltip,
      ownBusy: true,
      builder: (context, look) => _faded(
        look,
        Container(
          width: PillButton.height,
          height: PillButton.height,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: look.pressed && kind == RoundKind.primary
                ? t.accentPressed
                : _over(t, look, fill),
            borderRadius: round,
          ),
          foregroundDecoration: kind == RoundKind.primary
              ? accentFocusRing(t, look, radius: round)
              : focusRing(t, look, radius: round),
          child: busyFace(look, ink: fg, size: 16, glyph(fg)),
        ),
      ),
    );
  }
}

/// What a [NotePill] says by its colours: a state's ink on its soft fill
/// (`docs/design.md`'s States), or [quiet], a state that asks for nothing.
enum NoteTone {
  quiet,
  accent,
  done,
  needs,
  crashed,

  /// GitHub's green: an open pull request or issue, a thread resolved.
  githubGood,

  /// GitHub's violet: a merged pull request, an issue closed as done.
  subagent,

  /// Grey: a draft, an issue closed as not planned.
  muted,

  /// The accent's solid fill under its ink (`onAccent`): a mark that must
  /// never pass for what's around it, as the pill heading a message
  /// another chat's agent sent on the user's own bubble (ADR 0170).
  solid,
}

/// A short note in a pill, as `PhasePill` draws a chat's state: [label] in
/// its [tone]'s ink on that ink's soft fill, never a faint word. With
/// [onTap] it's a button (the hover and press tints, the focus ring, the
/// hand) and [trailing] says where it goes; [tip] is its tooltip; [icon],
/// given, leads it in the same ink, or while [busy] (a state on its way:
/// an MCP server's "Checking…") a small spinner does. A file's change
/// marks' word on the Files pane's path row (ADR 0131); a diff's sent
/// comments whose lines changed (`SentComments`). [body], at the body's
/// size, heads what it marks (another chat's message, ADR 0170).
class NotePill extends StatelessWidget {
  const new(
    this.label, {
    super.key,
    this.tone = NoteTone.quiet,
    this.onTap,
    this.tip = '',
    this.trailing,
    this.icon,
    this.busy = false,
    this.small = false,
    this.body = false,
  });

  final String label;
  final IconData? icon;
  final bool busy;
  final NoteTone tone;

  /// Beside a small heading (a Settings group's title): [smallHeight]
  /// high, its word a size down, so it reads as the heading's note and
  /// keeps clear of what's under it.
  final bool small;

  /// [bodyHeight] high, its words at the body's size (13).
  final bool body;
  final VoidCallback? onTap;
  final String tip;
  final IconData? trailing;

  /// Its height.
  static const height = 22.0;

  /// A [small] one's height.
  static const smallHeight = 18.0;

  /// A [body] one's height.
  static const bodyHeight = 24.0;

  /// [tone]'s ink and fill.
  static (Color, Color) colors(Tokens t, NoteTone tone) => switch (tone) {
    NoteTone.quiet => (t.textSecondary, t.raised),
    NoteTone.accent => (t.accentInk, t.accentSoft),
    NoteTone.done => (t.done, t.doneSoft),
    NoteTone.githubGood => (t.githubGood, t.githubGoodSoft),
    NoteTone.needs => (t.needs, t.needsSoft),
    NoteTone.crashed => (t.crashed, t.crashedSoft),
    NoteTone.subagent => (t.subagentAccent, t.subagentTint),
    NoteTone.muted => (t.textMuted, t.selected),
    NoteTone.solid => (t.onAccent, t.accent),
  };

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final (baseInk, baseFill) = colors(t, tone);
    final round = BorderRadius.circular(NushiTheme.pill);
    Widget pill(ControlLook? look, Color ink, Color fill) => Container(
      height: small
          ? smallHeight
          : body
          ? bodyHeight
          : height,
      padding: EdgeInsets.only(
        left: (icon == null && !busy ? 9 : 7) - (small ? 2 : 0),
        right: (trailing == null ? 9 : 5) - (small ? 2 : 0),
      ),
      decoration: BoxDecoration(color: fill, borderRadius: round),
      foregroundDecoration: look == null
          ? null
          : focusRing(t, look, radius: round),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 2,
        children: [
          if (busy) ...[
            BusySpinner(color: ink),
            const SizedBox(width: 3),
          ] else if (icon case final lead?) ...[
            Icon(lead, size: body ? 14 : 13, color: ink),
            const SizedBox(width: 2),
          ],
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              softWrap: false,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(
                ink,
                size: small
                    ? 11
                    : body
                    ? 13
                    : 12,
                weight: FontWeight.w600,
              ),
            ),
          ),
          if (trailing case final icon?) Icon(icon, size: 14, color: ink),
        ],
      ),
    );
    if (onTap == null) {
      final plain = pill(null, baseInk, baseFill);
      return tip.isEmpty ? plain : tooltip(context, tip, plain);
    }
    return Pressable(
      onTap: onTap,
      tooltip: tip,
      builder: (_, look) {
        final (ink, fill) = tone == NoteTone.solid
            ? (baseInk, _primaryFill(t, look))
            : _tintedPair(t, look, baseInk, baseFill);
        return pill(look, ink, fill);
      },
    );
  }
}
