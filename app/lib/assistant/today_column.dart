import 'package:nushi/assistant/assistant_mcp_card.dart';
import 'package:nushi/assistant/coming_up.dart';
import 'package:nushi/assistant/notes.dart';
import 'package:nushi/assistant/notes_card.dart';
import 'package:nushi/assistant/offers_card.dart';
import 'package:nushi/assistant/todo_today_card.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/day_line.dart' show dayWords;
import 'package:nushi/window/beside_fit.dart' show PaneSpec;

/// Today starts wider than a chat's fixed details panel (ADR 0092) so
/// task titles have room beside their due dates. Dragging the left edge
/// saves the width under `today`; narrowing the window doesn't.
const todayColumn = PaneSpec('today', initial: 480, min: 320, cap: 560);

/// Today's cards sit beside the assistant's transcript (ADR 0168). Without
/// other panes the transcript keeps 484 points. The column narrows to
/// [todayColumn]'s minimum before it hides.
///
/// Below the date, each card folds by its title and can be dragged into
/// order. To do comes first by default, then Offers while off or unreadable,
/// Coming up, Notes and the agent's MCP servers. The column keeps the notes
/// list current while visible. Dream runs appear on Memory, not here.
class TodayColumn extends StatefulWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;

  /// The assistant's chat, whose home its notes and MCP servers are in.
  final ChatState chat;

  @override
  State<TodayColumn> createState() => _TodayColumnState();
}

class _TodayColumnState extends State<TodayColumn> {
  NotesWatch? _notes;

  Daemon get daemon => widget.daemon;
  ChatState get chat => widget.chat;

  /// Notes' listing, made as the column first shows; none on the phone.
  NotesWatch? _notesWatch() {
    if (daemon.remote) return null;
    return _notes ??= NotesWatch(daemon, chat);
  }

  @override
  void didUpdateWidget(TodayColumn old) {
    super.didUpdateWidget(old);
    if (old.chat != chat || old.daemon != daemon) {
      _notes?.dispose();
      _notes = null;
    }
  }

  @override
  void dispose() {
    _notes?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final notes = _notesWatch();
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ColoredBox(
      color: t.base,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              PanelType.side,
              14,
              PanelType.side,
              2,
            ),
            // The day turns over at midnight with the window open.
            child: ListenableBuilder(
              listenable: minuteClock,
              builder: (context, _) => Text(
                dayWords(clock()),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.text, size: 14, weight: FontWeight.w600),
              ),
            ),
          ),
          // Its cards, worded again as the assistant and its schedules
          // change and as the minute turns (a run's time, tonight's slot).
          Expanded(
            child: ListenableBuilder(
              listenable: Listenable.merge([
                daemon.assistant,
                daemon.schedules,
                daemon.schedulesListed,
                daemon.todo,
                ?notes,
                minuteClock,
              ]),
              builder: (context, _) => PanelWidgets(
                leading: const {todoCardTitle},
                [
                  ?todoTodayCard(daemon),
                  ?offersCard(daemon),
                  comingUp(daemon),
                  ?notesCard(notes, chat, daemon),
                  assistantMcpCard(chat, daemon),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
