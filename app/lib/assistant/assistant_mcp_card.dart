import 'package:nushi/agents/mcp/mcp_widget.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';

/// Today's MCP servers card (scope G, lean call 8): the assistant's
/// agent's servers in its home [chat]'s folder, as a chat's details
/// panel lists a folder's ([mcpWidget], in the home's words): each with
/// its state, Manage… to Settings › MCP servers on the home and the
/// agent, and with none, where mail and calendar come from and Add….
/// An agent whose MCP config Nushi doesn't read gets "In `<agent>`'s own
/// config". Null below beta 2's API, and Today's column leaves it out.
PanelWidget? assistantMcpCard(ChatState chat, Daemon daemon) =>
    daemon.hasAssistantBeta2
    ? mcpWidget(chat, daemon, title: 'MCP servers')
    : null;
