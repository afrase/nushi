part of 'controls.dart';

/// A button: [label], an optional leading [icon], a shortcut [hint] after
/// the label (not on a phone). Its height, padding, type and corners are
/// its place's [ControlSize]; stretched wider than its content, the
/// content is centred.
/// [wrap]: on a phone, a long label wraps to three lines, the button
/// growing, rather than being cut; [whole]: to as many as it takes (a
/// permission's option says what it allows, down to a path's last folder).
/// [roomFor]: labels it keeps room for, so it is as wide as the
/// widest of them and its own. A press whose call runs past a moment
/// shows the app's spinner in its content's place, its size kept
/// ([Pressable], ADR 0153). With an [icon] and an empty [label], it's a
/// square of its height holding the icon alone, its words in its
/// [tooltip].
class Button extends StatelessWidget {
  const new({
    required this.label,
    required this.onPressed,
    super.key,
    this.kind = ButtonKind.secondary,
    this.icon,
    this.hint,
    this.autofocus = false,
    this.tooltip = '',
    this.menu = false,
    this.wrap = false,
    this.whole = false,
    this.focusNode,
    this.roomFor = const [],
    this.guard,
    this.runningLabel,
    this.running,
    this.held = false,
  });

  final String label;

  /// Its label while its call runs, in words ("Saving…"), shown at once
  /// in [label]'s place after a small spinner: the words alone read as a
  /// state, not as work under way. Room is kept for it, spinner and all,
  /// and for [label], so the button keeps its width as the call starts
  /// and ends (docs/design.md's Button). When it is [label] itself (a
  /// card's answer, whose words are the choice), the label stays and the
  /// spinner joins it once the call runs past [Waits.loading], as the busy
  /// look would. Either way the spinner's room is kept at rest, unseen
  /// (with its own label, half at each end of the label with its [hint]
  /// or ▾), never taken from the button's padding: a spinner always has
  /// the button's whole padding to its left.
  final String? runningLabel;

  /// Whether the call [runningLabel] names runs, when the caller says so
  /// (a form a key submits too, the daemon's restart, a button that
  /// shares its column's room with another's words): then only this
  /// shows the words. Left null, its own press's Future does.
  final bool? running;

  /// Whether, while [running], it's drawn pressed at full strength though
  /// it takes no press (no [onPressed]): what it started outlives the
  /// press's call (a schedule's Run now, whose run goes on for minutes),
  /// so it reads as working, not as off. Left false, a button [running]
  /// without a press of its own is faded as any disabled one (a form a key
  /// submitted, ADR 0153).
  final bool held;

  /// What a press does; a Future it returns is waited on ([Pressable]).
  final FutureOr<void> Function()? onPressed;

  /// [Pressable.guard]: a key that makes it one press with other controls.
  final Object? guard;
  final bool wrap;
  final bool whole;

  /// Labels it keeps room for, the widest of them and [label] setting its
  /// width: one whose label changes as it's pressed (Restart, then
  /// Restarting…) doesn't change width, and a column of buttons with
  /// different labels (a menu's Sleep and Restart) shares one width.
  final List<String> roomFor;

  /// Its focus, for a view that moves the keyboard to it; its own
  /// without one.
  final FocusNode? focusNode;
  final ButtonKind kind;
  final IconData? icon;
  final String? hint;
  final bool autofocus;
  final String tooltip;

  /// Whether it opens a menu: a ▾ after the label.
  final bool menu;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final primary = kind == ButtonKind.primary;
    final size = ControlSize.of(context);
    final touch = TouchTargets.of(context);
    final lines = !touch
        ? 1
        : whole
        ? null
        : wrap
        ? 3
        : 1;
    final wraps = lines != 1;
    final corners = BorderRadius.circular(size.radius);
    final bare = label.isEmpty && icon != null;
    // Its label kept as its running words (no icon to take the spinner).
    final ownWords = runningLabel == label && icon == null;
    final mark = size.text - 1;
    const gap = 6.0;
    // Its label, or while its call runs its running words.
    Widget text(Color fg, {required bool spinning}) {
      final style = theme.ui(fg, size: size.text, weight: FontWeight.w500);
      Widget words(String l) => Text(
        l,
        style: style,
        maxLines: lines,
        // An ellipsis with no most lines cuts the first.
        overflow: lines == null ? null : TextOverflow.ellipsis,
        textAlign: wraps ? TextAlign.center : null,
      );
      // A running label after its spinner, or (unseen) the room for both.
      Widget spun(String l, {required bool seen}) => Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox.square(
            dimension: mark,
            child: seen ? Spinner(color: fg) : null,
          ),
          const SizedBox(width: gap),
          Flexible(child: words(l)),
        ],
      );
      final shownWords = spinning ? runningLabel! : label;
      // With an icon, the spinner takes the icon's place instead.
      final shown = spinning && icon == null
          ? spun(shownWords, seen: true)
          : words(shownWords);
      // IndexedStack reserves the widest label but paints only the
      // visible one. Hidden labels stay off stage for input, assistive
      // technology and test finders.
      // Its own label as its running words, any of them may spin: as it
      // spins each keeps the spinner's room, which at rest is kept at the
      // button's ends instead (`spare`, below).
      Widget kept(String l) =>
          ownWords && spinning ? spun(l, seen: false) : words(l);
      final room = [
        for (final l in {...roomFor, if (spinning) label})
          if (l != shownWords && l != runningLabel) kept(l),
        if (runningLabel case final r? when !spinning && !ownWords)
          if (icon == null) spun(r, seen: false) else words(r),
      ];
      return room.isEmpty
          ? shown
          : IndexedStack(
              alignment: Alignment.center,
              children: [shown, ...room],
            );
    }

    return Pressable(
      onTap: onPressed,
      autofocus: autofocus,
      focusNode: focusNode,
      tooltip: tooltip,
      guard: guard,
      ownBusy: true,
      builder: (context, look) {
        // Its words show at once as the call runs, the press's effect
        // (ADR 0153): its own press's, unless the caller says when. Its
        // own label as its words: the spinner past the wait, as busy.
        final own = ownWords ? look.busy : look.running;
        final spinning = (running ?? own) && runningLabel != null;
        final drawn = held && (running ?? false) && !look.enabled
            ? _held
            : look;
        final (fg, fill) = _buttonColors(t, kind, drawn);
        final shown = text(fg, spinning: spinning);
        // Its own label as its running words, at rest: the spinner's room
        // added to both ends, around the whole content (label, key and ▾),
        // so they sit together, centred, and the width holds as it spins.
        final spare = ownWords && !spinning ? (mark + gap) / 2 : 0.0;
        return _faded(
          drawn,
          Container(
            height: wraps ? null : size.height,
            width: bare ? size.height : null,
            constraints: BoxConstraints(
              minHeight: wraps ? size.height : 0,
              minWidth: bare ? 0 : size.minWidth,
            ),
            padding: EdgeInsets.symmetric(
              horizontal: bare ? 0 : size.pad + spare,
              vertical: wraps ? 5 : 0,
            ),
            decoration: BoxDecoration(color: fill, borderRadius: corners),
            foregroundDecoration: _ring(t, kind, drawn, corners),
            // Centred when its parent stretches it (the sidebar's New chat);
            // a value picker is a MenuField, which keeps its value at the left.
            // With its words spinning, no centred spinner doubles them.
            child: busyFace(
              spinning ? _notBusy(drawn) : drawn,
              ink: fg,
              size: size.icon,
              Row(
                mainAxisSize: MainAxisSize.min,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  if (icon != null && spinning)
                    SizedBox.square(
                      dimension: size.icon,
                      child: Padding(
                        padding: const EdgeInsets.all(1),
                        child: Spinner(color: fg),
                      ),
                    )
                  else if (icon != null)
                    Icon(icon, size: size.icon, color: fg),
                  if (!bare) ...[
                    if (icon != null) const SizedBox(width: 6),
                    Flexible(
                      child: switch (hint) {
                        // Its key gives way to its label.
                        final hint? when !touch => GivesWay(
                          lead: shown,
                          extra: keyHint(
                            context,
                            hint,
                            color: primary ? t.onAccent : t.textMuted,
                          ),
                        ),
                        _ => shown,
                      },
                    ),
                  ],
                  if (menu) ...[
                    const SizedBox(width: 3),
                    Icon(Icons.keyboard_arrow_down, size: 15, color: fg),
                  ],
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

/// A [Button.held] button's look while it runs: pressed and running, at
/// full strength, out of the keyboard's and the pointer's reach.
const ControlLook _held = (
  hover: true,
  focus: false,
  pressed: true,
  enabled: true,
  running: true,
  busy: false,
);

/// [look] without its busy: a button whose running words spin shows no
/// centred spinner over them.
ControlLook _notBusy(ControlLook look) => (
  hover: look.hover,
  focus: look.focus,
  pressed: look.pressed,
  enabled: look.enabled,
  running: look.running,
  busy: false,
);

/// A row-wide action on the window's background or a pane (the sidebar's
/// New chat, ADR 0111): a card's fill and no outline, taller than a
/// [Button], [icon] and [label] at its start and its shortcut [hint] as a
/// key's cap at its end.
class WideButton extends StatelessWidget {
  const new({
    required this.label,
    required this.onPressed,
    super.key,
    this.icon,
    this.hint,
  });

  final String label;
  final VoidCallback? onPressed;
  final IconData? icon;
  final String? hint;

  static const height = 38.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    // Its corners are its height's share, as every control's (ADR 0122).
    final corners = BorderRadius.circular(ControlSize.radiusFor(height));
    return Pressable(
      onTap: onPressed,
      builder: (context, look) => _faded(
        look,
        Container(
          height: height,
          padding: const EdgeInsets.only(left: 12, right: 8),
          decoration: BoxDecoration(
            color: _over(t, look, t.raised),
            borderRadius: corners,
          ),
          foregroundDecoration: focusRing(t, look, radius: corners),
          child: Row(
            children: [
              if (icon != null) ...[
                Icon(icon, size: 16, color: t.text),
                const SizedBox(width: 8),
              ],
              Expanded(
                // Its key gives way to its label.
                child: GivesWay(
                  fill: true,
                  gap: hint?.isNotEmpty ?? false ? 8 : 0,
                  lead: Text(
                    label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.ui(t.text, weight: FontWeight.w500),
                  ),
                  extra: KeyCap(hint ?? ''),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Send to agent's button, wherever something goes into the chat's box
/// as a reply card (Send, Fix checks, Address, Send all): its arrow and
/// [label] on the accent's fill, as a primary [Button]. Every one looks
/// alike; a tint read as a disabled button (2026-11-09), so
/// only one that can't be pressed is faded.
class SendButton extends StatelessWidget {
  const new({
    required this.label,
    required this.onPressed,
    super.key,
    this.tooltip = '',
  });

  final String label;
  final VoidCallback? onPressed;
  final String tooltip;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final size = ControlSize.of(context);
    final corners = BorderRadius.circular(size.radius);
    return Pressable(
      onTap: onPressed,
      tooltip: tooltip,
      builder: (context, look) => _faded(
        look,
        Container(
          height: size.height,
          padding: EdgeInsets.fromLTRB(size.pad - 3, 0, size.pad - 1, 0),
          decoration: BoxDecoration(
            color: _primaryFill(t, look),
            borderRadius: corners,
          ),
          foregroundDecoration: accentFocusRing(t, look, radius: corners),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.subdirectory_arrow_right, size: 14, color: t.onAccent),
              const SizedBox(width: 5),
              Flexible(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.ui(
                    t.onAccent,
                    size: size.text,
                    weight: FontWeight.w500,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
