import 'dart:async' show FutureOr;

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

  /// How [ways] stand across [width]: their text's scale, the width each
  /// needs, and whether they're one over another.
  static ({TextScaler scaler, List<double> need, bool stacked}) _fit(
    BuildContext context,
    List<PhoneWay> ways,
    double width, {
    required bool tight,
  }) {
    final theme = NushiTheme.of(context);
    final own = MediaQuery.textScalerOf(context);
    // As the button's Text has it, with what that takes from around it.
    final style = DefaultTextStyle.of(context).style.merge(
      theme.ui(
        theme.t.text,
        size: _size.text,
        weight: MediaQuery.boldTextOf(context) ? .bold : .w500,
      ),
    );
    double words(PhoneWay way, TextScaler scaler) {
      final text = TextPainter(
        text: TextSpan(text: way.label, style: style),
        textDirection: Directionality.of(context),
        textScaler: scaler,
      )..layout();
      final wide = text.width;
      text.dispose();
      return wide.ceilToDouble();
    }

    final pads = 2 * _size.pad + 1;
    final room = width - _between * (ways.length - 1);
    var scaler = own;
    if (tight && ways.isNotEmpty) {
      final plain = ways.fold(0.0, (a, w) => a + words(w, .noScaling));
      final fits = (room - (pads + 1) * ways.length) / plain;
      if (fits >= 1 && fits < own.scale(1)) scaler = TextScaler.linear(fits);
    }
    final need = [for (final w in ways) words(w, scaler) + pads];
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
