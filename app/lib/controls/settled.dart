import 'dart:async';

import 'package:flutter/rendering.dart';
import 'package:nushi/flutter_ui.dart';

/// [child], one or more buttons, deaf to a finger for a moment after they
/// become others ([what] changed) or come to be elsewhere on the page,
/// whatever moved them: a card gone from under them, a line grown, the
/// keyboard. The one that takes a button's place comes under the finger
/// that pressed it, and the second tap of two, or one meant for the button
/// there was, would do the other thing. Only to a finger: a screen reader
/// and the keys press a button by its name, and have it all the while.
///
/// A finger's own scroll moves them where it means to, and a page sliding
/// in moves them all: neither counts. Nor does moving without end (a turn
/// writing on around a prompt) keep them from a finger past [most].
class Settled extends StatefulWidget {
  const new({required this.child, super.key, this.what, this.came = false});

  /// Which buttons there are, and how they stand: equal while none of them
  /// has become another in its place. Where they are is watched.
  final Object? what;

  /// Whether they've just come to a page that was there, and so may be
  /// under a finger already.
  final bool came;
  final Widget child;

  /// How long after the last of it: past a second tap. The same with
  /// Reduce Motion, whose user taps no slower.
  // design: how long a state lasts, not motion
  static const wait = Duration(milliseconds: 350);

  /// The longest that moves, one after another, keep them deaf.
  // design: how long a state lasts, not motion
  static const most = Duration(milliseconds: 1400);

  @override
  State<Settled> createState() => _SettledState();
}

class _SettledState extends State<Settled> {
  Timer? _wait;
  ModalRoute<Object?>? _page;
  ScrollPosition? _scroll;

  /// Where they were on the page as they last moved.
  Offset? _at;

  /// The frames of the first and the last of moves with no wait between.
  Duration _first = Duration.zero;
  Duration _last = -Settled.most;

  /// How far what they're in is scrolled, and how much of that a finger did
  /// since the last frame.
  double _scrolled = 0;
  double _byFinger = 0;

  @override
  void initState() {
    super.initState();
    if (widget.came) _hold();
    _watch();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _page = ModalRoute.of(context);
    final scroll = Scrollable.maybeOf(context)?.position;
    if (scroll == _scroll) return;
    _scroll?.removeListener(_scrolls);
    _scroll = scroll?..addListener(_scrolls);
    _scrolled = scroll != null && scroll.hasPixels ? scroll.pixels : 0;
  }

  @override
  void didUpdateWidget(Settled old) {
    super.didUpdateWidget(old);
    if (old.what != widget.what) _hold();
  }

  @override
  void dispose() {
    _scroll?.removeListener(_scrolls);
    _wait?.cancel();
    super.dispose();
  }

  void _scrolls() {
    final scroll = _scroll!;
    if (scroll.userScrollDirection != .idle) {
      _byFinger += scroll.pixels - _scrolled;
    }
    _scrolled = scroll.pixels;
  }

  void _hold() {
    _wait?.cancel();
    _wait = Timer(Settled.wait, () => setState(() => _wait = null));
    // Between frames too: no build is needed to be deaf.
    if (context.findRenderObject() case final _RenderDeaf box) box.deaf = true;
  }

  /// Looks after every frame there is, and asks for none.
  void _watch() => WidgetsBinding.instance.addPostFrameCallback((_) {
    if (!mounted) return;
    _look();
    _watch();
  });

  void _look() {
    final box = context.findRenderObject();
    if (box is! RenderBox || !box.attached || !box.hasSize) return;
    final page = _page?.subtreeContext?.findRenderObject();
    final now = box.localToGlobal(Offset.zero, ancestor: page);
    final went = _at == null ? 0.0 : (now - _at!).distance;
    final finger = _byFinger.abs();
    _byFinger = 0;
    // A layout sets it right without a word to those who listen.
    if (_scroll case final scroll? when scroll.hasPixels) {
      _scrolled = scroll.pixels;
    }
    // A slow move adds up: `_at` is where they were last seen to move.
    if (_at != null && went < 1) return;
    final known = _at != null;
    _at = now;
    if (!known || (went - finger).abs() < 1) return;
    final frame = WidgetsBinding.instance.currentFrameTimeStamp;
    if (frame - _last > Settled.wait) _first = frame;
    _last = frame;
    if (frame - _first < Settled.most) _hold();
  }

  @override
  Widget build(BuildContext context) =>
      _Deaf(deaf: _wait != null, child: widget.child);
}

/// [child], taking no pointer that goes down on it while [deaf], nor
/// letting one through. An AbsorbPointer would take its semantic actions
/// away too.
class _Deaf extends SingleChildRenderObjectWidget {
  const new({required this.deaf, required super.child});

  final bool deaf;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderDeaf(deaf);

  @override
  void updateRenderObject(BuildContext context, _RenderDeaf renderObject) =>
      renderObject.deaf = deaf;
}

class _RenderDeaf extends RenderProxyBox {
  new(this.deaf);

  /// Read as a pointer goes down, so a change needs no layout or paint.
  bool deaf;

  @override
  bool hitTest(BoxHitTestResult result, {required Offset position}) => deaf
      ? size.contains(position)
      : super.hitTest(result, position: position);
}
