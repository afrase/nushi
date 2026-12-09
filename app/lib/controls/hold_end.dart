import 'dart:math';

import 'package:nushi/flutter_ui.dart';

/// A scroll whose end can be held where it stands as something on it
/// folds under the pointer ([HoldEnd.hold]): scrolled to its end, the list
/// would get shorter and the scroll would pull what's left down under the
/// pointer, the header that was pressed with it. The room the fold leaves
/// at the end stays, blank, until the list is scrolled up into what's
/// left or what's on it grows into the room again. [builder] is given
/// `room`, the sliver that ends the scroll and keeps that room. Settings'
/// pages (an MCP agent's header) and a `CardList`'s cards hold it.
class HoldEnd extends StatefulWidget {
  const new({required this.builder, super.key});

  final Widget Function(BuildContext context, Widget room) builder;

  /// Holds the scroll around [context] where it stands on screen before
  /// something on it folds, so what was pressed stays put. A list that
  /// fits doesn't scroll, so nothing moves, and nothing is held.
  static void hold(BuildContext context) {
    final list = context.findAncestorStateOfType<_HoldEndState>();
    final p = Scrollable.maybeOf(context)?.position;
    if (list == null || p == null || !p.hasContentDimensions) return;
    if (p.maxScrollExtent <= p.minScrollExtent) return;
    list._end.value = p.pixels + p.viewportDimension;
  }

  @override
  State<HoldEnd> createState() => _HoldEndState();
}

class _HoldEndState extends State<HoldEnd> {
  /// Where the list must reach at least, from its top: the bottom of what
  /// showed as a fold began; null when nothing is held.
  final _end = ValueNotifier<double?>(null);

  // Scrolled up, the room under what shows goes, so the list can't be
  // scrolled down into blank room.
  bool _at(ScrollMetrics m) {
    if (m.axis != Axis.vertical) return false;
    final shown = m.pixels + m.viewportDimension;
    if (_end.value case final end? when shown < end) _end.value = shown;
    return false;
  }

  @override
  void dispose() {
    _end.dispose();
    super.dispose();
  }

  // A scroll, and the list's own size changing (a search shortening it
  // puts it back at its top without a scroll).
  @override
  Widget build(BuildContext context) =>
      NotificationListener<ScrollMetricsNotification>(
        onNotification: (n) => n.depth == 0 && _at(n.metrics),
        child: NotificationListener<ScrollNotification>(
          onNotification: (n) => n.depth == 0 && _at(n.metrics),
          child: widget.builder(context, _Room(_end)),
        ),
      );
}

/// The list's last sliver: as high as the list needs to still reach the
/// end held, nothing while none is; once what's on the list reaches the
/// end itself, it holds nothing more.
class _Room extends StatelessWidget {
  const new(this.end);

  final ValueNotifier<double?> end;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: end,
    builder: (context, end, _) => end == null
        ? const SliverToBoxAdapter()
        : SliverLayoutBuilder(
            builder: (context, c) {
              final room = end - c.precedingScrollExtent;
              // Past it (not at it, as when the hold is taken).
              if (room < -0.5) {
                WidgetsBinding.instance.addPostFrameCallback((_) {
                  if (this.end.value == end) this.end.value = null;
                });
              }
              return SliverToBoxAdapter(child: SizedBox(height: max(0, room)));
            },
          ),
  );
}
