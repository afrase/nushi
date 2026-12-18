// Codex's MCP servers for the tests and renders of its MCP page: a fake
// daemon with them, the page, and the add and edit forms. Invented names.
import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';

/// Your config.toml and the project's, as the daemon names them.
const codexYours = '/Users/me/.codex/config.toml';
const codexProject = '/Users/me/bakery/.codex/config.toml';

/// The folder the page is on.
const codexFolder = '/Users/me/bakery';

/// The daemon's words on a project row (codexmcp's read and check).
const codexProjectHeld = "Set in the project's .codex/config.toml";
const codexNotChecked = "Codex checks a project's servers only in a chat here.";
const codexOtherHeld = 'Set outside your config.toml';

/// Codex's servers in every state the daemon gives them: yours connected,
/// needing a sign-in, failed in Codex's words and off; one of yours a
/// project server of its name hides; the project's, listed read-only and
/// not checked; one from a profile (Other).
List<McpServer> codexServers() => [
  McpServer(
    name: 'oven-timer',
    scope: 'user',
    source: codexYours,
    configJson:
        '{"command":"oven-timer-mcp","args":["--stdio"],'
        '"env":{"OVEN_TOKEN":"••••"},"startup_timeout_sec":20.0}',
    state: 'connected',
  ),
  McpServer(
    name: 'seed-catalog',
    scope: 'user',
    source: codexYours,
    configJson:
        '{"type":"http","url":"https://seeds.example.com/mcp",'
        '"headers":{"X-Garden-Key":"••••"}}',
    state: 'needs_auth',
  ),
  McpServer(
    name: 'broken-mixer',
    scope: 'user',
    source: codexYours,
    configJson: '{"command":"mixer-mcp"}',
    state: 'failed',
    detail: 'No such file or directory (os error 2)',
  ),
  McpServer(
    name: 'off-proofer',
    scope: 'user',
    source: codexYours,
    configJson: '{"command":"proofer-mcp","enabled":false}',
    off: true,
  ),
  McpServer(
    name: 'recipe-box',
    scope: 'user',
    source: codexYours,
    configJson: '{"command":"recipe-box-mcp"}',
    shadowed: true,
  ),
  McpServer(
    name: 'recipe-box',
    scope: 'project',
    source: codexProject,
    configJson: '{"command":"recipe-box-mcp","args":["--shop","rye"]}',
    state: 'unknown',
    detail: codexNotChecked,
    held: codexProjectHeld,
  ),
  McpServer(
    name: 'flour-scale',
    scope: 'other',
    source: '/Users/me/.codex/weekend.config.toml',
    configJson: '{"command":"flour-scale-mcp"}',
    state: 'connected',
    held: codexOtherHeld,
  ),
];

/// A fake daemon with Codex's MCP servers ([servers]), Claude's too when
/// [claude], connected.
Future<(FakeDaemon, Daemon)> codexDaemon(
  WidgetTester tester, {
  List<McpServer> Function() servers = codexServers,
  bool claude = false,
  String addError = '',
}) async {
  final fake = codexFake(servers: servers, claude: claude, addError: addError);
  return (fake, await fake.connect(tester));
}

/// [codexDaemon]'s fake, not connected yet. An add fails with [addError]
/// when set, as the daemon refuses one; every other change succeeds.
FakeDaemon codexFake({
  List<McpServer> Function() servers = codexServers,
  bool claude = false,
  String addError = '',
}) {
  final fake = FakeDaemon([])
    ..answer = (input) => switch (input) {
      ListMcpServersRequest(agent: 'codex') => ListMcpServersResponse(
        servers: servers(),
      ),
      ListMcpServersRequest() => ListMcpServersResponse(
        servers: [
          McpServer(
            name: 'garden-planner',
            scope: 'user',
            source: '/Users/me/.claude.json',
            configJson: '{"type":"http","url":"https://plots.example.com/mcp"}',
            state: 'connected',
          ),
        ],
      ),
      AddMcpServerRequest() when addError.isNotEmpty => throw ConnectException(
        Code.invalidArgument,
        addError,
      ),
      AddMcpServerRequest() => AddMcpServerResponse(),
      EditMcpServerRequest() => EditMcpServerResponse(),
      RemoveMcpServerRequest() => RemoveMcpServerResponse(),
      SetMcpServerOnRequest() => SetMcpServerOnResponse(),
      LogoutMcpServerRequest() => LogoutMcpServerResponse(),
      _ => null,
    };
  for (final a in fake.agents) {
    a.mcp = a.name == 'codex' || (claude && a.name == 'claude');
    if (a.name == 'codex') a.mcpShape = codexOlderShape();
  }
  return fake;
}

/// Codex's shape as a daemon before a project's servers were changeable
/// said it (API 182): yours alone, the project's read-only.
McpShape codexOlderShape() => McpShape(
  scopes: ['user'],
  offSwitch: true,
  userSwitch: McpUserSwitch.MCP_USER_SWITCH_EVERYWHERE,
  readOnlyScopes: ['project'],
);

/// Codex's page on a fake daemon, settled.
Future<(FakeDaemon, Daemon)> codexPage(
  WidgetTester tester, {
  List<McpServer> Function() servers = codexServers,
  bool claude = false,
  Size size = const Size(1000, 1100),
  Tokens tokens = Tokens.dark,
}) async {
  final (fake, d) = await codexDaemon(tester, servers: servers, claude: claude);
  viewport(tester, size, ratio: 3);
  await tester.pumpWidget(
    themed(
      McpView(daemon: d, folder: codexFolder),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
  return (fake, d);
}

/// Opens Codex's add form, or [server]'s edit form, over a plain window.
Future<void> openCodexForm(
  WidgetTester tester,
  Daemon d, {
  McpServer? server,
  Tokens tokens = Tokens.dark,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      debugShowCheckedModeBanner: false,
      theme: NushiTheme(tokens).toThemeData(),
      home: Builder(
        builder: (context) => Scaffold(
          body: Center(
            child: TextButton(
              onPressed: () => mcpForm(
                context,
                McpServers.of(d, codexFolder, agent: 'codex'),
                server: server,
              ),
              child: const Text('open'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
}

/// The daemon's refusal of a server named nushi (codexmcp's Add).
const codexNushiRefused =
    "Codex chats in Nushi already have a server named nushi (Nushi's own "
    'tools); pick another name';
