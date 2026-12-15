import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_row.dart' show TodoTickBox;
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/panel_widgets.dart' show PanelType;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

// The To do card's parts (todo_today_card.dart): an item's line, and the
// lines it shows in their place.

/// An item ticked on the card: the item as it was, and the tick's id for
/// its Undo (empty while the tick is on its way).
class TickedItem {
  new(this.entry);

  final TodoEntry entry;
  String undo = '';
}

/// What a click on an item's title does.
const showOnTodo = 'Show it on the To do page';

/// How far an item's line reaches into the card's padding, as Notes'
/// rows do, so its text lines up with the card's title.
const _inset = 6.0;

/// One item: its tick box, its title on one line (cut, the whole in a
/// tooltip; a click shows it on the To do page), its date on the right;
/// ticked here, struck, with an Undo in the date's place.
class TodoCardItem extends StatelessWidget {
  const new({
    required this.entry,
    required this.day,
    required this.ticked,
    required this.onTick,
    required this.onUndo,
    required this.onShow,
    super.key,
  });

  final TodoEntry entry;
  final String day;
  final bool ticked;
  final Future<void> Function() onTick;
  final Future<void> Function()? onUndo;
  final VoidCallback onShow;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final style = theme
        .ui(ticked ? t.textMuted : t.text)
        .copyWith(
          decoration: ticked ? TextDecoration.lineThrough : null,
          decorationColor: t.textMuted,
        );
    final date = dueLabel(entry.due, day);
    final late = entry.overdue;
    return Padding(
      padding: const EdgeInsets.fromLTRB(8 - _inset, 2, 10, 2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 5, left: _inset),
            child: TodoTickBox(
              on: ticked,
              onTap: onTick,
              tooltip: ticked ? 'Not done' : 'Done',
            ),
          ),
          const SizedBox(width: 8 - _inset),
          Expanded(
            child: LayoutBuilder(
              builder: (context, box) {
                final cut =
                    (TextPainter(
                          text: TextSpan(text: entry.text, style: style),
                          maxLines: 1,
                          textDirection: Directionality.of(context),
                          textScaler: MediaQuery.textScalerOf(context),
                        )..layout(maxWidth: box.maxWidth - 2 * _inset))
                        .didExceedMaxLines;
                return Tap(
                  onTap: onShow,
                  tooltip: cut ? '${entry.text}\n$showOnTodo' : showOnTodo,
                  padding: const EdgeInsets.symmetric(
                    horizontal: _inset,
                    vertical: 4,
                  ),
                  child: Text(
                    entry.text,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  ),
                );
              },
            ),
          ),
          const SizedBox(width: 6),
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: ticked
                ? LinkText(
                    'Undo',
                    size: PanelType.detail,
                    tooltip: 'Undo this tick',
                    onTap: onUndo,
                  )
                : date.isEmpty
                ? const SizedBox.shrink()
                : Text(
                    date,
                    style: theme.ui(
                      late ? t.needs : t.textMuted,
                      size: PanelType.detail,
                      weight: late ? FontWeight.w600 : null,
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

/// What the card says in its items' place, and the press that changes
/// it: [failed] in the failure's ink; with no [label], words alone.
class TodoCardLine extends StatelessWidget {
  const new({
    required this.words,
    super.key,
    this.label,
    this.onPress,
    this.failed = false,
  });

  final String words;
  final String? label;
  final FutureOr<void> Function()? onPress;
  final bool failed;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        Text(words, style: theme.ui(failed ? t.crashed : t.textSecondary)),
        if (label case final l?) Button(label: l, onPressed: onPress),
      ],
    );
  }
}

/// Three items' shapes while the daemon lists the list: a box and a line
/// each.
class TodoCardLoading extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => Shimmer(
    // Its boxes where the items' tick boxes stand.
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 12,
      children: [
        for (final w in const [0.75, 0.6, 0.68])
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Row(
              spacing: 8,
              children: [
                const Skeleton.block(width: 18, height: 18),
                Expanded(child: Skeleton.line(widthFactor: w)),
              ],
            ),
          ),
      ],
    ),
  );
}
