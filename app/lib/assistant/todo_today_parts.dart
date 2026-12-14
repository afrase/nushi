import 'dart:async';

import 'package:nushi/assistant/schedule_words.dart' show clockWords;
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_row.dart' show TodoTickBox;
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/assistant/two_lines.dart';
import 'package:nushi/chats/panel_widgets.dart' show PanelType;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

// The To do today card's parts (todo_today_card.dart): the lit pick, the
// other picks' lines, and the lines it shows in their place.

/// A pick ticked here: the item as it was, when, and the tick's id for
/// its Undo (empty while the tick is on its way).
class TickedPick {
  new(this.entry, this.at);

  final TodoEntry entry;
  final DateTime at;
  String undo = '';
}

/// Where a pick's text starts, past its tick box: the first step and the
/// buttons line up with it.
const double _textStart = 18 + 8;

/// What a click on a pick's line does.
const focusOnIt = 'Focus on this one';

/// How far a pick's line reaches into the card's padding, as Notes' rows
/// do, so its text lines up with the lit pick's.
const _inset = 6.0;

/// What a pick's date says under its text on the lit pick: "Due today",
/// "Due Thu", "2 days late"; empty for none.
String litDate(TodoEntry e, String day) {
  if (e.due.isEmpty) return '';
  final words = dueWords(e.due, day);
  if (e.overdue) return words;
  final near = words == 'Today' || words == 'Tomorrow';
  return 'Due ${near ? words.toLowerCase() : words}';
}

/// A pick's text: bold on the lit one, struck once ticked.
TextStyle _pickText(
  NushiTheme theme, {
  required bool lit,
  required bool struck,
}) {
  final t = theme.t;
  return theme
      .ui(
        struck
            ? t.textMuted
            : lit
            ? t.text
            : t.textSecondary,
        weight: lit ? FontWeight.w600 : FontWeight.w400,
      )
      .copyWith(
        decoration: struck ? TextDecoration.lineThrough : null,
        decorationColor: t.textMuted,
      );
}

/// The lit pick, on the accent's soft fill: its tick box, its text (two
/// lines, then cut) with its date under it, its first step, then Do it
/// and Open; ticked here, struck with "Done 09:31", and Undo in Do it's
/// place, Open's room kept.
class TodoLitPick extends StatelessWidget {
  const new({
    required this.entry,
    required this.day,
    required this.ticked,
    required this.onTick,
    required this.onUndo,
    required this.onDoIt,
    required this.onOpen,
    super.key,
    this.doItTip = '',
    this.openTip = '',
  });

  final TodoEntry entry;
  final String day;
  final TickedPick? ticked;
  final Future<void> Function() onTick;
  final Future<void> Function()? onUndo;

  /// Do it and Open (todo_focus.dart); null when they can't act, their
  /// tooltips saying why.
  final Future<void> Function()? onDoIt;
  final Future<void> Function()? onOpen;
  final String doItTip;
  final String openTip;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final done = ticked;
    final date = done != null
        ? 'Done ${clockWords(done.at)}'
        : litDate(entry, day);
    final late = done == null && entry.overdue;
    return Container(
      padding: const EdgeInsets.fromLTRB(8, 9, 10, 10),
      decoration: BoxDecoration(
        color: t.accentSoft,
        borderRadius: BorderRadius.circular(NushiTheme.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 1),
                child: TodoTickBox(
                  on: done != null,
                  onTap: onTick,
                  tooltip: done != null ? 'Not done' : 'Done',
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 2,
                  children: [
                    TwoLines(
                      entry.text,
                      style: _pickText(theme, lit: true, struck: done != null),
                    ),
                    if (date.isNotEmpty)
                      Row(
                        spacing: 4,
                        children: [
                          if (late)
                            Icon(Icons.error_outline, size: 13, color: t.needs),
                          Text(
                            date,
                            style: theme.ui(
                              late ? t.needs : t.textSecondary,
                              size: PanelType.detail,
                              weight: late ? FontWeight.w600 : null,
                            ),
                          ),
                        ],
                      ),
                  ],
                ),
              ),
            ],
          ),
          if (entry.step.isNotEmpty && done == null) ...[
            const SizedBox(height: 8),
            Padding(
              padding: const EdgeInsets.only(left: _textStart),
              child: TodoFirstStep(entry.step),
            ),
          ],
          const SizedBox(height: 10),
          Padding(
            padding: const EdgeInsets.only(left: _textStart),
            child: Row(
              spacing: 6,
              children: [
                if (done != null)
                  Button(
                    label: 'Undo',
                    icon: Icons.undo,
                    roomFor: const ['Do it', 'Undo'],
                    tooltip: 'Undo this tick',
                    onPressed: onUndo,
                  )
                else
                  Button(
                    label: 'Do it',
                    kind: ButtonKind.primary,
                    icon: Icons.play_arrow,
                    roomFor: const ['Do it', 'Undo'],
                    runningLabel: 'Do it',
                    tooltip: doItTip,
                    onPressed: onDoIt,
                  ),
                Visibility(
                  visible: done == null,
                  maintainSize: true,
                  maintainAnimation: true,
                  maintainState: true,
                  child: ExcludeFocus(
                    excluding: done != null,
                    child: Button(
                      label: 'Open',
                      icon: Icons.forum_outlined,
                      runningLabel: 'Open',
                      tooltip: openTip,
                      onPressed: onOpen,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// A lit pick's first step, in a quote's fill: a flag, "First step" in
/// the accent, then the step (two lines, then cut).
class TodoFirstStep extends StatelessWidget {
  const new(this.step, {super.key});

  final String step;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Container(
      padding: const EdgeInsets.fromLTRB(8, 6, 10, 7),
      decoration: BoxDecoration(
        color: t.quote,
        borderRadius: BorderRadius.circular(NushiTheme.tag),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 6,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(Icons.flag_outlined, size: 14, color: t.accent),
          ),
          Expanded(
            child: TwoLines(
              step,
              lead: TextSpan(
                text: 'First step  ',
                style: theme.ui(t.accent, weight: FontWeight.w600),
              ),
              style: theme.ui(t.text),
            ),
          ),
        ],
      ),
    );
  }
}

/// One of the other picks: its tick box, its text (two lines, then cut;
/// a click lights it), its date on the right; ticked here, struck, with
/// an Undo in the date's place.
class TodoPickLine extends StatelessWidget {
  const new({
    required this.entry,
    required this.day,
    required this.ticked,
    required this.onTick,
    required this.onUndo,
    required this.onLight,
    super.key,
  });

  final TodoEntry entry;
  final String day;
  final bool ticked;
  final Future<void> Function() onTick;
  final Future<void> Function()? onUndo;
  final VoidCallback? onLight;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final style = _pickText(theme, lit: false, struck: ticked);
    final date = rowDate(entry, day);
    final late = entry.overdue;
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(8 - _inset, 0, 10, 0),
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
                  final cut = TwoLines.cut(
                    context,
                    entry.text,
                    style,
                    box.maxWidth - 2 * _inset,
                  );
                  return Tap(
                    onTap: onLight,
                    tooltip: onLight == null
                        ? ''
                        : cut
                        ? '${entry.text}\n$focusOnIt'
                        : focusOnIt,
                    padding: const EdgeInsets.symmetric(
                      horizontal: _inset,
                      vertical: 4,
                    ),
                    child: TwoLines(entry.text, style: style, tip: false),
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
      ),
    );
  }
}

/// What the card says in its picks' place, and the press that changes
/// it: "Nothing picked for today." and Pick three; [failed] in the
/// failure's ink; with no [label], words alone.
class TodoCardLine extends StatelessWidget {
  const new({
    required this.words,
    super.key,
    this.label,
    this.onPress,
    this.tooltip = '',
    this.failed = false,
  });

  final String words;
  final String? label;
  final FutureOr<void> Function()? onPress;
  final String tooltip;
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
        if (label case final l?)
          Button(label: l, tooltip: tooltip, onPressed: onPress),
      ],
    );
  }
}

/// Three picks' shapes while the daemon lists the list: the lit one's
/// box, then two lines.
class TodoCardLoading extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => Shimmer(
    // Its boxes where the picks' tick boxes stand.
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
