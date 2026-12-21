// Ante's project MCP servers for the tests and renders of its MCP page:
// a fake daemon with them, and the page. Invented names.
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

/// The folder the page is on, and the project's files there.
const anteFolder = '/Users/me/garden';
const anteProjectFile = '/Users/me/garden/.ante/settings.json';
const anteClaudeFile = '/Users/me/garden/.mcp.json';

/// Ante's servers: yours, one a project's of its name replaces; the
/// project's in its .ante/settings.json and .mcp.json, not checked.
List<McpServer> anteProjectServers() => [
  McpServer(
    name: 'oven-timer',
    scope: 'user',
    source: '/Users/me/.ante/settings.json',
    configJson: '{"command":"oven-timer-mcp","env":{"OVEN_TOKEN":"••••"}}',
    state: 'connected',
  ),
  McpServer(
    name: 'seed-catalog',
    scope: 'user',
    source: '/Users/me/.ante/settings.json',
    configJson: '{"type":"http","url":"https://seeds.example.com/mcp"}',
    shadowed: true,
  ),
  McpServer(
    name: 'seed-catalog',
    scope: 'project',
    source: anteProjectFile,
    configJson: '{"type":"http","url":"https://seeds.example.com/v2"}',
    state: 'unknown',
    detail: "Ante checks a project's servers only in a chat here.",
  ),
  McpServer(
    name: 'flour-scale',
    scope: 'project',
    source: anteClaudeFile,
    configJson: '{"type":"stdio","command":"flour-scale-mcp"}',
    state: 'unknown',
    detail: "Ante checks a project's servers only in a chat here.",
  ),
];

/// A fake daemon with Ante's [anteProjectServers] and [more], connected.
Future<(FakeDaemon, Daemon)> anteProjectDaemon(
  WidgetTester tester, {
  List<McpServer> more = const [],
}) async {
  final fake = FakeDaemon([])
    ..answer = (input) => switch (input) {
      ListMcpServersRequest() => ListMcpServersResponse(
        servers: [...anteProjectServers(), ...more],
      ),
      AddMcpServerRequest() => AddMcpServerResponse(),
      RemoveMcpServerRequest() => RemoveMcpServerResponse(),
      EditMcpServerRequest() => EditMcpServerResponse(),
      _ => null,
    };
  for (final a in fake.agents) {
    a.mcp = a.name == 'ante';
  }
  return (fake, await fake.connect(tester));
}

/// Ante's page, settled.
Future<(FakeDaemon, Daemon)> antePage(
  WidgetTester tester, {
  Size size = const Size(1000, 900),
  Tokens tokens = Tokens.dark,
  List<McpServer> more = const [],
}) async {
  final (fake, d) = await anteProjectDaemon(tester, more: more);
  viewport(tester, size, ratio: 3);
  await tester.pumpWidget(
    themed(
      McpView(daemon: d, folder: anteFolder),
      tokens: tokens,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
  return (fake, d);
}

/// Ante's add form, or [server]'s edit form, opened from a button on an
/// empty page.
Future<void> openAnteForm(
  WidgetTester tester,
  Daemon d, {
  McpServer? server,
  Tokens tokens = Tokens.dark,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: NushiTheme(tokens).toThemeData(),
      home: Builder(
        builder: (context) => Scaffold(
          body: TextButton(
            onPressed: () => mcpForm(
              context,
              McpServers.of(d, anteFolder, agent: 'ante'),
              server: server,
            ),
            child: const Text('open'),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
}
