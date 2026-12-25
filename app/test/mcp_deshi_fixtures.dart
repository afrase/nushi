import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Deshi's MCP servers for the tests and renders of its page and widget: a
// bakery's site, invented, with servers of yours and the project's in every
// state that the daemon says.

const bakery = '/Users/me/bakery-site';
const deshiYours = '/Users/me/.deshi/mcp.json';
const deshiProject = '$bakery/.mcp.json';

/// What Deshi's config has, as the daemon says it.
McpShape deshiShape() => McpShape(
  scopes: ['user', 'project'],
  offSwitch: true,
  userSwitch: McpUserSwitch.MCP_USER_SWITCH_EVERYWHERE,
);

McpServer _yours(
  String name,
  String config,
  String state, {
  String detail = '',
}) => McpServer(
  name: name,
  scope: 'user',
  source: deshiYours,
  configJson: config,
  state: state,
  detail: detail,
);

McpServer _projects(
  String name,
  String config,
  String state, {
  String detail = '',
}) => _yours(name, config, state, detail: detail)
  ..scope = 'project'
  ..source = deshiProject;

/// A reason of several sentences, as a server that ends at once leaves it.
const longReason =
    'it ended before it answered (exit status 1): orders-mcp: the order book '
    '/Users/me/bakery-site/orders/2026/december.db can’t be opened: it was '
    'written by a later version (schema 14, this one knows 12). Update '
    'orders-mcp, or name another book with --book.\n'
    'orders-mcp: nothing was changed';

/// What the daemon says of an address that refused the key in its entry.
const refusedKey =
    'The server didn’t take the key in this entry. Check the key first, or '
    'sign in. The server says: invalid api key';

/// Every state in a folder that is trusted: the project's oven-timer hides
/// yours.
List<McpServer> deshiServers() => [
  _yours(
    'garden',
    '{"command":"garden-mcp","args":["--read-only"],'
        '"env":{"GARDEN_KEY":"••••"}}',
    'connected',
  ),
  _yours(
    'orders',
    '{"command":"orders-mcp","args":["--book","orders/2026"]}',
    'failed',
    detail: longReason,
  ),
  _yours('meadow', '{"url":"https://meadow.example/mcp"}', 'needs_auth'),
  _yours(
    'frost',
    '{"type":"http","url":"https://frost.example/mcp",'
        '"headers":{"X-Api-Key":"••••"}}',
    'needs_auth',
    detail: refusedKey,
  ),
  _yours(
    'price-list',
    '{"url":"https://prices.example/mcp",'
        '"headers":{"Authorization":"••••"},"enabled":false}',
    'disabled',
  )..off = true,
  _yours('oven-timer', '{"command":"oven-mcp"}', '')..shadowed = true,
  _projects(
    'oven-timer',
    '{"command":"oven-mcp","args":["--site"]}',
    'connected',
  ),
  _projects(
    'seed-shop',
    '{"type":"http","url":"https://seeds.example/mcp"}',
    'needs_auth',
  ),
  _projects(
    'labels',
    '{"command":"labels-mcp","env":{"PRINTER":"••••"}}',
    'disabled',
  )..off = true,
];

/// The same folder before it is trusted: the check passes the project's
/// by, and none hides yours.
List<McpServer> deshiUntrusted() => [
  for (final s in deshiServers())
    if (s.scope == 'project')
      s
        ..state = ''
        ..off = false
        ..untrusted = true
    else if (s.shadowed)
      s
        ..shadowed = false
        ..state = 'connected'
    else
      s,
];

/// A daemon with a Deshi chat 'c' in [bakery] and Deshi's [servers] there,
/// the folder [trusted] or not, and only Deshi's part on the page unless
/// [others].
FakeDaemon deshiFake({
  List<McpServer> Function() servers = deshiServers,
  bool? trusted,
  bool others = false,
}) {
  final deshi = chat('c', 'deshi', 'Loaf timers', folder: bakery);
  final fake = FakeDaemon([deshi])
    ..answer = (input) => switch (input) {
      ListMcpServersRequest(agent: 'deshi') => ListMcpServersResponse(
        servers: servers(),
        folderTrusted: trusted ?? !servers().any((s) => s.untrusted),
      ),
      ListMcpServersRequest() => ListMcpServersResponse(),
      AddMcpServerRequest() => AddMcpServerResponse(),
      EditMcpServerRequest() => EditMcpServerResponse(),
      RemoveMcpServerRequest() => RemoveMcpServerResponse(),
      SetMcpServerOnRequest() => SetMcpServerOnResponse(),
      LoginMcpServerRequest() => LoginMcpServerResponse(),
      LogoutMcpServerRequest() => LogoutMcpServerResponse(),
      _ => null,
    };
  for (final a in fake.agents) {
    a.mcp = a.name == 'deshi' || others;
    if (a.name == 'deshi') a.mcpShape = deshiShape();
  }
  return fake;
}

/// [fake], whose [bakery] asks for a word before a Deshi chat starts there.
FakeDaemon deshiAsks(FakeDaemon fake) {
  final rest = fake.answer!;
  return fake
    ..answer = (input) => input is CheckFolderRequest
        ? CheckFolderResponse(
            key: 'k',
            runs: [
              FolderRun(
                file: deshiProject,
                what: 'MCP server oven-timer',
                command: 'oven-mcp --site',
              ),
              FolderRun(
                file: deshiProject,
                what: 'MCP server labels',
                command: 'https://labels.example/mcp',
              ),
              FolderRun(
                file: deshiProject,
                what: 'MCP server labels sends',
                command: 'Authorization',
              ),
              FolderRun(
                file: deshiProject,
                what: 'MCP server labels gets from your environment',
                command: 'LABELS_TOKEN',
              ),
            ],
          )
        : rest(input);
}

/// The app on [fake] with Settings › MCP servers open on [bakery].
Future<Daemon> deshiPage(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1100),
  Brightness? brightness,
}) async {
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  d.showMcp(bakery);
  await tester.pumpAndSettle();
  return d;
}

/// Every tooltip's words in the page.
List<String> deshiTooltips() => [
  for (final t
      in find
          .descendant(of: find.byType(McpView), matching: find.byType(Tooltip))
          .evaluate())
    (t.widget as Tooltip).message ?? '',
];

/// The window.
final Finder deshiWindow = find.byType(NushiApp);
