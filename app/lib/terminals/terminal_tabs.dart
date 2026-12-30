import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart' show RenderAbstractViewport;
import 'package:nushi/controls/double_clicks.dart';
import 'package:nushi/controls/inline_edit.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;
import 'package:nushi/keys/keys.dart';
import 'package:nushi/terminals/terminal_panel.dart';
import 'package:nushi/terminals/terminals.dart';
import 'package:nushi/theme/theme.dart';

/// Closes a terminal, asking first when a program other than the shell
/// runs in it, as the daemon says when asked now ([Terminals.refresh]), or
/// as the app knew it when it can't be asked.
Future<void> closeTerminal(
  BuildContext context,
  Terminals terms,
  pb.Terminal known,
) async {
  await terms.refresh(known.chatId);
  if (!context.mounted) return;
  final t =
      terms.of(known.chatId)?.where((x) => x.id == known.id).firstOrNull ??
      known;
  if (t.program.isNotEmpty &&
      !t.exited &&
      !await confirm(
        context,
        'Close this terminal?',
        'Closing this terminal stops “${t.program}”.',
        'Close',
        destructive: true,
      )) {
    return;
  }
  if (context.mounted) await tryOrShow(context, () => terms.close(t.id));
}

/// The panel's tab bar: a tab per terminal (drag to reorder, double-click
/// to rename). New, Find and Hide stay put when the tabs scroll.
class TerminalTabs extends StatelessWidget {
  const new({
    required this.chatId,
    required this.active,
    required this.terms,
    required this.list,
    required this.onHide,
    super.key,
  });

  final String chatId;
  final pb.Terminal? active;
  final Terminals terms;
  final List<pb.Terminal> list;
  final VoidCallback onHide;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final current = active;
    // Capture a shortcut picking even the current tab before TerminalScreen
    // takes its focus request, ahead of the scroll view's layout.
    final picked = terms.focusNext;
    final names = <String>{};
    final duplicates = <String>{
      for (final tab in list)
        if (!names.add(terminalName(tab))) terminalName(tab),
    };
    return Container(
      height: 32,
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.line)),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 6),
      child: Row(
        children: [
          Expanded(
            child: LayoutBuilder(
              builder: (context, box) => ScrollConfiguration(
                behavior: ScrollConfiguration.of(context)
                    .copyWith(scrollbars: false),
                child: ReorderableListView.builder(
                  scrollDirection: Axis.horizontal,
                  buildDefaultDragHandles: false,
                  proxyDecorator: (child, _, _) => child,
                  itemCount: list.length,
                  onReorderItem: (from, to) => terms.move(chatId, from, to),
                  // Keep even distant tabs laid out for a shortcut or a new
                  // shell. Only the selected tab builds a terminal view.
                  scrollCacheExtent: ScrollCacheExtent.viewport(
                    list.length.toDouble(),
                  ),
                  itemBuilder: (context, i) => ReorderableDragStartListener(
                    key: ValueKey(list[i].id),
                    index: i,
                    child: ConstrainedBox(
                      constraints: BoxConstraints(maxWidth: box.maxWidth),
                      child: _Tab(
                        info: list[i],
                        terms: terms,
                        active: list[i].id == current?.id,
                        picked: list[i].id == picked,
                        number: i + 1,
                        duplicate: duplicates.contains(terminalName(list[i])),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
          IconTap(
            Icons.add,
            tooltip: withKey('New terminal', keyLabel(newTerminalKey)),
            onTap: () => terms.open(chatId),
          ),
          IconTap(
            Icons.search,
            tooltip: withKey('Find in terminal', keyLabel(terminalFindKey)),
            onTap: current == null
                ? null
                : () => terms.session(current).find.open(),
          ),
          IconTap(
            Icons.keyboard_arrow_down,
            tooltip: withKey('Hide terminal', keyLabel(toggleTerminalKey)),
            onTap: onHide,
          ),
        ],
      ),
    );
  }
}

class _Tab extends StatefulWidget {
  const new({
    required this.info,
    required this.terms,
    required this.active,
    required this.picked,
    required this.number,
    required this.duplicate,
  });

  final pb.Terminal info;
  final Terminals terms;
  final bool active;
  final bool picked;
  final int number;
  final bool duplicate;

  @override
  State<_Tab> createState() => _TabState();
}

class _TabState extends State<_Tab> {
  bool _renaming = false;
  final _clicks = DoubleClicks();
  (double, double, double)? _revealed;

  // Reveal only on selection or a change to the tab's actual position or
  // size. A user scrolling over to another tab can stay there on rebuild.
  void _reveal(Duration _) {
    if (!mounted || !widget.active) return;
    final box = context.findRenderObject()! as RenderBox;
    final port = RenderAbstractViewport.maybeOf(box);
    final scroll = Scrollable.maybeOf(context, axis: Axis.horizontal);
    if (port == null || scroll == null) return; // the drag proxy
    final p = scroll.position;
    final start = port.getOffsetToReveal(box, 0).offset;
    final end = start + box.size.width;
    final room = p.viewportDimension;
    final seen = (start, end, room);
    if (seen == _revealed) return;
    _revealed = seen;
    if (start < p.pixels) {
      p.jumpTo(start);
    } else if (end > p.pixels + room) {
      p.jumpTo(end - room);
    }
  }

  // A vertical mouse wheel scrolls the tabs sideways, as in Files.
  void _wheel(PointerSignalEvent event) {
    if (event is! PointerScrollEvent || event.scrollDelta.dx != 0) return;
    final scroll = Scrollable.maybeOf(context, axis: Axis.horizontal);
    if (scroll == null) return;
    GestureBinding.instance.pointerSignalResolver.register(event, (_) {
      scroll.position.pointerScroll(event.scrollDelta.dy);
    });
  }

  @override
  void dispose() {
    _clicks.dispose();
    super.dispose();
  }

  // The first click shows the tab at once; a second renames (without
  // showing it again, which would hand the keyboard to the shell). The
  // tab is the place: a click anywhere on it is near the first.
  void _tap() {
    if (_clicks.down(widget.info.id, Offset.zero)) {
      return setState(() => _renaming = true);
    }
    widget.terms.show(widget.info.chatId, widget.info.id);
  }

  void _done(String? name) {
    setState(() => _renaming = false);
    widget.terms.session(widget.info).focus.requestFocus();
    if (name != null && name != terminalName(widget.info)) {
      unawaited(
        tryOrShow(context, () => widget.terms.rename(widget.info.id, name)),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!widget.active || widget.picked) _revealed = null;
    if (widget.active) WidgetsBinding.instance.addPostFrameCallback(_reveal);
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final info = widget.info;
    final color = info.exited
        ? t.textMuted
        : widget.active
        ? t.text
        : t.textSecondary;
    final label = _renaming
        ? SizedBox(
            width: 160,
            child: InlineEdit(
              text: terminalName(info),
              style: theme.ui(t.text, size: 12),
              hint: 'Name',
              onDone: _done,
            ),
          )
        : ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 220),
            child: Text(
              terminalName(info),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(color, size: 12),
            ),
          );
    return Listener(
      onPointerSignal: _wheel,
      child: Hover(
        builder: (context, {required hover}) => Padding(
          padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 1),
          child: Tap(
            selected: widget.active,
            tooltip: withKey(
              terminalName(info),
              widget.number <= 9 ? keyLabel(altDigitKey(widget.number)) : '',
            ),
            onTap: _tap,
            padding: const EdgeInsets.only(left: 9, right: 2),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (info.program.isNotEmpty && !info.exited) ...[
                  // A command runs: not the agent, so only here.
                  tooltip(
                    context,
                    'A command is running',
                    Container(
                      width: 6,
                      height: 6,
                      decoration: BoxDecoration(
                        color: t.running,
                        shape: BoxShape.circle,
                      ),
                    ),
                  ),
                  const SizedBox(width: 6),
                ],
                Flexible(child: label),
                // Keep the number out of the editable name and visible even
                // when the label is ellipsized. It matches the tab shortcut.
                if (widget.duplicate && !_renaming) ...[
                  const SizedBox(width: 6),
                  Text(
                    '${widget.number}',
                    style: theme.code(t.textMuted, size: 11),
                  ),
                ],
                if (info.exited) ...[
                  const SizedBox(width: 6),
                  Text(
                    info.exitCode < 0 ? 'killed' : 'exit ${info.exitCode}',
                    style: theme.code(t.textMuted, size: 11),
                  ),
                ],
                Opacity(
                  opacity: hover || widget.active ? 1 : 0,
                  child: IconTap(
                    Icons.close,
                    size: 12,
                    tooltip: withKey('Close', keyLabel(closeTerminalKey)),
                    onTap: () => closeTerminal(context, widget.terms, info),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
