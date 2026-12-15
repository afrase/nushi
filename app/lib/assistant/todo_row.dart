import 'dart:async';

import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/status.dart' show ChatDot;
import 'package:nushi/controls/inline_edit.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/theme/theme.dart';

/// What a To do row asks of its page: its presses, its menus, and the
/// list's day for its date words.
abstract interface class TodoRowHost {
  /// The list's day, YYYY-MM-DD.
  String get day;

  /// A click on the row: it's selected with its detail open, or closed.
  void pressRow(TodoRow r);

  /// The tick box: ticks, unticks, or undoes a tick made here.
  Future<void> tick(TodoRow r);

  /// Undoes what was done to [r] here.
  Future<void> undo(TodoRow r);

  /// Edits [r]'s title in place (⋯'s Edit title, E).
  void startEdit(TodoRow r);

  /// The edit's end: [text] to save, null to cancel.
  Future<void> saveEdit(TodoRow r, String? text);

  /// [r]'s ⋯ menu.
  List<MenuEntry> menu(TodoRow r);

  /// Opens the project chat [id] an item came from; whether it's gone.
  void openChat(String id);
  bool chatGone(String id);

  /// The daemon, for its focus chat's Working chip (todo_focus.dart).
  Daemon get daemon;
}

/// One item of the To do page: its tick box, its title (one line, then
/// cut, the whole in a tooltip), at most one chip, its date, then Undo
/// and ⋯ in slots that keep their room, so nothing moves as they show. A
/// click anywhere on the row, its title too, selects it and opens its
/// detail under it; again, it closes. A row changed here shows its new
/// state and an Undo in its own slot.
class TodoRowView extends StatefulWidget {
  const new({
    required this.row,
    required this.host,
    required this.menu,
    super.key,
    this.selected = false,
    this.detail = false,
    this.editing = false,
  });

  final TodoRow row;
  final TodoRowHost host;

  /// What opens its ⋯ menu from the keyboard.
  final MenuController menu;

  /// The keyboard's place in the list, and its detail open.
  final bool selected;
  final bool detail;

  /// Its title in an edit box.
  final bool editing;

  /// The row's width under which its chip and date go under its text.
  static const metaBesideFrom = 600.0;

  @override
  State<TodoRowView> createState() => _TodoRowViewState();
}

class _TodoRowViewState extends State<TodoRowView> {
  /// Its press's node: never focused, as the list takes the keys.
  final _node = FocusNode(canRequestFocus: false, skipTraversal: true);

  @override
  void dispose() {
    _node.dispose();
    super.dispose();
  }

  TodoRow get _row => widget.row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final body = LayoutBuilder(
      builder: (context, box) {
        final wide = box.maxWidth >= TodoRowView.metaBesideFrom;
        final meta = _meta(context);
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 1),
              child: _TickBox(row: _row, host: widget.host),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 3,
                children: [_text(context), if (!wide && meta != null) meta],
              ),
            ),
            if (wide && meta != null) ...[
              const SizedBox(width: 12),
              Padding(padding: const EdgeInsets.only(top: 1), child: meta),
            ],
            const SizedBox(width: 14),
            _buttons(context),
          ],
        );
      },
    );
    // Its hover repaints it alone.
    return RepaintBoundary(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Tap(
            onTap: () => widget.host.pressRow(_row),
            focusNode: _node,
            selected: widget.selected,
            fill: widget.selected ? t.accentSoft : null,
            padding: const EdgeInsets.fromLTRB(10, 7, 6, 7),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                body,
                Disclosure(
                  open: widget.detail,
                  child: TodoDetail(row: _row, host: widget.host),
                ),
              ],
            ),
          ),
          Divider(height: 1, thickness: 1, color: t.line, indent: 40),
        ],
      ),
    );
  }

  /// Whether its text is struck: done, ticked here, or removed here.
  bool get _struck =>
      _row.entry.done && _row.mark != TodoMark.unticked ||
      _row.mark == TodoMark.ticked ||
      _row.mark == TodoMark.removed;

  Widget _text(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted =
        _row.mark != null && _row.mark != TodoMark.unticked ||
        _row.entry.done && _row.mark == null;
    final style = theme
        .ui(muted ? t.textMuted : t.text)
        .copyWith(
          decoration: _struck ? TextDecoration.lineThrough : null,
          decorationColor: t.textMuted,
        );
    final text = _row.entry.text;
    final shown = Text(
      text,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: style,
    );
    if (widget.editing) {
      // The box over the title, which keeps the row's height.
      return Stack(
        children: [
          SizedBox(
            width: double.infinity,
            child: Visibility.maintain(visible: false, child: shown),
          ),
          Positioned(
            left: 0,
            right: 0,
            top: 0,
            child: InlineEdit(
              text: text,
              style: style.copyWith(decoration: TextDecoration.none),
              onDone: (now) => widget.host.saveEdit(_row, now),
            ),
          ),
        ],
      );
    }
    return LayoutBuilder(
      builder: (context, box) {
        final cut = (TextPainter(
          text: TextSpan(text: text, style: style),
          maxLines: 1,
          textDirection: TextDirection.ltr,
          textScaler: MediaQuery.textScalerOf(context),
        )..layout(maxWidth: box.maxWidth)).didExceedMaxLines;
        return cut ? tooltip(context, text, shown) : shown;
      },
    );
  }

  /// Its chip and date, or what was done to it here; null for none.
  Widget? _meta(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = _row.entry;
    final words = switch (_row.mark) {
      TodoMark.ticked => doneWords(e.doneOn, at: _row.at),
      TodoMark.unticked => 'Back on your list',
      TodoMark.someday => 'Moved to Someday',
      TodoMark.removed => 'Removed',
      null => null,
    };
    final Widget? shown;
    if (words != null) {
      shown = Text(
        words,
        maxLines: 1,
        style: theme.ui(t.textSecondary, size: 12),
      );
    } else {
      final chip = _chip(context);
      final date = _date(context);
      shown = chip == null && date == null
          ? null
          : Wrap(
              spacing: 8,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [?chip, ?date],
            );
    }
    return shown;
  }

  /// The one chip that applies: waiting on someone, else from a project
  /// chat, else its focus chat working; none.
  Widget? _chip(BuildContext context) {
    final e = _row.entry;
    if (e.waiting.isNotEmpty) {
      final words = 'Waiting on ${e.waiting}';
      return NotePill(words, icon: Icons.hourglass_empty, tip: words);
    }
    if (e.fromChat.isNotEmpty) {
      final gone = widget.host.chatGone(e.fromChat);
      return NotePill(
        'From a chat',
        tone: NoteTone.accent,
        icon: Icons.forum_outlined,
        tip: gone
            ? 'Its chat is gone.'
            : e.fromTitle.isEmpty
            ? 'Open its chat'
            : e.fromTitle,
        onTap: gone ? null : () => widget.host.openChat(e.fromChat),
      );
    }
    if (focusOn(widget.host.daemon, e) case final side?) {
      return TodoWorking(side);
    }
    return null;
  }

  /// Its date in words, late ones marked in the needs colour.
  Widget? _date(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = _row.entry;
    final words = rowDate(e, widget.host.day);
    if (words.isEmpty) return null;
    final late = e.overdue && !e.done;
    final tip = e.done
        ? 'Done ${shortDate(e.doneOn)}'
        : 'Due ${shortDate(e.due)}';
    return tooltip(
      context,
      tip,
      Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (late) ...[
            Icon(Icons.error_outline, size: 14, color: t.needs),
            const SizedBox(width: 4),
          ],
          Text(
            words,
            maxLines: 1,
            style: theme.ui(
              late ? t.needs : t.textSecondary,
              size: 12,
              weight: late ? FontWeight.w600 : FontWeight.w400,
            ),
          ),
        ],
      ),
    );
  }

  /// Undo and ⋯, in slots that keep their room.
  Widget _buttons(BuildContext context) {
    final r = _row;
    final marked = r.mark != null;
    Widget slot({required bool show, required Widget child}) => Visibility(
      visible: show,
      maintainSize: true,
      maintainAnimation: true,
      maintainState: true,
      child: ExcludeFocus(excluding: !show, child: child),
    );
    return ControlScale.compact(
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          slot(
            show: marked,
            child: Button(
              label: 'Undo',
              tooltip: 'Undo this change',
              onPressed: marked && r.undo.isNotEmpty
                  ? () => widget.host.undo(r)
                  : null,
            ),
          ),
          const SizedBox(width: 2),
          slot(
            show: r.mark != TodoMark.removed,
            child: Menu(
              controller: widget.menu,
              entries: widget.host.menu(r),
              filter: false,
              builder: (context, open) => IconTap.line(
                LineIcon.more,
                tooltip: withKey('More for this item', '.'),
                onTap: open,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// The tick box at a row's start: the check fills at once as it's
/// pressed, before the daemon answers.
class _TickBox extends StatelessWidget {
  const new({required this.row, required this.host});

  final TodoRow row;
  final TodoRowHost host;

  @override
  Widget build(BuildContext context) {
    final on =
        row.mark == TodoMark.ticked ||
        row.entry.done && row.mark != TodoMark.unticked;
    final can = row.mark != TodoMark.removed && row.mark != TodoMark.someday;
    return TodoTickBox(
      on: on,
      onTap: can ? () => host.tick(row) : null,
      tooltip: withKey(on ? 'Not done' : 'Done', 'Space'),
    );
  }
}

/// A To do item's tick box, as the page's rows and Today's card draw it:
/// an outline, filled with the check while [on].
class TodoTickBox extends StatelessWidget {
  const new({
    required this.on,
    required this.onTap,
    required this.tooltip,
    super.key,
  });

  final bool on;
  final FutureOr<void> Function()? onTap;
  final String tooltip;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Tap(
      onTap: onTap,
      tooltip: tooltip,
      radius: NushiTheme.tag,
      tint: false,
      child: Container(
        width: 18,
        height: 18,
        decoration: BoxDecoration(
          color: on ? t.done : null,
          borderRadius: BorderRadius.circular(NushiTheme.tag),
          border: on ? null : Border.all(color: t.textMuted, width: 1.5),
        ),
        child: on ? Icon(Icons.check, size: 14, color: t.base) : null,
      ),
    );
  }
}

/// A selected row's detail, under it: where it came from and its due
/// date.
class TodoDetail extends StatelessWidget {
  const new({required this.row, required this.host, super.key});

  final TodoRow row;
  final TodoRowHost host;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = row.entry;
    final from = fromWords(e);
    final small = theme.ui(t.textMuted, size: 12);
    return Padding(
      padding: const EdgeInsets.fromLTRB(30, 10, 0, 2),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        decoration: cardBox(t),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 8,
          children: [
            Wrap(
              spacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                if (from.isNotEmpty)
                  Text(e.fromChat.isEmpty ? '$from.' : from, style: small),
                if (e.fromChat.isNotEmpty)
                  if (host.chatGone(e.fromChat))
                    Text('“${e.fromTitle}”, now gone.', style: small)
                  else
                    LinkText(
                      e.fromTitle.isEmpty ? 'its chat' : e.fromTitle,
                      size: 12,
                      onTap: () => host.openChat(e.fromChat),
                    ),
                if (e.due.isNotEmpty)
                  Text('Due ${shortDate(e.due)}.', style: small),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// A row's chip while its focus chat works: the sidebar's working mark
/// and "Working"; nothing while it doesn't.
class TodoWorking extends StatelessWidget {
  const new(this.side, {super.key});

  final ChatState side;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: side,
    builder: (context, _) {
      if (side.phase != ChatPhase.working) return const SizedBox.shrink();
      final theme = NushiTheme.of(context);
      final t = theme.t;
      return tooltip(
        context,
        'Its focus chat is working on it',
        Container(
          height: NotePill.height,
          padding: const EdgeInsets.symmetric(horizontal: 8),
          decoration: BoxDecoration(
            color: t.raised,
            borderRadius: BorderRadius.circular(NotePill.height / 2),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 6,
            children: [
              ChatDot(chat: side),
              Text('Working', style: theme.ui(t.textSecondary, size: 12)),
            ],
          ),
        ),
      );
    },
  );
}
