import 'dart:async' show FutureOr;
import 'dart:math' as math;

import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/composer_parts.dart' show takesQuestionBack;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// What can be done, on a phone, with what's written while a turn runs.
enum PhoneWay {
  /// It ends the turn, and goes.
  now('Stop and send'),

  /// It waits for the agent's next chance.
  queue('Queue'),

  /// It goes in place of an answer to the agent's question.
  instead('Send instead');

  new(this.label);

  final String label;

  /// What [chat] offers for something [written].
  static List<PhoneWay> of(ChatState chat, {required bool written}) => [
    if (written && chat.busy) ...[
      if (chat.started != null) now,
      if (takesQuestionBack(chat)) instead else queue,
    ],
  ];

  /// Its button, which [onGo] does.
  Button button(FutureOr<void> Function(PhoneWay way) onGo) => Button(
    label: label,
    kind: this == now ? ButtonKind.secondary : ButtonKind.primary,
    onPressed: () => onGo(this),
  );
}

/// The [ways] in words, across the box's foot: equal shares where each
/// label fits its own, else each as its label needs, or one over another
/// where they don't fit in a line. Where there's little room ([tight]),
/// large text is as large as fits a line, down to its own size. Each keeps
/// its button, and so a press on it, as others come and go beside it.
class PhoneWays extends StatelessWidget {
  const new(this.ways, {required this.onGo, this.tight = false, super.key});

  final List<PhoneWay> ways;
  final FutureOr<void> Function(PhoneWay way) onGo;
  final bool tight;

  /// The room over them.
  static const gap = 6.0;

  static const _between = 8.0;
  static const ControlSize _size = ControlSize.touch;

  /// How wide [ways] are in all at [scaler], but for the room at their ends.
  static double _words(
    BuildContext context,
    Iterable<PhoneWay> ways,
    ControlSize size,
    TextScaler scaler,
  ) {
    final theme = NushiTheme.of(context);
    // As the button's Text has it, with what that takes from around it.
    final style = DefaultTextStyle.of(context).style.merge(
      theme.ui(
        theme.t.text,
        size: size.text,
        weight: MediaQuery.boldTextOf(context) ? .bold : .w500,
      ),
    );
    var all = 0.0;
    for (final way in ways) {
      final text = TextPainter(
        text: TextSpan(text: way.label, style: style),
        textDirection: Directionality.of(context),
        textScaler: scaler,
      )..layout();
      all += text.width.ceilToDouble();
      text.dispose();
    }
    return all;
  }

  /// The scale of [ways]' text where they stand beside what's written, with
  /// [room] for them and the [least] of it; null where they don't fit. No
  /// larger than their height holds, and where there's little room
  /// ([tight]) as large as leaves the text its own.
  static TextScaler? beside(
    BuildContext context,
    List<PhoneWay> ways,
    double room, {
    required double least,
    required bool tight,
  }) {
    const size = ControlSize.large;
    if (ways.isEmpty) return null;
    // One alone stands where the two would, and stays as the other comes.
    final both = {PhoneWay.now, ...ways};
    final own = MediaQuery.textScalerOf(context).scale(1);
    final most = math.min(own, size.height / (size.text * 1.4));
    final ends = (2 * size.pad + 1 + _between) * both.length;
    final fits =
        (room - least - ends) / _words(context, both, size, .noScaling);
    if (fits >= most) return TextScaler.linear(most);
    return tight && fits >= 1 ? TextScaler.linear(fits) : null;
  }

  /// How [ways] stand across [width]: their text's scale, the width each
  /// needs, and whether they're one over another.
  static ({TextScaler scaler, List<double> need, bool stacked}) _fit(
    BuildContext context,
    List<PhoneWay> ways,
    double width, {
    required bool tight,
  }) {
    final own = MediaQuery.textScalerOf(context);
    final pads = 2 * _size.pad + 1;
    final room = width - _between * (ways.length - 1);
    var scaler = own;
    if (tight && ways.isNotEmpty) {
      final plain = _words(context, ways, _size, .noScaling);
      final fits = (room - (pads + 1) * ways.length) / plain;
      if (fits >= 1 && fits < own.scale(1)) scaler = TextScaler.linear(fits);
    }
    final need = [
      for (final w in ways) _words(context, [w], _size, scaler) + pads,
    ];
    return (
      scaler: scaler,
      need: need,
      stacked: need.fold(0.0, (a, b) => a + b) > room,
    );
  }

  /// How high [ways] are across [width].
  static double height(
    BuildContext context,
    List<PhoneWay> ways,
    double width, {
    required bool tight,
  }) {
    final lines = _fit(context, ways, width, tight: tight).stacked
        ? ways.length
        : 1;
    return lines * _size.height + (lines - 1) * _between;
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final (:scaler, :need, :stacked) = _fit(
        context,
        ways,
        box.maxWidth,
        tight: tight,
      );
      final room = box.maxWidth - _between * (ways.length - 1);
      final even = need.every((n) => n <= room / ways.length);
      return MediaQuery(
        data: MediaQuery.of(context).copyWith(textScaler: scaler),
        child: ControlScale(
          size: _size,
          child: stacked
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: _between,
                  children: [
                    for (final w in ways)
                      KeyedSubtree(key: ValueKey(w), child: w.button(onGo)),
                  ],
                )
              : Row(
                  spacing: _between,
                  children: [
                    for (final (i, w) in ways.indexed)
                      Expanded(
                        key: ValueKey(w),
                        flex: even ? 1 : need[i].round(),
                        child: w.button(onGo),
                      ),
                  ],
                ),
        ),
      );
    },
  );
}
