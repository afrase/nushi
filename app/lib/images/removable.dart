import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// A card on the draft, [child] with the × that takes it off ([onRemove]).
///
/// On the Mac a small × on its top right corner, half over it, shown while
/// [hover] says so. On a phone the card is wider by a finger's target, the
/// × in the middle of it, always shown: it lies over nothing of [child]'s,
/// whose own tap (a picture shown large, a reply edited) is all the rest.
///
/// [fill] and [radius] are the card's; without a fill the Mac's is bare (a
/// picture) and a phone's on `lifted`.
class Removable extends StatelessWidget {
  const new({
    required this.onRemove,
    required this.child,
    super.key,
    this.fill,
    this.radius = NushiTheme.control,
    this.hover = true,
  });

  final VoidCallback onRemove;
  final Widget child;
  final Color? fill;
  final double radius;
  final bool hover;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final touch = TouchTargets.of(context);
    Widget card(Widget child) => switch (fill ?? (touch ? t.lifted : null)) {
      final fill? => DecoratedBox(
        decoration: BoxDecoration(
          color: fill,
          borderRadius: BorderRadius.circular(radius),
        ),
        child: child,
      ),
      null => child,
    };
    if (touch) {
      return card(
        Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Flexible(child: child),
            Pressable(
              tooltip: 'Remove',
              onTap: onRemove,
              ownTarget: true,
              builder: (context, look) => SizedBox.square(
                dimension: TouchTargets.size,
                child: Center(
                  child: CircleAvatar(
                    radius: 11, // not a corner: the circle's size
                    backgroundColor: look.pressed
                        ? Color.alphaBlend(t.pressed, t.segment)
                        : t.segment,
                    child: Icon(Icons.close, size: 14, color: t.text),
                  ),
                ),
              ),
            ),
          ],
        ),
      );
    }
    return Stack(
      clipBehavior: Clip.none,
      children: [
        card(child),
        if (hover)
          Positioned(
            top: -6,
            right: -6,
            child: Tap(
              tooltip: 'Remove',
              onTap: onRemove,
              radius: NushiTheme.pill,
              child: CircleAvatar(
                radius: 9, // not a corner: the circle's size
                backgroundColor: t.segment,
                child: Icon(Icons.close, size: 12, color: t.text),
              ),
            ),
          ),
      ],
    );
  }
}
