import 'dart:async';

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp_widget.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_agents_fixtures.dart';
import 'settings_harness.dart';

/// Servers in the states with the longest words, and one whose state is
/// still on its way ([checking]) beside one that has said.
List<McpServer> _servers({bool checking = false}) => [
  McpServer(
    name: 'example-gateway',
    scope: 'user',
    configJson: '{"type":"http","url":"https://mcp.example.com/mcp"}',
    state: checking ? '' : 'connected',
  ),
  McpServer(
    name: 'local-tools',
    scope: 'project',
    configJson: '{"command":"local-tools-mcp","args":["--stdio"]}',
    state: 'pending',
    approved: true,
  ),
  McpServer(
    name: 'notes-index',
    scope: 'local',
    configJson: '{"command":"notes-index-mcp"}',
    state: 'failed',
    detail: 'connect ECONNREFUSED 127.0.0.1:7410',
  ),
  McpServer(
    name: 'calendar-bridge',
    scope: 'local',
    configJson: '{"command":"calendar-mcp","args":["--serve"]}',
    state: 'disabled',
  ),
];

/// Settings › MCP servers at [width] on [servers], its check held while
/// [held] is open.
Future<Daemon> _page(
  WidgetTester tester,
  double width,
  List<McpServer> servers, {
  Completer<ListMcpServersResponse>? held,
  Brightness brightness = Brightness.dark,
}) {
  final fake = settingsFake()
    ..on(
      (input) => switch (input) {
        ListMcpServersRequest(checkHealth: true) when held != null =>
          held.future,
        ListMcpServersRequest() => ListMcpServersResponse(servers: servers),
        _ => null,
      },
    );
  return pumpSettingsApp(
    tester,
    fake,
    SettingsSection.mcp,
    size: Size(width, 1000),
    brightness: brightness,
  );
}

/// [name]'s text, laid out whole: not cut short with an ellipsis.
void _whole(WidgetTester tester, String name) {
  final text = find.text(name).last;
  expect(text, findsOneWidget);
  final paragraph = tester.renderObject<RenderParagraph>(text);
  expect(paragraph.didExceedMaxLines, isFalse, reason: '$name is cut');
  final shown = tester.getRect(text);
  expect(shown.right, lessThanOrEqualTo(width(tester)), reason: name);
}

double width(WidgetTester tester) =>
    tester.view.physicalSize.width / tester.view.devicePixelRatio;

/// The switch in the row of the server [name]: the one level with its
/// name's line or the line under it.
Rect _switchOf(WidgetTester tester, String name) {
  final top = tester.getRect(find.text(name).last).top;
  final toggles = [
    for (final e in find.byType(Toggle).evaluate())
      tester.getRect(find.byWidget(e.widget)),
  ]..sort((a, b) => (a.top - top).abs().compareTo((b.top - top).abs()));
  return toggles.first;
}

void main() {
  setUpAll(loadFonts);

  /// Each server's name whole and its state under it, the failure's
  /// words under that, nothing past an edge.
  void fits(WidgetTester tester) {
    expect(tester.takeException(), isNull);
    for (final name in [
      'example-gateway',
      'local-tools',
      'notes-index',
      'calendar-bridge',
    ]) {
      _whole(tester, name);
      expect(
        _switchOf(tester, name).top,
        greaterThan(tester.getRect(find.text(name).last).bottom),
        reason: '$name: the switch goes under the name',
      );
    }
    expect(find.text('Approved, folder not trusted'), findsOneWidget);
    expect(find.text('Failed to connect'), findsOneWidget);
    expect(find.text('connect ECONNREFUSED 127.0.0.1:7410'), findsOneWidget);
  }

  testWidgets('in Settings in a window 720 wide the rows in the longest '
      'states fit, names whole', (tester) async {
    final d = await _page(tester, 720, _servers());
    fits(tester);
    await closeView(tester, d);
  }, variant: onMac);

  for (final w in [560.0, 360.0]) {
    testWidgets('the page ${w.toInt()} wide: the rows in the longest states '
        'fit, names whole', (tester) async {
      final (_, d) = await threeAgents(
        tester,
        claude: _servers,
        only: const {'claude'},
      );
      await mcpPage(tester, d, size: Size(w, 1200));
      fits(tester);
      await closeView(tester, d);
    });
  }

  testWidgets("a narrow row's switch keeps its place and the row its "
      'height as its check ends', (tester) async {
    final held = Completer<ListMcpServersResponse>();
    final d = await _page(tester, 720, _servers(checking: true), held: held);
    expect(find.text('Checking…'), findsWidgets);
    Rect at(String name) => _switchOf(tester, name);
    double tall(String name) =>
        at(name).bottom - tester.getRect(find.text(name).last).top;
    final checking = at('example-gateway');
    final height = tall('example-gateway');
    // Down the page, each state's switch at the same right edge and depth.
    for (final name in ['local-tools', 'notes-index', 'calendar-bridge']) {
      expect(at(name).right, checking.right, reason: name);
      expect(tall(name), height, reason: name);
    }
    held.complete(ListMcpServersResponse(servers: _servers()));
    await tester.pumpAndSettle();
    expect(find.text('Connected'), findsOneWidget);
    expect(at('example-gateway'), checking);
    expect(tall('example-gateway'), height);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the chat's MCP widget at the details column's width fits "
      'the longest states, and while they are checked', (tester) async {
    for (final checking in [true, false]) {
      final held = Completer<ListMcpServersResponse>();
      final fake = FakeDaemon([])
        ..answer = (input) => switch (input) {
          ListMcpServersRequest(checkHealth: true) when checking => held.future,
          ListMcpServersRequest() => ListMcpServersResponse(
            servers: _servers(checking: checking),
          ),
          _ => null,
        };
      fake.agents.first.mcp = true;
      final d = await fake.connect(tester);
      final chat = ChatState('c1', '/Users/me/site-$checking')
        ..agent = 'claude';
      viewport(tester, const Size(DetailsPanel.width, 500), ratio: 3);
      await tester.pumpWidget(themed(PanelWidgets([mcpWidget(chat, d)])));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: 'checking: $checking');
      expect(find.text(checking ? 'Checking…' : 'Connected'), findsOneWidget);
      expect(find.text('Approved, folder not trusted'), findsOneWidget);
      held.complete(ListMcpServersResponse());
      await closeView(tester, d);
    }
  });

  for (final tokens in [Tokens.dark, Tokens.light]) {
    final name = tokens.brightness.name;
    for (final w in [440.0, 300.0]) {
      testWidgets('golden, the narrow rows at ${w.toInt()}, $name', (
        tester,
      ) async {
        final (_, d) = await threeAgents(
          tester,
          claude: _servers,
          only: const {'claude'},
        );
        await mcpPage(tester, d, size: Size(w, 900), tokens: tokens);
        // The page on its own, narrow: its rows in each state.
        await expectLater(
          find.byType(MaterialApp),
          matchesGoldenFile('goldens/mcp_rows_${w.toInt()}_$name.png'),
        );
        await closeView(tester, d);
      });
    }
  }
}
