import 'dart:math';

import 'package:flutter/rendering.dart';
import 'package:nushi/flutter_ui.dart';

/// What Settings keeps at its top right, before Close, on every page (the
/// settings file's Edit as JSON), for each page's title to keep clear of:
/// [room], a copy of it that is only laid out ([CornerRoom]), and about
/// how wide it is ([about]), for a page deciding whether its title's
/// actions fit beside it (0 while there's nothing).
class SettingsCorner extends InheritedWidget {
  const new({
    required this.room,
    required this.about,
    required super.child,
    super.key,
  });

  final Widget room;
  final double about;

  static SettingsCorner? of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<SettingsCorner>();

  @override
  bool updateShouldNotify(SettingsCorner old) =>
      about != old.about || room != old.room;
}

/// The room [SettingsCorner.room] takes, [less] the room a page's margin
/// keeps already: the copy laid out, never seen, pressed or focused (an
/// [IndexedStack] showing nothing, so a test's finders skip it too).
class CornerRoom extends StatelessWidget {
  const new({required this.room, required this.less, super.key});

  final Widget room;
  final double less;

  @override
  Widget build(BuildContext context) => _Less(
    less: less,
    child: ExcludeFocus(
      child: IndexedStack(children: [const SizedBox.shrink(), room]),
    ),
  );
}

/// Its child's size, [less] narrower (none below 0).
class _Less extends SingleChildRenderObjectWidget {
  const new({required this.less, required super.child});

  final double less;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderLess(less);

  @override
  void updateRenderObject(BuildContext context, _RenderLess r) => r.less = less;
}

class _RenderLess extends RenderProxyBox {
  new(this._less);

  double _less;
  double get less => _less;
  set less(double v) {
    if (v == _less) return;
    _less = v;
    markNeedsLayout();
  }

  Size _shrunk(Size s, BoxConstraints c) =>
      c.constrain(Size(max(0, s.width - _less), s.height));

  @override
  void performLayout() {
    child!.layout(
      BoxConstraints(maxHeight: constraints.maxHeight),
      parentUsesSize: true,
    );
    size = _shrunk(child!.size, constraints);
  }

  @override
  Size computeDryLayout(BoxConstraints constraints) => _shrunk(
    child!.getDryLayout(BoxConstraints(maxHeight: constraints.maxHeight)),
    constraints,
  );
}
