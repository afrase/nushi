import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The details panel's MCP widget: the servers the agent uses in the chat's
/// folder, each with its state and its switch for the project (a change
/// reaches the chat when it restarts, which the widget then offers where
/// the daemon says so: Deshi's chats take it with their next message);
/// "Manage…" opens the MCP servers view. Claude's, Ante's (no switch:
/// Ante can't turn one off) and PiG's; an agent whose MCP config Nushi
/// doesn't read gets a note, and so does one that isn't installed (its
/// CLI gone, its config perhaps not), which MCP servers has no part for:
/// no check that can't run, no Manage… to a page without it. Titled
/// [title] (Today's column says "MCP servers"); in the assistant's home
/// in its words (McpHome), Manage… opening the page on its agent.
PanelWidget mcpWidget(ChatState chat, Daemon daemon, {String title = 'MCP'}) {
  final known = knownAgents[chat.agent];
  if (known?.mcp == false) {
    return PanelWidget(
      title: title,
      rows: const [],
      // One built into Nushi, from a daemon that gave it none yet.
      note: known!.builtIn
          ? '${chat.agentName} has none'
          : "In ${chat.agentName}'s own config",
    );
  }
  if (known != null && !installed(known)) {
    return PanelWidget(
      title: title,
      rows: const [],
      note: '${chat.agentName} isn’t installed',
    );
  }
  final list = McpServers.of(daemon, chat.folder, agent: chat.agent);
  return PanelWidget(
    title: title,
    summary: ListenableBuilder(
      listenable: list,
      builder: (context, _) => Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          for (final s in list.used.take(12)) McpDot(s, ready: list.ready(s)),
        ],
      ),
    ),
    rows: [(null, _Servers(list, daemon, chat))],
  );
}

class _Servers extends StatelessWidget {
  const new(this.list, this.daemon, this.chat);

  final McpServers list;
  final Daemon daemon;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted, size: 12);
    final home = list.inHome;
    // The home's page opens on the assistant's agent, the part these are.
    void manage() => home
        ? daemon.showMcp(list.folder, agent: list.agent)
        : daemon.showMcp(list.folder);
    return ListenableBuilder(
      listenable: list,
      builder: (context, _) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (!list.loaded && list.checking)
            _Loading(switches: list.shape.offSwitch)
          else if (list.loaded && list.used.isEmpty)
            Text(
              home
                  ? 'No MCP servers. Mail, calendar and the like come from '
                        'MCP servers you add.'
                  : 'No MCP servers. Choose Manage… to add one.',
              style: muted,
            ),
          if (list.error.isNotEmpty && !list.checking) ...[
            Text(list.error, style: theme.ui(t.crashed, size: 12)),
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Button(label: 'Try again', onPressed: list.refresh),
              ),
            ),
          ],
          for (final s in list.used)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: _rowGap),
              child: Row(
                children: [
                  McpDot(s, ready: list.ready(s)),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(
                      s.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.ui(t.text, size: 12),
                    ),
                  ),
                  if (checkingOf(s))
                    BusyWords(list.stateIn(s, t).$1)
                  else
                    tooltip(
                      context,
                      list.ready(s)
                          ? list.readyTip
                          : s.untrusted
                          ? McpServers.untrustedNote(list.agent, home: home)
                          : {'failed', 'needs_auth'}.contains(s.state)
                          ? s.detail
                          : '',
                      Text(list.stateIn(s, t).$1, style: muted),
                    ),
                  // Toggle has no side padding of its own; a state with
                  // no switch after it ends at the card's edge.
                  if (list.shape.offSwitch && !s.untrusted)
                    const SizedBox(width: 8),
                  McpSwitch(list, s, label: false),
                ],
              ),
            ),
          if (chat.mcpChanged && !chat.archived)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Row(
                children: [
                  Expanded(
                    child: Text('Applies when the chat restarts', style: muted),
                  ),
                  ReloadButton(chat, daemon),
                ],
              ),
            ),
          const SizedBox(height: 4),
          Align(
            alignment: Alignment.centerLeft,
            // In the home with none, the way to add one.
            child: Button(
              label: home && list.loaded && list.used.isEmpty
                  ? 'Add…'
                  : 'Manage…',
              onPressed: manage,
            ),
          ),
        ],
      ),
    );
  }
}

/// Over and under a server's row.
const _rowGap = 2.0;

/// The servers' rows while the folder's are first read: a fixed two (how
/// many is unknown), each a dot, a name, its state's words and, where the
/// agent has one, a switch, at a row's padding and height, so the first
/// rows take their place without a move.
class _Loading extends StatelessWidget {
  const new({required this.switches});

  final bool switches;

  @override
  Widget build(BuildContext context) => Shimmer(
    child: Column(
      children: [
        for (final (name, state) in const [(0.55, 56.0), (0.4, 64.0)])
          Padding(
            padding: const EdgeInsets.symmetric(vertical: _rowGap),
            child: Row(
              children: [
                // McpDot's: 7 round, 2 round it.
                const Padding(
                  padding: EdgeInsets.all(2),
                  child: Skeleton.block(
                    width: 7,
                    height: 7,
                    radius: NushiTheme.pill,
                  ),
                ),
                const SizedBox(width: 6),
                Expanded(child: Skeleton.line(size: 12, widthFactor: name)),
                Skeleton.line(size: 12, width: state),
                if (switches) ...[
                  const SizedBox(width: 8),
                  Skeleton.block(
                    width: Toggle.size.width,
                    height: Toggle.size.height,
                    radius: NushiTheme.pill,
                  ),
                ],
              ],
            ),
          ),
      ],
    ),
  );
}
