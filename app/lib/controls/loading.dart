import 'dart:async';

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

/// A small [Spinner] in [color] (muted if not given), [size] square, for
/// a wait that has its own words beside it ([BusyWords]) or a place that
/// holds an icon (a menu's loading row). [size] square under any parent:
/// one that forces its width (an `Expanded`) gets it in its middle, not a
/// spinner stretched the row's width.
class BusySpinner extends StatelessWidget {
  const new({super.key, this.size = 11, this.color});

  final double size;
  final Color? color;

  @override
  Widget build(BuildContext context) => Center(
    widthFactor: 1,
    heightFactor: 1,
    child: SizedBox.square(
      dimension: size,
      child: Spinner(color: color ?? NushiTheme.of(context).t.textMuted),
    ),
  );
}

/// [words] that say something is on its way ("Checking…"), after a small
/// spinner in their ink, so the wait reads as work under way and never as
/// a state (docs/design.md's Waiting words); muted unless [color] is
/// given, at [size]. As tall as the words alone, so they swap with what
/// comes without a move. [BusyWords.later] keeps its room blank until
/// [Waits.loading] has passed, for a wait in a box that was blank: a
/// quick answer shows with no flash of a spinner.
class BusyWords extends StatelessWidget {
  const new(this.words, {super.key, this.size = 12, this.color})
    : later = false;

  const new later(this.words, {super.key, this.size = 12, this.color})
    : later = true;

  final String words;
  final double size;
  final Color? color;
  final bool later;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final ink = color ?? theme.t.textMuted;
    final shown = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        BusySpinner(size: size - 1, color: ink),
        const SizedBox(width: 7),
        Flexible(
          child: Text(words, style: theme.ui(ink, size: size)),
        ),
      ],
    );
    return later ? _Later(shown) : shown;
  }
}

/// [child]'s room, blank until [Waits.loading] has passed.
class _Later extends StatefulWidget {
  const new(this.child);

  final Widget child;

  @override
  State<_Later> createState() => _LaterState();
}

class _LaterState extends State<_Later> {
  late final Timer _wait;
  bool _shown = false;

  @override
  void initState() {
    super.initState();
    _wait = Timer(Waits.loading, () => setState(() => _shown = true));
  }

  @override
  void dispose() {
    _wait.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Visibility(
    visible: _shown,
    maintainSize: true,
    maintainAnimation: true,
    maintainState: true,
    child: widget.child,
  );
}

/// A list's rows while the first answer is on its way: bars where a row's
/// key, title and details will be, never a blank view.
class RowsLoading extends StatelessWidget {
  const new({super.key});

  /// How many rows' bars it shows.
  static const _rows = 6;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Semantics(
      label: 'Loading',
      child: ListView(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
        children: [
          for (var i = 0; i < _rows; i++)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 7),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 6,
                children: [
                  skeletonBar(t, 72, 9),
                  // Titles of a few widths, as a list's are.
                  FractionallySizedBox(
                    widthFactor: const [0.8, 0.55, 0.7][i % 3],
                    child: skeletonBar(t, double.infinity, 11),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

/// One bar of a skeleton, [width] by [height]: where a row's words will
/// be while the first answer is on its way.
Widget skeletonBar(Tokens t, double width, double height) => Container(
  width: width,
  height: height,
  decoration: BoxDecoration(
    color: t.lifted,
    borderRadius: BorderRadius.circular(NushiTheme.tag),
  ),
);

/// What a view says while what it shows is read: [waiting] in muted ink
/// after a spinner ([BusyWords]), or once the read failed, [error] in the
/// failure's, without one.
class LoadingText extends StatelessWidget {
  const new(this.waiting, {super.key, this.error, this.size = 13});

  final String waiting;
  final String? error;
  final double size;

  @override
  Widget build(BuildContext context) {
    if (error case final e?) {
      final theme = NushiTheme.of(context);
      return Text(e, style: theme.ui(theme.t.crashed, size: size));
    }
    return BusyWords(waiting, size: size);
  }
}
