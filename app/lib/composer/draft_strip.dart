import 'dart:math' as math;

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/images/removable.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The cards on a phone's draft, in one row that a finger moves sideways,
/// however many there are: the chat keeps the screen. One that comes is
/// brought in sight. Each of [cards] has what it is of, to know it by,
/// looked up at each build: never a picture's bytes.
class DraftStrip extends StatefulWidget {
  const new(this.cards, {super.key});

  final List<(Object of, Widget card)> cards;

  /// The room between two.
  static const gap = 6.0;

  @override
  State<DraftStrip> createState() => _DraftStripState();
}

class _DraftStripState extends State<DraftStrip> {
  /// The cards' places in the tree, by what each is of and, of two alike,
  /// which it is.
  Map<(Object, int), GlobalKey> _keys = {};

  /// Whether there is more of the row to the left, and to the right.
  (bool, bool) _more = (false, false);

  bool _moved(ScrollMetrics at) {
    final more = (at.extentBefore > 1, at.extentAfter > 1);
    if (more != _more) setState(() => _more = more);
    return true;
  }

  @override
  void initState() {
    super.initState();
    _place();
  }

  @override
  void didUpdateWidget(DraftStrip old) {
    super.didUpdateWidget(old);
    final came = _place();
    // One edited in its place stays there.
    if (came == null || widget.cards.length <= old.cards.length) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final card = came.currentContext;
      if (!mounted || card == null) return;
      Scrollable.ensureVisible(card, alignment: 1, duration: Motion.standard);
    });
  }

  /// Gives each card its key; the last that is new, if any.
  GlobalKey? _place() {
    final keys = <(Object, int), GlobalKey>{};
    GlobalKey? came;
    for (final (of, _) in widget.cards) {
      var n = 0;
      while (keys.containsKey((of, n))) {
        n++;
      }
      keys[(of, n)] = _keys[(of, n)] ?? (came = GlobalKey());
    }
    _keys = keys;
    return came;
  }

  @override
  Widget build(BuildContext context) {
    // Within the box, whatever a card holds.
    final most = math.max(200, MediaQuery.sizeOf(context).width - 72);
    final row = SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        spacing: DraftStrip.gap,
        children: [
          for (final ((_, card), key) in _zip())
            ConstrainedBox(
              key: key,
              constraints: BoxConstraints(maxWidth: most.toDouble()),
              child: card,
            ),
        ],
      ),
    );
    return NotificationListener<ScrollMetricsNotification>(
      onNotification: (n) => _moved(n.metrics),
      child: NotificationListener<ScrollUpdateNotification>(
        onNotification: (n) => _moved(n.metrics),
        child: ShaderMask(
          blendMode: BlendMode.dstIn,
          shaderCallback: _fade,
          child: row,
        ),
      ),
    );
  }

  /// Fades the end that has more past it, or a card cut between its name
  /// and its × would seem whole.
  Shader _fade(Rect box) {
    final end = math.min(0.5, 28 / math.max(1, box.width));
    // design: a mask's alpha, no colour that shows
    const shown = Color(0xFFFFFFFF);
    // design: a mask's alpha, no colour that shows
    const gone = Color(0x00FFFFFF);
    final (before, after) = _more;
    return LinearGradient(
      colors: [
        if (before) gone else shown,
        shown,
        shown,
        if (after) gone else shown,
      ],
      stops: [0, end, 1 - end, 1],
    ).createShader(box);
  }

  Iterable<((Object, Widget), GlobalKey)> _zip() {
    final keys = _keys.values.toList();
    return widget.cards.indexed.map((c) => (c.$2, keys[c.$1]));
  }
}

/// A card on a phone's draft: one line, a finger high, what it is ([mark])
/// before its [label], and the × that takes it off. A tap opens it, if
/// there is something to open.
class DraftChip extends StatelessWidget {
  const new({
    required this.mark,
    required this.label,
    required this.spoken,
    required this.onRemove,
    super.key,
    this.onTap,
    this.quiet = false,
    this.alone = false,
  });

  final Widget mark;
  final String label;

  /// What a screen reader says of it.
  final String spoken;
  final VoidCallback onRemove;
  final VoidCallback? onTap;

  /// Whether [label] isn't the user's own words: in muted ink.
  final bool quiet;

  /// Whether it is the draft's one card, with the box's width to be read in.
  /// Of more, the next shows beside it.
  final bool alone;

  /// The icon of a chip's [mark].
  static Widget icon(BuildContext context, IconData icon) =>
      Icon(icon, size: 16, color: NushiTheme.of(context).t.textSecondary);

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final body = ConstrainedBox(
      constraints: BoxConstraints(
        minHeight: TouchTargets.size,
        maxWidth: alone ? double.infinity : 156,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 8,
        children: [
          mark,
          Flexible(
            child: Text(
              label.replaceAll(RegExp(r'\s+'), ' ').trim(),
              semanticsLabel: spoken,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(quiet ? t.textMuted : t.text, size: 13),
            ),
          ),
        ],
      ),
    );
    const padding = EdgeInsets.only(left: 10, right: 2);
    return Removable(
      onRemove: onRemove,
      fill: t.lifted,
      child: onTap == null
          ? Padding(padding: padding, child: body)
          // As wide as its words: a Tap fills the room it's given.
          : IntrinsicWidth(
              child: Tap(onTap: onTap, padding: padding, child: body),
            ),
    );
  }
}
