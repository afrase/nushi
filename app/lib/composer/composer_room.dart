import 'dart:math' as math;

import 'package:flutter/rendering.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/composer/composer_ways.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';

/// How a phone's composer shares the height a screen has under its title
/// and over its keyboard, so that some of the chat always shows to write
/// about. The text and what sends or stops it come first. The messages
/// queued and the cards on the draft scroll in what's left of its share,
/// a row at least, and where there's little of it ([tight]) both do in one
/// strip over the box, and the agent's options are behind the +.
class PhoneRoom {
  const new _({
    required this.tight,
    required this.lines,
    required this.most,
    required this.box,
  });

  /// The shares for a screen with [height] to give: [width], the box's;
  /// [ways], what's offered under the text; [options], whether the agent
  /// has any; [over], whether anything stands over the box, and [cards],
  /// whether any are on the draft; [choosing], whether the commands or
  /// files show, which are what's wanted then.
  factory of(
    BuildContext context,
    double height, {
    required double width,
    required List<PhoneWay> ways,
    required bool options,
    required bool over,
    required bool cards,
    required bool choosing,
  }) {
    final tight =
        height / MediaQuery.textScalerOf(context).scale(1) < _tightUnder;
    final share = choosing
        ? 0.85
        : tight
        ? 0.6
        : 0.72;
    final under = ways.isEmpty || PhoneBox.beside(context, width)
        ? 0.0
        : PhoneWays.gap +
              PhoneWays.height(context, ways, width - _edges, tight: tight);
    final strip = options && !tight ? TouchTargets.size : 0.0;
    final most = math.max(0, height * share - outside - strip).toDouble();
    // Two places that scroll, or in a tight one the same for both.
    final inBox = cards && !tight;
    final above = over || cards && tight;
    final box = most - (above ? row : 0);
    final line = PhoneBox.textHeight(context);
    final first = PhoneBox.lineHeight(context) - line;
    final fit = (box - _edges - under - (inBox ? row : 0) - first) / line;
    final wanted = (height * 0.35 / line).floor().clamp(2, _mostLines);
    return PhoneRoom._(
      tight: tight,
      lines: math.min(wanted, fit.floor()).clamp(above || inBox ? 1 : 2, 6),
      most: most,
      box: box - _edges,
    );
  }

  /// Under this, for text at its own size, there's little: an upright
  /// phone's keyboard leaves more, but for the smallest's.
  static const _tightUnder = 260.0;

  static const _mostLines = 6;

  /// The room around the composer: its own gutters, and the 6 under it.
  static const outside = 14.0;

  /// The box's padding and its edge.
  static const double _edges = 2 * (6 + 1);

  /// The least of what scrolls that shows: a queued row and the gap by it.
  static const double row = TouchTargets.size + 6;

  /// Whether there's little room.
  final bool tight;

  /// The lines the text grows to; past them it scrolls.
  final int lines;

  /// The most what's over the box and the box take together.
  final double most;

  /// The most the cards in the box and its text take together.
  final double box;
}

/// [give], which scrolls, over [keep]: [keep] is as tall as it is, and
/// [give] at most what that leaves of [most], but [PhoneRoom.row] at
/// least. At its end when that's less than all of it, next to [keep],
/// unless [fromTop].
class ScrollsOver extends StatelessWidget {
  const new({
    required this.most,
    required this.give,
    required this.keep,
    super.key,
    this.cap = double.infinity,
    this.fromTop = false,
  });

  final double most;
  final Widget give;
  final Widget keep;

  /// The most [give] takes however much is left.
  final double cap;
  final bool fromTop;

  @override
  Widget build(BuildContext context) => _ScrollsOver(
    most: most,
    cap: cap,
    children: [
      SingleChildScrollView(
        // Another list, so not where the other was scrolled to.
        key: ValueKey(fromTop),
        primary: false,
        reverse: !fromTop,
        child: give,
      ),
      KeyedSubtree(key: const ValueKey('keep'), child: keep),
    ],
  );
}

class _ScrollsOver extends MultiChildRenderObjectWidget {
  const new({required this.most, required this.cap, required super.children});

  final double most;
  final double cap;

  @override
  RenderObject createRenderObject(BuildContext context) =>
      _RenderScrollsOver(most, cap);

  @override
  void updateRenderObject(
    BuildContext context,
    _RenderScrollsOver renderObject,
  ) => renderObject
    ..most = most
    ..cap = cap;
}

class _Part extends ContainerBoxParentData<RenderBox>;

class _RenderScrollsOver extends RenderBox
    with
        ContainerRenderObjectMixin<RenderBox, _Part>,
        RenderBoxContainerDefaultsMixin<RenderBox, _Part> {
  new(this._most, this._cap);

  double _most;
  double get most => _most;
  set most(double v) {
    if (v == _most) return;
    _most = v;
    markNeedsLayout();
  }

  double _cap;
  double get cap => _cap;
  set cap(double v) {
    if (v == _cap) return;
    _cap = v;
    markNeedsLayout();
  }

  @override
  void setupParentData(RenderBox child) {
    if (child.parentData is! _Part) child.parentData = _Part();
  }

  @override
  void performLayout() {
    final give = firstChild!;
    final keep = lastChild!;
    final wide = BoxConstraints.tightFor(width: constraints.maxWidth);
    keep.layout(wide, parentUsesSize: true);
    final left = math.max(PhoneRoom.row, _most - keep.size.height);
    give.layout(
      wide.copyWith(maxHeight: math.min(left, _cap)),
      parentUsesSize: true,
    );
    (keep.parentData! as _Part).offset = Offset(0, give.size.height);
    size = constraints.constrain(
      Size(constraints.maxWidth, give.size.height + keep.size.height),
    );
  }

  @override
  void paint(PaintingContext context, Offset offset) =>
      defaultPaint(context, offset);

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) =>
      defaultHitTestChildren(result, position: position);
}

/// [child], with no height while [folded], but there: what it holds (the
/// agent's menus) still opens, from elsewhere, where it would be.
class FoldedAway extends StatelessWidget {
  const new({required this.folded, required this.child, super.key});

  final bool folded;
  final Widget child;

  @override
  Widget build(BuildContext context) => ExcludeFocusTraversal(
    excluding: folded,
    child: ClipRect(
      child: Align(
        alignment: Alignment.topLeft,
        heightFactor: folded ? 0 : 1,
        child: child,
      ),
    ),
  );
}
