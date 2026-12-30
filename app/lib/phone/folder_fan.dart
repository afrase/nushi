import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/phone/groups.dart';

/// The older folders on New chat unfold from the row the user tapped.
/// One clock clips the whole list. Only the first few icons tip in, even
/// if the list reaches far below the screen.
class FolderFan extends StatefulWidget {
  const new({
    required this.count,
    required this.more,
    required this.row,
    super.key,
  });

  final int count;
  final Widget Function(VoidCallback? show) more;
  final Widget Function(int index, double tilt) row;

  @override
  State<FolderFan> createState() => _FolderFanState();
}

class _FolderFanState extends State<FolderFan>
    with SingleTickerProviderStateMixin {
  late final _run = AnimationController(vsync: this, duration: Motion.standard);
  double? _from;

  void _show() {
    if (_from != null) return;
    final height = context.size!.height;
    setState(() => _from = height);
    if (reduceMotion(context)) {
      _run.value = 1;
    } else {
      _run.forward().ignore();
    }
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_from != null && reduceMotion(context)) _run.value = 1;
  }

  @override
  void dispose() {
    _run.dispose();
    super.dispose();
  }

  Widget _row(int i) {
    if (i >= 3) return widget.row(i, 0);
    return AnimatedBuilder(
      animation: _run,
      builder: (context, _) {
        final start = 0.2 + i * 0.1;
        final show = part(_run.value, start, 1 - start, Curves.easeOut);
        return Opacity(
          opacity: show,
          child: Transform.translate(
            offset: Offset(0, -7 * (1 - show)),
            child: widget.row(i, -0.26 * (1 - show)),
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final from = _from;
    return Settled(
      what: from != null,
      child: from == null
          ? widget.more(_show)
          : AnimatedBuilder(
              animation: _run,
              child: PhoneRows(List.generate(widget.count, _row)),
              builder: (context, rows) {
                final p = _run.value;
                return Stack(
                  fit: StackFit.passthrough,
                  children: [
                    Fold(
                      fromHeight: from,
                      factor: Motion.size.transform(p),
                      child: rows,
                    ),
                    if (p < 0.2)
                      Positioned(
                        top: 0,
                        left: 0,
                        right: 0,
                        height: from,
                        child: IgnorePointer(
                          child: ExcludeSemantics(
                            child: Opacity(
                              opacity: 1 - p / 0.2,
                              child: widget.more(null),
                            ),
                          ),
                        ),
                      ),
                  ],
                );
              },
            ),
    );
  }
}
