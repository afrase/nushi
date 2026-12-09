import 'package:nushi/controls/hold_end.dart';
import 'package:nushi/flutter_ui.dart';

/// A Settings page's scroll: [builder] told whether the page's list has
/// scrolled from its top, and given `room`, the sliver that ends the
/// list and keeps the room a fold leaves at its end ([HoldEnd.hold]).
class SettingsScroll extends StatefulWidget {
  const new({required this.builder, super.key});

  final Widget Function(
    BuildContext context, {
    required bool scrolled,
    required Widget room,
  })
  builder;

  @override
  State<SettingsScroll> createState() => _SettingsScrollState();
}

class _SettingsScrollState extends State<SettingsScroll> {
  bool _scrolled = false;

  bool _at(ScrollMetrics m) {
    if (m.axis != Axis.vertical) return false;
    final scrolled = m.pixels > m.minScrollExtent;
    if (scrolled != _scrolled) setState(() => _scrolled = scrolled);
    return false;
  }

  // A scroll, and the list's own size changing (a search shortening it
  // puts it back at its top without a scroll).
  @override
  Widget build(BuildContext context) =>
      NotificationListener<ScrollMetricsNotification>(
        onNotification: (n) => n.depth == 0 && _at(n.metrics),
        child: NotificationListener<ScrollNotification>(
          onNotification: (n) => n.depth == 0 && _at(n.metrics),
          child: HoldEnd(
            builder: (context, room) =>
                widget.builder(context, scrolled: _scrolled, room: room),
          ),
        ),
      );
}
