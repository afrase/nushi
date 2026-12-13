import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../assistant_fixture.dart';
import '../fake_daemon.dart';

// The assistant's MCP servers for its Today card and Settings › MCP
// servers on its home (scope G): invented servers, as ListMcpServers
// answers them for the home.

/// A Claude server of yours (every chat's), connected.
McpServer mailServer({String state = 'connected'}) => McpServer(
  name: 'mail',
  scope: 'user',
  configJson: '{"type":"http","url":"https://mail.example.com/mcp"}',
  state: state,
  source: '/Users/me/.claude.json',
);

/// A server in the home's .mcp.json, as Claude lists one it hasn't been
/// asked about in a terminal: pending.
McpServer calendarServer({String state = 'pending'}) => McpServer(
  name: 'calendar',
  scope: 'project',
  configJson: '{"command":"calendar-mcp","args":["--stdio"]}',
  state: state,
  source: '$assistantHome/.mcp.json',
);

/// The servers MCP servers lists elsewhere: one in each of Claude's
/// scopes, the project's waiting for approval.
List<McpServer> serversElsewhere() => [
  mailServer(),
  calendarServer(),
  McpServer(
    name: 'tickets',
    scope: 'local',
    configJson: '{"command":"tickets-mcp"}',
    state: 'connected',
  ),
];

/// The assistant on [agent] whose MCP config Nushi reads for [reads],
/// its home's servers [servers].
FakeDaemon assistantWithMcp({
  String agent = 'claude',
  Set<String> reads = const {'claude'},
  List<McpServer>? servers,
}) {
  final fake =
      withAssistant(
          FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
          agent: agent,
        )
        ..readsMcpOf(reads)
        ..answer = (input) => switch (input) {
          ListMcpServersRequest(:final folder) when folder != assistantHome =>
            ListMcpServersResponse(servers: serversElsewhere()),
          LoginMcpServerRequest() => LoginMcpServerResponse(),
          _ => null,
        };
  fake.mcpServersIn[assistantHome] =
      servers ?? [mailServer(), calendarServer()];
  return fake;
}
