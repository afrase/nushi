import 'dart:async';

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// Where the agent sent its model request again (a notice of status
/// `retried`: Freehand's retry line, which it sends as message text): a
/// small grey chip, "Retried" or "Retried 3 times", so it reads as a mark
/// between the agent's words, not as them. Its tooltip says why the try
/// before failed ([why]) or, when the agent doesn't tell, that what streamed
/// before it may show again after it. A selection's copy leaves it out: it
/// is not the answer's text.
///
/// While the agent waits to send it (deshi, [again]), it says why and counts
/// down: "Overloaded, trying again in 8 s".
class RetriedMark extends StatefulWidget {
  const new(this.text, {super.key, this.again, this.why = ''});

  /// The daemon's words for it.
  final String text;

  /// When the request goes again, while the agent waits to send it.
  final DateTime? again;

  /// Why the last try before it failed ("Overloaded"); empty when the agent
  /// doesn't say. One that does takes back what streamed of that try.
  final String why;

  /// [again] of a notice [item].
  static DateTime? againOf(Item item) => item.again.isZero
      ? null
      : DateTime.fromMillisecondsSinceEpoch(item.again.toInt());

  /// Its tooltip when the agent doesn't say why.
  static const tip =
      'The agent sent its model request again. Text from before may '
      'show again after.';

  /// Its tooltip when the last try failed because of [why].
  static String whyTip(String why) =>
      '$why. The agent sent its model request again.';

  /// Its tooltip while the agent waits.
  static const waitTip =
      'The request to the model failed. The agent sends it again.';

  @override
  State<RetriedMark> createState() => _RetriedMarkState();
}

class _RetriedMarkState extends State<RetriedMark> {
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _count();
  }

  @override
  void didUpdateWidget(RetriedMark old) {
    super.didUpdateWidget(old);
    if (old.again != widget.again) _count();
  }

  /// The seconds left, rounded up; 0 when none are.
  int get _left {
    final left = widget.again?.difference(DateTime.now()).inMilliseconds ?? 0;
    return left <= 0 ? 0 : (left / 1000).ceil();
  }

  void _count() {
    _tick?.cancel();
    _tick = _left == 0
        ? null
        : Timer.periodic(const Duration(seconds: 1), (tick) {
            if (_left == 0) tick.cancel();
            setState(() {});
          });
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => SelectionContainer.disabled(
    child: Align(
      alignment: Alignment.centerLeft,
      child: NotePill(
        _left == 0 ? widget.text : '${widget.text} in $_left s',
        icon: Icons.replay,
        tone: NoteTone.muted,
        small: true,
        tip: widget.again != null
            ? RetriedMark.waitTip
            : widget.why.isEmpty
            ? RetriedMark.tip
            : RetriedMark.whyTip(widget.why),
      ),
    ),
  );
}
