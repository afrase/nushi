part of 'controls.dart';

enum ButtonKind {
  /// The one main action of a dialog, a card or a bar: the accent's fill.
  primary,

  /// Every other action: the lifted fill, no outline (ADR 0111).
  secondary,

  /// An action beside a filled one that should stand back (an inline
  /// box's Cancel): no fill until the pointer is on it.
  quiet,

  /// One that deletes or loses something: red text on the lifted fill.
  destructive,

  /// The same beside a dialog's own Done, as Claude desktop draws it (its
  /// Allowed sites' Clear all): red text on a faint red fill.
  danger,

  /// A toggle that's on and must read so at a glance (Settings' Show
  /// rows while the settings file shows): the accent's soft fill and its
  /// ink, as [IconTap.lit].
  lit,
}

/// Keep the primary label and its key hint in [Tokens.onAccent]. If
/// lightening on hover costs too much contrast, darken halfway to the
/// pressed shade instead. Both ends are checked in contrastWarnings.
Color _primaryFill(Tokens t, ControlLook look) {
  if (look.pressed) return t.accentPressed;
  if (!look.hover) return t.accent;
  final hover = Color.alphaBlend(t.onAccent.withValues(alpha: 0.12), t.accent);
  return contrast(t.onAccent, hover) >= 4.5
      ? hover
      : Color.lerp(t.accent, t.accentPressed, 0.5)!;
}

/// A button's label and fill in its current state. A tint on a soft
/// fill can bring its own ink below AA. Adjust the ink's lightness as
/// on other tinted surfaces, keeping the distinction between hover and
/// press, including while a press waits for its action (ADR 0153).
(Color, Color?) _buttonColors(Tokens t, ButtonKind kind, ControlLook look) {
  switch (kind) {
    case ButtonKind.primary:
      return (t.onAccent, _primaryFill(t, look));
    case ButtonKind.quiet:
      return (t.text, look.hover ? _tint(t, look) : null);
    case ButtonKind.secondary:
      return _tintedPair(t, look, t.text, t.lifted);
    case ButtonKind.destructive:
      if (!look.hover) return (t.crashed, t.lifted);
      if (!look.pressed) return (t.crashed, t.crashedSoft);
      return _tintedPair(t, look, t.crashed, t.crashedSoft);
    case ButtonKind.danger:
      return _tintedPair(t, look, t.crashed, t.crashedSoft);
    case ButtonKind.lit:
      return _tintedPair(t, look, t.accentInk, t.accentSoft);
  }
}

/// [ink] on the tinted [base], kept at the resting pair's contrast up to AA.
(Color, Color) _tintedPair(Tokens t, ControlLook look, Color ink, Color base) {
  if (!look.hover) return (ink, base);
  // Use the displayed channels. Rounding a blend after choosing the
  // ink can drop a pair just below AA (Dracula dark, pressed lit).
  final fill = Color(_over(t, look, base).toARGB32());
  return (codeOn(ink, fill, background: base, floor: 4.5), fill);
}

/// The focus ring of a button of [kind]: on the accent's fill, the one
/// that stands off it.
Decoration? _ring(
  Tokens t,
  ButtonKind kind,
  ControlLook look,
  BorderRadius r,
) => kind == ButtonKind.primary
    ? accentFocusRing(t, look, radius: r)
    : focusRing(t, look, radius: r);
