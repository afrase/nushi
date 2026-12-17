import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant/u5_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Today's MCP servers card (scope G): the assistant's agent's servers in
// its home, Ready for one only a terminal asks about, no switch on one
// of yours; with none, where mail and calendar come from and Add…; on
// Codex, its servers; an agent whose config Nushi doesn't read, its note;
// none below beta 2.

const _none =
    'No MCP servers. Mail, calendar and the like come from MCP servers you '
    'add.';

Future<Daemon> _today(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
  String? bundled,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  if (bundled != null) d.bundled = bundled;
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// Today's column's cards' titles.
List<String> _cards(WidgetTester tester) => [
  for (final c
      in tester
          .widget<PanelWidgets>(
            find.descendant(
              of: find.byType(TodayColumn),
              matching: find.byType(PanelWidgets),
            ),
          )
          .widgets)
    c.title,
];

Finder _inCard(Finder f) =>
    find.descendant(of: find.byType(TodayColumn), matching: f);

void main() {
  setUpAll(loadFonts);

  testWidgets('none: where mail and calendar come from, and Add… opens the '
      "home's page on the agent", (tester) async {
    final d = await _today(tester, assistantWithMcp(servers: []));
    expect(_cards(tester).last, 'MCP servers');
    expect(_inCard(find.text(_none)), findsOne);
    expect(_inCard(find.text('Manage…')), findsNothing);
    mcpFolded.value = {'claude'};
    // Under To do: scrolled to, as the column scrolls.
    await tester.ensureVisible(_inCard(find.text('Add…')));
    await tester.pumpAndSettle();
    await tester.tap(_inCard(find.text('Add…')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, assistantHome);
    expect(mcpFolded.value, isNot(contains('claude')));
    expect(tester.widget<McpView>(find.byType(McpView)).folder, assistantHome);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('connected and Ready: a home server keeps its switch, one of '
      'yours has none', (tester) async {
    final d = await _today(tester, assistantWithMcp());
    expect(_inCard(find.text('mail')), findsOne);
    expect(_inCard(find.text('Connected')), findsOne);
    expect(_inCard(find.text('Ready')), findsOne);
    expect(_inCard(find.text('Waiting for approval')), findsNothing);
    expect(_inCard(find.byType(Toggle)), findsOne);
    expect(_inCard(find.byTooltip(homeNoSwitch)), findsOne);
    expect(_inCard(find.text(_none)), findsNothing);
    expect(_inCard(find.text('Manage…')), findsOne);
    // Under To do: scrolled to, as the column scrolls.
    await tester.ensureVisible(_inCard(find.text('Manage…')));
    await tester.pumpAndSettle();
    await tester.tap(_inCard(find.text('Manage…')));
    await tester.pumpAndSettle();
    expect(d.mcpFolder, assistantHome);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("an agent whose config Nushi doesn't read: its own config", (
    tester,
  ) async {
    final d = await _today(tester, assistantWithMcp(agent: 'opencode'));
    expect(_cards(tester).last, 'MCP servers');
    expect(_inCard(find.text("In OpenCode's own config")), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on Codex: its servers in the home, its switch on yours, '
      'Manage… opening the page on Codex', (tester) async {
    final d = await _today(
      tester,
      assistantWithMcp(
        agent: 'codex',
        reads: {'codex'},
        servers: [_codexServer()],
      ),
    );
    expect(_cards(tester).last, 'MCP servers');
    expect(_inCard(find.text("In Codex's own config")), findsNothing);
    expect(_inCard(find.text('oven-timer')), findsOne);
    expect(_inCard(find.text('Connected')), findsOne);
    // Codex's switch reaches every folder: the home keeps it (no
    // project-only switch that would write Codex's config for the home).
    expect(_inCard(find.byType(Toggle)), findsOne);
    expect(_inCard(find.byTooltip(homeNoSwitch)), findsNothing);
    mcpFolded.value = {'codex'};
    await tester.ensureVisible(_inCard(find.text('Manage…')));
    await tester.pumpAndSettle();
    await tester.tap(_inCard(find.text('Manage…')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, assistantHome);
    expect(mcpFolded.value, isNot(contains('codex')));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon of beta 1 has no card', (tester) async {
    final d = await _today(
      tester,
      assistantWithMcp()..beforeBeta2(),
      bundled: '7-2000', // the app's daemon newer: no update bar
    );
    expect(_cards(tester), isNot(contains('MCP servers')));
    await closeView(tester, d);
  }, variant: onMac);

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        renderTest('Today with MCP servers, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _today(
            tester,
            assistantWithMcp(),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_today_mcp_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Today on Codex with MCP servers, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _today(
            tester,
            assistantWithMcp(
              agent: 'codex',
              reads: {'codex'},
              servers: [
                _codexServer(),
                _codexServer(name: 'seed-catalog'),
              ],
            ),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_today_mcp_codex_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest("the home's MCP page on Codex, $w wide, ${b.name}", (
          tester,
        ) async {
          viewport(tester, Size(width, 900), brightness: b);
          final d = await assistantWithMcp(
            agent: 'codex',
            reads: {'codex'},
            servers: [
              _codexServer(),
              _codexServer(name: 'seed-catalog'),
            ],
          ).connect(tester);
          d.showMcp(assistantHome, agent: 'codex');
          await tester.pumpWidget(NushiApp(daemon: d));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_mcp_page_codex_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Today with no MCP servers, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _today(
            tester,
            assistantWithMcp(servers: []),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_today_mcp_none_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest("the home's MCP page, $w wide, ${b.name}", (tester) async {
          viewport(tester, Size(width, 900), brightness: b);
          final d = await assistantWithMcp().connect(tester);
          d.showMcp(assistantHome, agent: 'claude');
          await tester.pumpWidget(NushiApp(daemon: d));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_mcp_page_${w}_${b.name}',
          );
          await tester.tap(find.text('Add server'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_mcp_form_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}

/// A Codex server of yours, connected, as the daemon lists it (API 182).
McpServer _codexServer({String name = 'oven-timer'}) => McpServer(
  name: name,
  scope: 'user',
  source: '/Users/me/.codex/config.toml',
  configJson: '{"command":"$name-mcp"}',
  state: 'connected',
);
