import 'dart:math';

import 'package:nushi/controls/card_list.dart';
import 'package:nushi/controls/controls.dart' as controls show tooltip;
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

/// The title of a widget to open and scroll into view once it's built (the
/// palette's Artifacts…); cleared once it is.
final ValueNotifier<String?> revealWidget = runValue(null);

/// The details panel's type and room (ADR 0092): a widget's title and its
/// rows at the sidebar's size (the theme's own 13), what's said about a
/// row a step smaller, the side margin, a card's own and the gap a row
/// takes.
abstract final class PanelType {
  static const detail = 12.0;

  /// The panel's text sits this far in from its sides.
  static const side = 16.0;

  /// A widget's card sits this far in from the panel's sides and top, and
  /// from the next card (ADR 0111); its text is the rest of [side] inside
  /// it.
  static const inset = 8.0;

  /// Above and below each row's line.
  static const rowGap = 3.0;
}

/// The details panel's widgets in the order they were dragged into
/// (remembered in [widgetOrder]; widgets it doesn't name go last, but
/// those in [leading], which go first), one under another in the pane's
/// details column, each a card of its own on the pane's fill with a gap
/// between them (ADR 0111; flat with hairlines until then, ADR 0092). A
/// widget is moved by dragging its title.
class PanelWidgets extends StatelessWidget {
  const new(this.widgets, {super.key, this.leading = const {}});

  final List<PanelWidget> widgets;

  /// Titles that go first until dragged: a card new to a place that is
  /// its first (Today's To do today) stays first though an order was
  /// saved before it came.
  final Set<String> leading;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: widgetOrder,
    builder: (context, saved, _) {
      final byTitle = {for (final w in widgets) w.title: w};
      final unsaved = byTitle.keys.where((k) => !saved.contains(k));
      final titles = [
        ...unsaved.where(leading.contains),
        ...saved.where(byTitle.containsKey),
        ...unsaved.where((k) => !leading.contains(k)),
      ];
      // The details panel is dense: its controls are compact (ADR 0122).
      return ControlScale.compact(
        child: CardList(
          // Each card brings the gap under it.
          padding: const EdgeInsets.only(top: PanelType.inset),
          // A widget asked for is there to scroll to.
          onReorder: (from, to) =>
              widgetOrder.value = reordered(saved, titles, from, to),
          children: [
            for (final (i, title) in titles.indexed) byTitle[title]!.at(i),
          ],
        ),
      );
    },
  );
}

/// One of the details panel's widgets: a rounded card (ADR 0111), its
/// title in the text color with a small triangle after it that folds it
/// (remembered in [collapsedWidgets]) and [summary] on its right while
/// folded; then rows of a quiet label on the left and a value on the
/// right (a row without a label is a line of its own). With [onTap] the
/// rows are a button; [action] (a small button) sits on the title's right
/// while open. The title drags it among the others: the open hand over
/// it, the closed one while dragged, and the grip on the right under the
/// pointer, in its summary's place.
class PanelWidget extends StatelessWidget {
  const new({
    required this.title,
    required this.rows,
    super.key,
    this.summary,
    this.onTap,
    this.action,
    this.index = 0,
    this.note,
    this.tooltip,
    this.label,
  });

  /// This widget as the [i]th of the list, which its title row drags in.
  PanelWidget at(int i) => PanelWidget(
    key: ValueKey(title),
    title: title,
    rows: rows,
    summary: summary,
    onTap: onTap,
    action: action,
    index: i,
    note: note,
    tooltip: tooltip,
    label: label,
  );

  /// What the title says, when not [title] (which keys the widget's order
  /// and folding): "Pull requests" with two or more.
  final String? label;

  /// The title's tooltip, worded as it's hovered (a time in it is
  /// current).
  final String Function()? tooltip;

  /// What the widget says when it has nothing to offer ("Not a git
  /// repository"): one line, its title and this, nothing to open.
  final String? note;

  final String title;
  final List<(String?, Object)> rows;
  final Widget? summary;
  final VoidCallback? onTap;
  final Widget? action;
  final int index;

  /// Opens this widget (asked by [revealWidget]) and, once laid out, scrolls
  /// it into view.
  void _reveal(BuildContext context, {required bool open}) =>
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (revealWidget.value != title) return;
        if (!open) {
          collapsedWidgets.value = {...collapsedWidgets.value}..remove(title);
          return; // open now: built again, and revealed then
        }
        revealWidget.value = null;
        if (context.mounted) {
          Scrollable.ensureVisible(context, duration: Motion.standard);
        }
      });

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted);
    Widget titleText = Text(
      label ?? title,
      style: theme.ui(t.text, weight: FontWeight.w500),
    );
    if (tooltip case final words?) titleText = _HoverTip(words, titleText);
    if (note case final n?) {
      return _Section(
        index: index,
        open: false,
        folds: false,
        onToggle: null,
        title: titleText,
        summary: controls.tooltip(
          context,
          n,
          Text(n, maxLines: 1, overflow: TextOverflow.ellipsis, style: muted),
        ),
        body: const SizedBox.shrink(),
      );
    }
    return ListenableBuilder(
      listenable: Listenable.merge([collapsedWidgets, revealWidget]),
      builder: (context, _) {
        final collapsed = collapsedWidgets.value;
        final open = !collapsed.contains(title);
        if (revealWidget.value == title) _reveal(context, open: open);
        return _Section(
          index: index,
          open: open,
          onToggle: () => collapsedWidgets.toggle(title),
          title: titleText,
          summary: summary,
          action: action,
          body: Tap(
            onTap: onTap,
            tint: false,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final (label, v) in rows)
                  Padding(
                    // A row's own key: its state (a list it opened) stays
                    // as rows come and go above it.
                    key: v is Widget && v.key is LocalKey ? v.key : null,
                    padding: const EdgeInsets.symmetric(
                      vertical: PanelType.rowGap,
                    ),
                    child: label == null
                        ? (v is String ? Text(v, style: muted) : v as Widget)
                        : PanelRow(label, v),
                  ),
              ],
            ),
          ),
        );
      },
    );
  }
}

/// A widget's row of a quiet [label] on the left and its value on the
/// right: [value] a String in `text`, else a widget (a menu's opener sits
/// flush with the row). For a row made of two, as the Changes widget's last
/// with the row that eases in under it.
class PanelRow extends StatelessWidget {
  const new(this.label, this.value, {super.key});

  final String label;
  final Object value;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final v = value;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: theme.ui(t.textSecondary)),
        const SizedBox(width: 12),
        Expanded(
          child: Align(
            alignment: Alignment.centerRight,
            child: v is String
                ? Text(v, style: theme.ui(t.text))
                : FlushMenus(child: v as Widget),
          ),
        ),
      ],
    );
  }
}

/// A widget's look ([PanelWidget]): a card on the pane's fill, a card's
/// fill and corners and no outline (ADR 0111), [PanelType.inset] in from
/// the panel's sides with that gap under it; a [title] row that folds it
/// ([onToggle]; a triangle after the title while it [folds]) and drags
/// it, [action] on that row's right while [open] and [summary] while
/// folded, then [body] while [open]; folded, it's a short card, its title
/// in its middle. Under the pointer, or while dragged, the [DragGrip]
/// takes the summary's place on the right (ADR 0092's amendment): the
/// card is plain at rest, and the grip says the title drags. An [action]
/// (a button) stays, the grip left of it, so it can still be clicked, and
/// a menu it opens keeps the grip there while the pointer is on the menu.
///
/// Folding is one motion on one clock: the card's foot moves one way, the
/// title and the rows stay where they are (the rows go under the foot),
/// and the cards below follow the foot.
class _Section extends StatefulWidget {
  const new({
    required this.title,
    required this.open,
    required this.onToggle,
    required this.body,
    required this.index,
    this.summary,
    this.action,
    this.folds = true,
  });

  final Widget title;
  final bool open;
  final bool folds;
  final VoidCallback? onToggle;
  final Widget body;
  final Widget? summary;
  final Widget? action;
  final int index;

  @override
  State<_Section> createState() => _SectionState();
}

class _SectionState extends State<_Section> {
  /// The card's text sits this far in from its sides.
  static const double _side = PanelType.side - PanelType.inset;

  /// The title's line: as tall as a small icon button (a 14 icon with 5
  /// round it), so the one an [_Section.action] puts there (the Pull
  /// request widget's ⋯) fits it, and the row is one height whatever sits
  /// on its right: a button 24 high giving way to a summary 18 high made
  /// the row shorter and moved the title as the widget folded.
  static const double _line = 24;

  /// Over the title's line, and under it while folded: the title's text
  /// (18 high in its 24) has 12 over it, and as much under it folded.
  static const double _over = 9;

  /// Under the title's line while open, over the rows: 6 under the text.
  static const double _under = 3;

  /// A menu of the action's is open: the pointer on it has left the widget,
  /// but the title row keeps its hovered look.
  bool _menuOpen = false;

  @override
  void didUpdateWidget(_Section old) {
    super.didUpdateWidget(old);
    // A menu gone with its button (the widget folded) says nothing as it
    // closes.
    if (!widget.open || widget.action == null) _menuOpen = false;
  }

  /// The [_Section.action], the grip left of it while [grip]. It stays the
  /// same element as the pointer comes and goes (a menu it opened would
  /// close with it), and its menus open under it, ending at its edge. As
  /// the card folds it narrows and fades with it ([open] of the way
  /// open), so the grip slides to the row's end, where it stands folded,
  /// instead of jumping there as the card is pressed.
  Widget _action(Widget action, {required bool grip, required double open}) =>
      Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (grip) ...[const DragGrip(), SizedBox(width: 10 * open)],
          ClipRect(
            key: const ValueKey('action'),
            child: Align(
              alignment: Alignment.centerLeft,
              widthFactor: open,
              child: Opacity(
                opacity: open,
                child: NotificationListener<MenuOpened>(
                  onNotification: (n) {
                    setState(() => _menuOpen = n.open);
                    return false;
                  },
                  child: TrailingMenus(child: action),
                ),
              ),
            ),
          ),
        ],
      );

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    // A card, dragged too; the gap under it isn't its, nor the pointer's.
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        PanelType.inset,
        0,
        PanelType.inset,
        PanelType.inset,
      ),
      // One motion, from 0 folded to 1 open, folds the card and turns its
      // triangle, eased the same both ways: a fold that ran a second clock
      // for the title's gap moved the rows down before they went.
      child: TweenAnimationBuilder<double>(
        tween: Tween(end: widget.open ? 1 : 0),
        duration: reduceMotion(context) ? Duration.zero : Motion.standard,
        curve: Motion.size,
        builder: (context, open, _) => _card(t, open),
      ),
    );
  }

  /// The card, [open] of the way open.
  Widget _card(Tokens t, double open) {
    final w = widget;
    // Folded and still, the title is the whole card, and so is its pressed
    // fill: as much under it as over it. Otherwise the title keeps its
    // open gap and the rows stay under it while the room they show folds
    // from their height to nothing (they end 10 from the card's foot, a
    // gap that folds with them); the rest of the folded title's gap grows
    // under them as they go, so the foot moves one way.
    final shut = !w.open && open == 0;
    return DragTitle(
      index: w.index,
      onTap: w.onToggle,
      held: _menuOpen,
      radius: 0,
      padding: EdgeInsets.fromLTRB(_side, _over, _side, shut ? _over : _under),
      card: (context, row) => Container(
        decoration: cardBox(t),
        // The title's pressed fill runs to the card's edges and takes
        // its corners, so the card clips it.
        clipBehavior: Clip.antiAlias,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            row,
            if (!shut) ...[
              Fold(
                factor: open,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(_side, 0, _side, 10),
                  child: w.body,
                ),
              ),
              if (open < 1) SizedBox(height: (_over - _under) * (1 - open)),
            ],
          ],
        ),
      ),
      title: (context, {required grip}) => ConstrainedBox(
        constraints: const BoxConstraints(minHeight: _line),
        child: Row(
          children: [
            w.title,
            if (w.folds) ...[const SizedBox(width: 2), _Triangle(open)],
            const SizedBox(width: 12),
            Expanded(
              child: Align(
                alignment: Alignment.centerRight,
                child: switch (w.action) {
                  // Until the card is folded and still.
                  final action? when !shut => _action(
                    action,
                    grip: grip,
                    open: open,
                  ),
                  _ when grip => const DragGrip(),
                  _ => w.open ? null : w.summary,
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// The small filled triangle after a folding widget's title, as Claude
/// Code's rail has it: right while folded, down while open, turning
/// between as the card folds ([open] of the way open).
class _Triangle extends StatelessWidget {
  const new(this.open);

  final double open;

  @override
  Widget build(BuildContext context) => Transform.rotate(
    angle: open * pi / 2,
    child: Icon(
      Icons.arrow_right,
      size: 18,
      color: NushiTheme.of(context).t.textMuted,
    ),
  );
}

/// A tooltip worded again each time the pointer comes in.
class _HoverTip extends StatefulWidget {
  const new(this.words, this.child);

  final String Function() words;
  final Widget child;

  @override
  State<_HoverTip> createState() => _HoverTipState();
}

class _HoverTipState extends State<_HoverTip> {
  @override
  Widget build(BuildContext context) => MouseRegion(
    onEnter: (_) => setState(() {}),
    child: tooltip(context, widget.words(), widget.child),
  );
}
