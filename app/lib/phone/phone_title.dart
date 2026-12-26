import 'dart:math' as math;

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Part of what a screen's title is of: its icon, its words, and what
/// VoiceOver calls it ("Branch").
typedef TitleDetail = ({IconData icon, String words, String label});

/// A chat's title on the phone, in the middle of its bar: the title over
/// what it's [under], small and quiet, each on one line. Where the screen
/// is short (a phone on its side, or a small one with the keyboard up) it
/// is one line: beside each other where that's wide enough, else the title
/// alone. What's cut is whole in the chat's ⋯.
class PhoneTitle extends StatelessWidget {
  const new(this.title, {required this.under, required this.short, super.key});

  final String title;
  final List<TitleDetail> under;

  /// Whether it's one line ([shortOn]).
  final bool short;

  /// Below this height a phone is on its side.
  static const shortHeight = 500.0;

  /// Below this height over the keyboard, for text at its own size, the
  /// title has one line.
  static const _oneLine = 320.0;

  /// The width from which one line holds both.
  static const wide = 500.0;

  static const _size = 17.0;
  static const _small = 13.0;

  /// Whether the screen is short. [context] is one above the screen's
  /// Scaffold, whose body has the keyboard taken out.
  static bool shortOn(BuildContext context) {
    final mq = MediaQuery.of(context);
    final left = mq.size.height - mq.viewInsets.bottom;
    return mq.size.height < shortHeight ||
        left / mq.textScaler.scale(1) < _oneLine;
  }

  /// Its bar's height: its lines at the text's size, no less than a
  /// finger's target, and a little more where there's room.
  double height(BuildContext context) {
    final scale = MediaQuery.textScalerOf(context).scale(1);
    final line = _style(context).height! * scale;
    return math.max(
      short ? 44 : 52,
      (short || under.isEmpty ? _size * line + 8 : (_size + _small) * line + 10)
          .ceilToDouble(),
    );
  }

  static TextStyle _style(BuildContext context) {
    final theme = NushiTheme.of(context);
    return theme.ui(theme.t.text, size: _size, weight: FontWeight.w600);
  }

  @override
  Widget build(BuildContext context) {
    final name = Semantics(
      header: true,
      child: Text(
        title,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        textAlign: TextAlign.center,
        style: _style(context),
      ),
    );
    if (under.isEmpty) return name;
    if (!short) {
      return Column(
        mainAxisSize: MainAxisSize.min,
        children: [name, _details(context)],
      );
    }
    if (MediaQuery.sizeOf(context).width < wide) return name;
    return Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 12,
      children: [
        Flexible(flex: 2, child: name),
        Flexible(child: _details(context)),
      ],
    );
  }

  /// [under] in one text, so the first is whole and the last is cut.
  Widget _details(BuildContext context) {
    final theme = NushiTheme.of(context);
    final ink = theme.t.textSecondary;
    return Text.rich(
      TextSpan(
        children: [
          for (final (i, d) in under.indexed) ...[
            WidgetSpan(
              alignment: PlaceholderAlignment.middle,
              child: Padding(
                padding: i == 0
                    ? const EdgeInsets.only(right: 4)
                    : const EdgeInsets.only(left: 10, right: 4),
                child: Icon(
                  d.icon,
                  // Laid out in the text, which is scaled already.
                  size: 14,
                  color: ink,
                  semanticLabel: d.label,
                ),
              ),
            ),
            TextSpan(text: d.words),
          ],
        ],
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      textAlign: TextAlign.center,
      style: theme.ui(ink),
    );
  }
}
