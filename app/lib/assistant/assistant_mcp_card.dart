import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';

/// Today's MCP servers card (scope G, lean call 8): the assistant's
/// agent's servers in its home [chat]'s folder, and a way to add one;
/// null when it shows none, and Today's column leaves it out. Beta 2's
/// MCP package (U5) fills it: none shows yet.
PanelWidget? assistantMcpCard(ChatState chat, Daemon daemon) => null;
