import 'package:nushi/flutter_ui.dart';

/// [child] in a scroll whose thumb shows from the start while there's more
/// than fits, for words that must not look whole when they're cut: what a
/// folder runs, why a start failed. The thumb has room of its own.
class ThumbScroll extends StatefulWidget {
  const new({required this.child, super.key});

  final Widget child;

  @override
  State<ThumbScroll> createState() => _ThumbScrollState();
}

class _ThumbScrollState extends State<ThumbScroll> {
  final _scroll = ScrollController();

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scrollbar(
    controller: _scroll,
    thumbVisibility: true,
    child: SingleChildScrollView(
      controller: _scroll,
      padding: const EdgeInsets.only(right: 12),
      child: widget.child,
    ),
  );
}
