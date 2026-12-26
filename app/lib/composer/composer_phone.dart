import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/composer_parts.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/grow.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The phone's box, inside its card: the + and what sends or stops at the
/// ends of the text, each a finger's target by its last line. At the end
/// is Send, faint till there is something to send, or Stop while a turn
/// runs. Something written meanwhile has its two ways to go in words,
/// under the text or, where the box is wide (a phone on its side, its
/// keyboard up), beside it: Queue ("Send instead" where it takes the
/// agent's question back), and Stop and send, which ends the turn. The
/// field stays where it is in the tree as they come and go, so it keeps
/// the keyboard.
class PhoneBox extends StatelessWidget {
  const new(
    this.chat,
    this.daemon, {
    required this.plus,
    required this.field,
    required this.written,
    required this.width,
    required this.pop,
    required this.needsModel,
    required this.onSend,
    super.key,
  });

  final ChatState chat;
  final Daemon daemon;
  final Widget plus;
  final Widget field;

  /// Whether there is something to send.
  final bool written;

  /// The box's width.
  final double width;

  /// Whether a button coming pops in.
  final bool pop;

  /// Whether a model has to be picked first: Send opens the models.
  final bool needsModel;

  /// Sends the box's message; `now` stops the turn first.
  final Future<void> Function({bool now}) onSend;

  /// The narrowest box, for text at its own size, with the words of what's
  /// written beside it.
  static const _besideFrom = 520.0;

  /// The text's size.
  static const textSize = 14.0;

  /// A line of the box: a finger's height, or the text's where it's
  /// larger. The buttons are centred on one, the last.
  static double lineHeight(BuildContext context) {
    final text = textHeight(context) + 2 * _pad;
    return text < TouchTargets.size ? TouchTargets.size : text;
  }

  /// A line of the text itself.
  static double textHeight(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.text, size: textSize);
    return MediaQuery.textScalerOf(context).scale(textSize) * style.height!;
  }

  static const _pad = 6.0;

  /// How many lines the text grows to where [shown] of the screen's height
  /// shows (`Composer.shown`); past them it scrolls.
  static int lines(BuildContext context, double? shown) => shown == null
      ? _mostLines
      : (shown * 0.28 / textHeight(context)).floor().clamp(2, _mostLines);

  static const _mostLines = 6;

  @override
  Widget build(BuildContext context) {
    final line = lineHeight(context);
    Widget slot(Widget button) => SizedBox(
      width: TouchTargets.size,
      height: line,
      child: Center(child: button),
    );
    final beside = width >= MediaQuery.textScalerOf(context).scale(_besideFrom);
    final ways = written && chat.busy
        ? [
            if (chat.started != null)
              Button(
                label: 'Stop and send',
                onPressed: () => onSend(now: true),
              ),
            Button(
              label: takesQuestionBack(chat) ? 'Send instead' : 'Queue',
              kind: ButtonKind.primary,
              onPressed: onSend,
            ),
          ]
        : const <Button>[];
    final sends = !chat.busy && (written || !chat.canStop);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            slot(plus),
            Expanded(key: const ValueKey('field'), child: field),
            if (beside)
              for (final way in ways)
                Padding(
                  key: ValueKey(way.label),
                  padding: const EdgeInsets.only(left: 8),
                  child: SizedBox(
                    height: line,
                    child: Center(
                      child: ControlScale.large(
                        child: Enter.pop(play: pop, child: way),
                      ),
                    ),
                  ),
                ),
            _Settled(
              key: const ValueKey('end'),
              what: (chat.canStop, sends),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (chat.canStop)
                    Enter.pop(
                      key: const ValueKey('stop'),
                      play: pop,
                      child: slot(_Stop(chat, daemon)),
                    ),
                  if (sends)
                    Enter.pop(
                      key: const ValueKey('send'),
                      play: pop,
                      child: slot(
                        RoundButton(
                          kind: RoundKind.primary,
                          tooltip: needsModel && written
                              ? 'Pick a model first'
                              : 'Send',
                          onPressed: written ? onSend : null,
                          glyph: (color) =>
                              Icon(Icons.arrow_upward, size: 17, color: color),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ],
        ),
        GrowLine(
          child: beside || ways.isEmpty
              ? null
              : Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: _Ways(ways),
                ),
        ),
      ],
    );
  }
}

/// What can be done with what's written, across the box's foot: equal
/// shares where each label fits its own, else each as its label needs, or
/// one over another where they don't fit in a line.
class _Ways extends StatelessWidget {
  const new(this.ways);

  final List<Button> ways;

  static const _gap = 8.0;

  @override
  Widget build(BuildContext context) {
    const size = ControlSize.touch;
    final theme = NushiTheme.of(context);
    double needs(String label) {
      final text = TextPainter(
        text: TextSpan(
          text: label,
          style: theme.ui(
            theme.t.text,
            size: size.text,
            weight: FontWeight.w500,
          ),
        ),
        textDirection: Directionality.of(context),
        textScaler: MediaQuery.textScalerOf(context),
      )..layout();
      final width = text.width;
      text.dispose();
      return width.ceilToDouble() + 2 * size.pad + 1;
    }

    return ControlScale(
      size: size,
      child: LayoutBuilder(
        builder: (context, box) {
          final need = [for (final w in ways) needs(w.label)];
          final room = box.maxWidth - _gap * (ways.length - 1);
          final total = need.fold(0.0, (a, b) => a + b);
          if (total > room) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: _gap,
              children: ways,
            );
          }
          final even = need.every((n) => n <= room / ways.length);
          return Row(
            spacing: _gap,
            children: [
              for (final (i, w) in ways.indexed)
                Expanded(flex: even ? 1 : need[i].round(), child: w),
            ],
          );
        },
      ),
    );
  }
}

/// Stop, as round as Send and in its place: a square, or while the turn is
/// [ChatState.stopping] a spinner.
class _Stop extends StatelessWidget {
  const new(this.chat, this.daemon);

  final ChatState chat;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) => RoundButton(
    tooltip: chat.stopping ? 'Stopping…' : 'Stop',
    onPressed: () => stopTurn(context, chat, daemon),
    glyph: (color) => chat.stopping
        ? BusySpinner(size: 14, color: color)
        : Container(
            width: 11,
            height: 11,
            decoration: BoxDecoration(
              color: color,
              // not a corner: the drawn square's soft edge, as an icon's
              borderRadius: BorderRadius.circular(2),
            ),
          ),
  );
}

/// [child], the button at the box's end, taking no tap for a moment after
/// it's another one ([what] changed): Send becomes Stop under the finger
/// that sent, and Stop becomes Send as a turn ends, and the second tap of
/// two, or one meant for the button there was, would do the other thing.
class _Settled extends StatefulWidget {
  const new({required this.what, required this.child, super.key});

  final Object what;
  final Widget child;

  // design: how long a state lasts, not motion
  static const wait = Duration(milliseconds: 350);

  @override
  State<_Settled> createState() => _SettledState();
}

class _SettledState extends State<_Settled>
    with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: _Settled.wait)
    ..addStatusListener((_) => setState(() {}));

  @override
  void didUpdateWidget(_Settled old) {
    super.didUpdateWidget(old);
    if (old.what != widget.what) _c.forward(from: 0).ignore();
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      AbsorbPointer(absorbing: _c.isAnimating, child: widget.child);
}
