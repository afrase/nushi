import 'package:nushi/agents/agents.dart';
import 'package:nushi/assistant/assistant_turn_off.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';

/// The toast after offers are turned off from the menu.
const offersOffToast = 'Offers off. Replies end without them.';

/// The toast after offers are turned on from the menu.
const offersOnToast = 'Offers on.';

/// The assistant header's ⋯ (ADR 0168): Offers (checked while on), its
/// home in the Files pane beside the place, its agent's MCP servers for
/// the home (kept here beside Today's card, as the column can be hidden),
/// its agent (Settings › Assistant, where it's set), and Turn off, which
/// asks first. [chat] is the assistant's. A daemon without beta 2's calls
/// keeps Offers and MCP servers… in their places, off, saying why.
List<MenuEntry> assistantMenu(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
) {
  final a = daemon.assistant.value;
  final offersOn = !(a?.offersOff ?? false);
  final toasts = Toasts.maybeOf(context);
  final agent = (a?.agent ?? '').isNotEmpty ? a!.agent : chat.agent;
  final home = (a?.home ?? '').isNotEmpty ? a!.home : chat.folder;
  // As a chat's MCP servers…: no page for an agent whose servers Nushi
  // doesn't read, which keeps them in its own config.
  final mcp = switch (knownAgents[agent]) {
    final k? => k.mcp,
    null => true,
  };
  return [
    MenuEntry(
      'Offers',
      checked: daemon.hasAssistantBeta2 && offersOn,
      tooltip: daemon.hasAssistantBeta2 ? '' : assistantBeta2Why,
      running: '',
      onPick: daemon.hasAssistantBeta2
          ? () async {
              await daemon.setAssistantOffers(on: !offersOn);
              showToast(toasts, offersOn ? offersOffToast : offersOnToast);
            }
          : null,
    ),
    MenuEntry(
      'Open home in Files',
      line: LineIcon.folder,
      onPick: () => showInFiles(chat, ''),
    ),
    MenuEntry(
      'MCP servers…',
      icon: Icons.hub_outlined,
      // A beta 1 daemon keeps no .mcp.json out of the home's history and
      // checks its servers through the trust gate: the page waits for 171.
      tooltip: !daemon.hasAssistantBeta2
          ? assistantBeta2Why
          : mcp
          ? ''
          : knownAgents[agent]!.builtIn
          ? '${agentTitle(agent)} has none'
          : 'In ${agentTitle(agent)}’s own config',
      onPick: daemon.hasAssistantBeta2 && mcp
          ? () => daemon.showMcp(home, agent: agent)
          : null,
    ),
    MenuEntry(
      'Agent: ${chat.agentName}',
      icon: Icons.settings_outlined,
      onPick: () => daemon.openSettings(section: SettingsSection.assistant),
    ),
    MenuEntry.divider,
    MenuEntry(
      'Turn off assistant…',
      icon: Icons.power_settings_new,
      onPick: () => turnOffAssistant(context, daemon),
    ),
  ];
}
