import 'package:nushi/assistant/todo_focus.dart' show todoOpenNote;
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

// What the transcript shows of To do items' focus chats (API 173): in
// the assistant's main chat, what a focus chat did with its item, a
// notice with Open.

/// Whether [item] is one of the To do notices a focus chat's result
/// gives the main chat.
bool isTodoNotice(Item item) =>
    item.kind == ItemKind.ITEM_KIND_NOTICE &&
    const {'todo_done', 'todo_waiting', 'todo_result'}.contains(item.status);

/// A To do notice's first line and its result ('' for none): the daemon
/// sends the result on a line of its own, after "Result: ". An older
/// daemon's "Step: " line is left out.
({String first, String result}) todoNoticeParts(Item item) {
  final lines = item.text.split('\n');
  const mark = 'Result: ';
  final result =
      lines
          .skip(1)
          .where((l) => l.startsWith(mark))
          .map((l) => l.substring(mark.length).trim())
          .firstOrNull ??
      '';
  return (first: lines.first, result: result);
}

/// What a focus chat did with its item, in the main chat: a chip with a
/// check (done), an hourglass (waiting) or a note (a result) and its
/// first line, Open beside it on the Mac (its focus chat, through
/// OpenTodoFocus by the item's note), then "Result" in bold with its
/// text on lines of its own, so a narrow pane wraps it instead of
/// cutting it in the chip.
class TodoNotice extends StatelessWidget {
  const new(this.item, this.chat, this.daemon, {super.key});

  final Item item;
  final ChatState chat;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final (icon, tone) = switch (item.status) {
      'todo_done' => (Icons.check, NoteTone.done),
      'todo_waiting' => (Icons.hourglass_empty, NoteTone.quiet),
      _ => (Icons.sticky_note_2_outlined, NoteTone.quiet),
    };
    final parts = todoNoticeParts(item);
    final note = item.options.firstOrNull?.id ?? '';
    final open = !daemon.remote && note.isNotEmpty;
    return Align(
      alignment: Alignment.centerLeft,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 6,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              NotePill(parts.first, icon: icon, tone: tone, tip: parts.first),
              if (open)
                PillButton(
                  label: 'Open',
                  small: true,
                  tooltip: 'Open its focus chat',
                  onPressed: () => todoOpenNote(context, daemon, note),
                ),
            ],
          ),
          if (parts.result.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(left: 4),
              child: Text.rich(
                TextSpan(
                  children: [
                    TextSpan(
                      text: 'Result ',
                      style: theme.ui(
                        t.text,
                        size: 13,
                        weight: FontWeight.w600,
                      ),
                    ),
                    TextSpan(
                      text: parts.result,
                      style: theme.ui(t.textSecondary, size: 13),
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}
