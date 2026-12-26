import 'dart:async' show FutureOr;
import 'dart:math' as math;

import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/phone/phone_title.dart';
import 'package:nushi/theme/theme.dart';

/// The phone's touch target: 44 points, as iOS asks.
const touch = 44.0;

/// Below this height above the keyboard, a screen drops its bar; one with a
/// composer below more in large text.
const crampedHeight = 200.0;

/// The phone's text at its own size, over the Mac's.
const _phoneScale = 1.15;

/// Below this height (a phone on its side) a home screen's large title
/// ([PhoneScreen.large]) is a bar's again: the list needs the room.
const double _shortHeight = PhoneTitle.shortHeight;

/// The height, for text at its own size, from which a screen keeps the
/// bars over it (the link's, an old daemon's) whole: any upright iPhone,
/// and most with the keyboard up.
const _roomyHeight = 400.0;

/// Whether what the keyboard leaves of the screen has room for its bars at
/// the text's size. Read above the screen's own Scaffold, whose body has
/// the keyboard taken out.
bool phoneRoomy(BuildContext context) {
  final mq = MediaQuery.of(context);
  final height = mq.size.height - mq.viewInsets.bottom;
  return height / mq.textScaler.scale(1) >= _roomyHeight;
}

/// The phone's text: larger than the Mac's.
TextStyle phoneText(
  BuildContext context, {
  Color? color,
  double size = 16,
  FontWeight? weight,
}) {
  final theme = NushiTheme.of(context);
  return theme.ui(color ?? theme.t.text, size: size, weight: weight);
}

/// A screen: a bar with a title, a back button when it can go back, and
/// [actions]; the body inside the safe area (notch and home indicator).
class PhoneScreen extends StatelessWidget {
  const new({
    required this.title,
    required this.body,
    super.key,
    this.actions = const [],
    this.bottom,
    this.large = false,
    this.under,
  });

  final String title;

  /// What [title] is of, under it, both then centred in the bar
  /// ([PhoneTitle]); null for a title alone, by the back button.
  final List<TitleDetail>? under;

  /// Whether [title] is the app's own heading, large and with no line
  /// under it (the chats), rather than a bar over what was opened.
  final bool large;
  final Widget body;
  final List<Widget> actions;

  /// Below the body, above the home indicator (a composer), given the
  /// height it shares with the body.
  final Widget Function(double room)? bottom;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    // This screen's own route, not the navigator's stack: the root built
    // while another screen was on top would keep a back button after it
    // went (the chats showed one on the iPhone).
    final back = !(ModalRoute.of(context)?.isFirst ?? true);
    // With the keyboard up in landscape (or in a browser's tab, under its
    // bars) there may be room for little more than the field being typed
    // in: the bar goes, so that field shows.
    final mq = MediaQuery.of(context);
    final cramped =
        mq.viewInsets.bottom > 0 &&
        mq.size.height - mq.viewInsets.bottom <
            crampedHeight *
                // Larger text leaves a composer and what it's about less.
                (bottom == null
                    ? 1
                    : math.max(1, mq.textScaler.scale(1) / _phoneScale));
    final big = large && mq.size.height >= _shortHeight;
    // Read here: the Scaffold's body has the keyboard taken out.
    final short = PhoneTitle.shortOn(context);
    return Scaffold(
      backgroundColor: t.base,
      body: SafeArea(
        bottom: bottom == null,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (!cramped)
              DecoratedBox(
                decoration: BoxDecoration(
                  border: big
                      ? null
                      : Border(bottom: BorderSide(color: t.line)),
                ),
                child: _bar(context, back: back, big: big, short: short),
              ),
            // Keyed: the bar above and [bottom] can both come or go in one
            // step (the keyboard, on its side), and unkeyed the body would
            // be built anew, its scroll and its field's focus gone.
            Expanded(
              key: const ValueKey(#rest),
              child: LayoutBuilder(
                builder: (context, box) => Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(key: const ValueKey(#body), child: body),
                    // A composer taller than the strip left (a reply's card
                    // and the field, over the keyboard in landscape)
                    // scrolls, its field at the bottom.
                    if (bottom case final b?)
                      ConstrainedBox(
                        key: const ValueKey(#bottom),
                        constraints: BoxConstraints(maxHeight: box.maxHeight),
                        child: SingleChildScrollView(
                          reverse: true,
                          child: SafeArea(
                            top: false,
                            child: b(
                              box.maxHeight -
                                  MediaQuery.paddingOf(context).bottom,
                            ),
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _bar(
    BuildContext context, {
    required bool back,
    required bool big,
    required bool short,
  }) {
    final backTo = PhoneIcon(
      Icons.arrow_back_ios_new,
      label: 'Back',
      onTap: () => Navigator.of(context).maybePop(),
    );
    if (under case final under?) {
      final heading = PhoneTitle(title, under: under, short: short);
      return SizedBox(
        height: heading.height(context),
        // In the middle of the screen where it fits there, else of the room
        // the buttons leave it.
        child: NavigationToolbar(
          middleSpacing: 4,
          leading: back ? Center(widthFactor: 1, child: backTo) : null,
          middle: heading,
          trailing: Row(
            mainAxisSize: MainAxisSize.min,
            children: [...actions, const SizedBox(width: 4)],
          ),
        ),
      );
    }
    return ConstrainedBox(
      constraints: big
          ? const BoxConstraints(minHeight: touch + 20)
          : const BoxConstraints.tightFor(height: touch + 8),
      child: Row(
        children: [
          if (back) backTo else const SizedBox(width: 16),
          Expanded(
            child: Text(
              title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: phoneText(
                context,
                size: big ? 26 : 17,
                weight: FontWeight.w600,
              ),
            ),
          ),
          ...actions,
          const SizedBox(width: 4),
        ],
      ),
    );
  }
}

/// An icon button with a 44-point target: [Pressable]'s focus ring and
/// press, a round tint behind the icon under the finger.
class PhoneIcon extends StatelessWidget {
  const new(this.icon, {required this.label, required this.onTap, super.key});

  final IconData icon;
  final String label;

  /// What a press does; a Future it returns is waited on, the spinner in
  /// the icon's place meanwhile ([Pressable], ADR 0153).
  final FutureOr<void> Function()? onTap;

  /// The round tint's size, inside the target.
  static const _tint = 36.0;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final round = BorderRadius.circular(NushiTheme.pill);
    return Semantics(
      label: label,
      child: Pressable(
        onTap: onTap,
        ownBusy: true,
        builder: (context, look) => SizedBox.square(
          dimension: touch,
          child: Center(
            child: Container(
              width: _tint,
              height: _tint,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: look.pressed
                    ? t.pressed
                    : look.hover
                    ? t.hover
                    : null,
                borderRadius: round,
              ),
              foregroundDecoration: focusRing(t, look, radius: round),
              child: busyFace(
                look,
                ink: t.text,
                size: 18,
                Icon(
                  icon,
                  size: 20,
                  color: onTap == null ? t.textMuted : t.text,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// An action in a line of the phone's text (Try again, Reload, New chat
/// here): [LinkText] at the phone's size, a button's room either side,
/// and a 44-point target ([TouchTargets]).
class PhoneLink extends StatelessWidget {
  const new(this.label, {required this.onTap, super.key});

  final String label;

  /// What a press does; a Future it returns is waited on ([LinkText]).
  final FutureOr<void> Function()? onTap;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 12),
    child: LinkText(label, size: 14, onTap: onTap),
  );
}

/// A full-width button, a finger's height: a [Button] at
/// [ControlSize.touch] (ADR 0122), so its fill, ink, press, corners and
/// faded look are a button's (ADR 0111): [primary] on the accent,
/// [destructive] in red, any other on a button's own fill. A long label
/// wraps and the button grows, so a workflow's name in Stop Workflow
/// isn't cut.
class PhoneButton extends StatelessWidget {
  const new(
    this.label, {
    required this.onTap,
    super.key,
    this.primary = false,
    this.destructive = false,
  });

  final String label;

  /// What a press does; a Future it returns is waited on ([Button]).
  final FutureOr<void> Function()? onTap;
  final bool primary;
  final bool destructive;

  @override
  Widget build(BuildContext context) => ControlScale(
    size: ControlSize.touch,
    child: Button(
      label: label,
      onPressed: onTap,
      wrap: true,
      kind: primary
          ? ButtonKind.primary
          : destructive
          ? ButtonKind.destructive
          : ButtonKind.secondary,
    ),
  );
}

/// A list's row, the list's whole width and at least [minHeight] tall,
/// its [child] inset 16 at the sides and [vertical] above and below.
/// Full-bleed, so square: a finger on it tints it at once ([Tap]).
class PhoneRow extends StatelessWidget {
  const new({
    required this.onTap,
    required this.child,
    super.key,
    this.minHeight = touch + 8,
    this.vertical = 8,
  });

  /// What a press does; a Future it returns is waited on ([Tap]).
  final FutureOr<void> Function()? onTap;
  final Widget child;
  final double minHeight;
  final double vertical;

  @override
  Widget build(BuildContext context) => Tap(
    onTap: onTap,
    radius: 0,
    child: ConstrainedBox(
      constraints: BoxConstraints(minHeight: minHeight),
      child: Padding(
        padding: EdgeInsets.symmetric(horizontal: 16, vertical: vertical),
        child: child,
      ),
    ),
  );
}

/// A section's heading in a list.
class PhoneHeading extends StatelessWidget {
  const new(this.text, {super.key, this.detail = ''});

  final String text;
  final String detail;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 18, 16, 6),
      child: Text.rich(
        TextSpan(
          children: [
            TextSpan(
              text: text,
              style: phoneText(
                context,
                color: t.textSecondary,
                size: 13,
                weight: FontWeight.w600,
              ),
            ),
            if (detail.isNotEmpty)
              TextSpan(
                text: '  $detail',
                style: phoneText(context, color: t.textMuted, size: 13),
              ),
          ],
        ),
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
    );
  }
}

/// A small spinner, for what's on its way: 16 square under any parent,
/// as `BusySpinner` is.
class PhoneSpinner extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => Center(
    widthFactor: 1,
    heightFactor: 1,
    child: SizedBox.square(
      dimension: 16,
      // design: the phone's own spinner, PhoneSpinner, made here
      child: Spinner(
        strokeWidth: 2,
        color: NushiTheme.of(context).t.textSecondary,
      ),
    ),
  );
}
