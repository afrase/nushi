import 'package:nushi/assistant/assistant_mcp_card.dart';
import 'package:nushi/assistant/coming_up.dart';
import 'package:nushi/assistant/last_night.dart';
import 'package:nushi/assistant/offers_card.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/day_line.dart' show dayWords;

/// Today's column (ADR 0168), in the place a chat's details panel takes
/// beside the assistant's transcript, at its width and under its rule
/// (it goes under 804, and tucks away for the panes): today's date, then
/// its cards on the pane's fill, as the details' widgets, each folding by
/// its title and dragged into its order: Offers while they're off or
/// unreadable, Coming up, Last night, and the agent's MCP servers, a card
/// that has nothing to show left out.
class TodayColumn extends StatelessWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;

  /// The assistant's chat, whose home its MCP servers are for.
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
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
          // Its cards, worded again as the assistant, its schedules and
          // dreams change and as the minute turns (a run's time, tonight's
          // slot).
          Expanded(
            child: ListenableBuilder(
              listenable: Listenable.merge([
                daemon.assistant,
                daemon.schedules,
                daemon.schedulesListed,
                daemon.dreams,
                minuteClock,
              ]),
              builder: (context, _) => PanelWidgets([
                ?offersCard(daemon),
                comingUp(daemon),
                lastNight(daemon),
                ?assistantMcpCard(chat, daemon),
              ]),
            ),
          ),
        ],
      ),
    );
  }
}
