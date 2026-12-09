import 'dart:math';

import 'package:flutter/gestures.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/json_completions.dart';
import 'package:nushi/settings/setting_choices.dart';
import 'package:nushi/theme/theme.dart';

/// [child], a code view of [completions]' text, with its completion list
/// floating at the caret as VS Code's suggest widget does (autocomplete
/// facts §5): under the caret's line, over it when the room under it is
/// short and there's more above, kept inside the window; 430 wide at
/// most and 12 rows, then it scrolls. It looks like the app's menus (a
/// floating box, `Tap` rows as the prompt box's list has them, the picked
/// one on the accent's tint) with the picked row's description under
/// the rows. The view's keys reach the
/// list first ([JsonCompletions.wants] in the view's `passThrough`, and
/// this [Focus]); a click outside it, a scroll of the view with the wheel
/// or trackpad, the view losing the focus and the view going close it.
class JsonCompletionFloat extends StatefulWidget {
  const new({
    required this.completions,
    required this.focusNode,
    required this.child,
    super.key,
  });

  final JsonCompletions completions;

  /// The code view's focus: the list closes as it goes.
  final FocusNode focusNode;
  final Widget child;

  /// The list's widest (VS Code's), and the least room it keeps from the
  /// window's edges and from the caret's line.
  static const width = 430.0;
  static const margin = 8.0;
  static const gap = 2.0;

  /// A row's height, before the text's scale.
  static const row = 26.0;

  @override
  State<JsonCompletionFloat> createState() => _JsonCompletionFloatState();
}

class _JsonCompletionFloatState extends State<JsonCompletionFloat> {
  final _portal = OverlayPortalController();
  final _scroll = ScrollController();

  /// The caret's x in the window as this opening's edit was laid out:
  /// where the rows' text starts, so typing doesn't slide the list along.
  /// Null until then, and the list waits for it.
  double? _x;
  int _session = -1;

  /// Whether the caret's rect is measured after this opening's edit: one
  /// that comes into view later gives [_x] then.
  bool _laidOut = false;

  /// The side of the caret's line the list took this opening.
  final _side = _Side();

  JsonCompletions get _c => widget.completions;

  @override
  void initState() {
    super.initState();
    _c.addListener(_changed);
    widget.focusNode.addListener(_focus);
  }

  @override
  void didUpdateWidget(JsonCompletionFloat old) {
    super.didUpdateWidget(old);
    if (!identical(old.completions, widget.completions)) {
      old.completions.removeListener(_changed);
      _c.addListener(_changed);
    }
    if (!identical(old.focusNode, widget.focusNode)) {
      old.focusNode.removeListener(_focus);
      widget.focusNode.addListener(_focus);
    }
  }

  @override
  void dispose() {
    _c.removeListener(_changed);
    widget.focusNode.removeListener(_focus);
    _scroll.dispose();
    super.dispose();
  }

  void _focus() {
    if (!widget.focusNode.hasFocus) _c.end();
  }

  void _changed() {
    if (!mounted) return;
    if (_c.session != _session) {
      _session = _c.session;
      _x = null;
      _laidOut = false;
      _side.above = null;
      if (_scroll.hasClients) _scroll.jumpTo(0);
      // The caret's rect is measured after a frame; the one at hand may
      // be from before the edit that opened the list (a pick's key, a
      // `:`), so its x is taken once this frame is laid out.
      final session = _session;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted || session != _session || !_c.isOpen) return;
        _laidOut = true;
        final caret = _c.controller.globalRectOfCaret();
        if (caret != null) setState(() => _x = caret.left);
      });
    }
    if (_c.isOpen && !_portal.isShowing) {
      _portal.show();
    } else if (!_c.isOpen && _portal.isShowing) {
      _portal.hide();
    }
    setState(() {});
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (_c.isOpen) revealRowAt(_scroll, _c.picked, _rowHeight());
    });
  }

  double _rowHeight() =>
      MediaQuery.textScalerOf(context).scale(JsonCompletionFloat.row);

  Widget _float(BuildContext context) => ValueListenableBuilder<Rect?>(
    valueListenable: _c.controller.caretRect,
    builder: (context, caret, _) {
      final overlay = Overlay.of(context).context.findRenderObject();
      if (caret == null || overlay is! RenderBox || !overlay.hasSize) {
        return const SizedBox.shrink();
      }
      if (_laidOut) _x ??= caret.left;
      final x = _x;
      if (x == null) return const SizedBox.shrink();
      final origin = overlay.localToGlobal(Offset.zero);
      return CustomSingleChildLayout(
        delegate: _Place(
          caret: caret.shift(-origin),
          left: x - origin.dx - _textInset,
          side: _side,
        ),
        child: TapRegion(
          onTapOutside: (_) => _c.close(),
          // Its rows take no focus: the caret stays in the view.
          child: ExcludeFocus(
            // Its own layer: moving the pick repaints only the list.
            child: RepaintBoundary(
              child: _List(
                completions: _c,
                scroll: _scroll,
                rowHeight: _rowHeight(),
              ),
            ),
          ),
        ),
      );
    },
  );

  /// From the list's edge to its rows' text, so the names line up with
  /// the caret.
  static const double _textInset = NushiTheme.menuPad + 8;

  @override
  Widget build(BuildContext context) => Focus(
    canRequestFocus: false,
    skipTraversal: true,
    onKeyEvent: (_, e) => _c.onKey(e),
    child: Listener(
      // The wheel or a trackpad scrolling the view: the list would be
      // left where the caret was.
      onPointerSignal: (e) {
        if (e is PointerScrollEvent) _c.close();
      },
      onPointerPanZoomStart: (_) => _c.close(),
      child: OverlayPortal(
        controller: _portal,
        overlayChildBuilder: _float,
        child: widget.child,
      ),
    ),
  );
}

/// Which side of the caret's line the list is on, for one opening: kept
/// as filtering shrinks or grows it, as VS Code's suggest widget keeps
/// it, so only its edge away from the line moves.
final class _Side {
  bool? above;
}

/// The list under [caret], or over it when the room under it is short
/// and there's more above; on the side it opened on after that, unless
/// it no longer fits there and does on the other; [left] kept inside the
/// window.
class _Place extends SingleChildLayoutDelegate {
  new({required this.caret, required this.left, required this.side});

  final Rect caret;
  final double left;
  final _Side side;

  static const double _m = JsonCompletionFloat.margin;
  static const double _g = JsonCompletionFloat.gap;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) {
    final h = constraints.maxHeight;
    final below = h - caret.bottom - _g - _m;
    final above = caret.top - _g - _m;
    return BoxConstraints(
      maxWidth: max(
        0.0,
        min(JsonCompletionFloat.width, constraints.maxWidth - 2 * _m),
      ),
      maxHeight: max(0.0, max(below, above)),
    );
  }

  @override
  Offset getPositionForChild(Size size, Size child) {
    final below = size.height - caret.bottom - _g - _m;
    final above = caret.top - _g - _m;
    final fitsBelow = child.height <= below;
    final fitsAbove = child.height <= above;
    var over = side.above ?? (!fitsBelow && above > below);
    if (over && !fitsAbove && fitsBelow) over = false;
    if (!over && !fitsBelow && fitsAbove) over = true;
    side.above = over;
    final y = over ? caret.top - _g - child.height : caret.bottom + _g;
    final x = left.clamp(_m, max(_m, size.width - child.width - _m)).toDouble();
    return Offset(x, y);
  }

  @override
  bool shouldRelayout(_Place old) => old.caret != caret || old.left != left;
}

/// The list's box: its rows, or "No suggestions", and the picked row's
/// description under them.
class _List extends StatelessWidget {
  const new({
    required this.completions,
    required this.scroll,
    required this.rowHeight,
  });

  final JsonCompletions completions;
  final ScrollController scroll;
  final double rowHeight;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final shown = completions.shown;
    final picked = completions.picked;
    if (shown.isEmpty) {
      return Container(
        key: const ValueKey('settings-json-completions'),
        width: JsonCompletionFloat.width / 2,
        padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 7),
        decoration: floatBox(t),
        child: Text('No suggestions', style: theme.ui(t.textMuted)),
      );
    }
    final about = shown[picked.clamp(0, shown.length - 1)].choice.description;
    final rows = min(shown.length, JsonCompletions.shownRows);
    return Container(
      key: const ValueKey('settings-json-completions'),
      padding: const EdgeInsets.all(NushiTheme.menuPad),
      decoration: floatBox(t),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Flexible(
            child: SizedBox(
              height: rowHeight * rows,
              child: ListView.builder(
                controller: scroll,
                itemExtent: rowHeight,
                itemCount: shown.length,
                itemBuilder: (context, i) => _Row(
                  ranked: shown[i],
                  selected: i == picked,
                  onTap: () => completions.accept(i),
                ),
              ),
            ),
          ),
          if (about.isNotEmpty) ...[
            const Divider(height: 9),
            Padding(
              padding: const EdgeInsets.fromLTRB(8, 2, 8, 4),
              child: Text(
                about,
                key: const ValueKey('settings-json-completion-about'),
                maxLines: 3,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.textSecondary, size: 12),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// A row: the id or the value in code, the letters typed in the accent's
/// ink, and its default or "Default value" muted at its end.
class _Row extends StatelessWidget {
  const new({
    required this.ranked,
    required this.selected,
    required this.onTap,
  });

  final RankedChoice ranked;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final c = ranked.choice;
    final hits = ranked.at.toSet();
    final plain = theme.code(t.text, size: 12);
    final lit = theme
        .code(t.accentInk, size: 12)
        .copyWith(fontWeight: FontWeight.w600);
    return Tap(
      onTap: onTap,
      selected: selected,
      // What Enter puts in, plain at a glance: the accent's tint, as the
      // open row's, where a list's keyboard place is a grey step.
      fill: selected ? t.accentSoft : null,
      radius: NushiTheme.inner(NushiTheme.panel, NushiTheme.menuPad),
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: LayoutBuilder(
        builder: (context, box) => Row(
          children: [
            ConstrainedBox(
              // The name whole where it fits; the default gives way first.
              constraints: BoxConstraints(
                maxWidth: max(0.0, box.maxWidth - (c.detail.isEmpty ? 0 : 44)),
              ),
              child: Text.rich(
                TextSpan(
                  children: [
                    for (var i = 0; i < c.label.length; i++)
                      TextSpan(
                        text: c.label[i],
                        style: hits.contains(i) ? lit : plain,
                      ),
                  ],
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            if (c.detail.isNotEmpty) ...[
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  c.detail,
                  maxLines: 1,
                  softWrap: false,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.right,
                  style: theme.ui(t.textMuted, size: 12),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
