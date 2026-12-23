// An agent whose CLI is gone (never installed, or removed with its config
// folder left behind) on Settings › MCP servers and in a chat's MCP
// widget: no part, no "Couldn’t check", no trust hint that says to run a
// CLI that isn't there. Its renders: mcp_gone_renders_test.dart; its
// fixtures: agent_gone_fixtures.dart.
import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_widget.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart';
import 'harness.dart';

/// What says the page shows [title]'s check failed for want of its CLI, or
/// sends you to run it.
void expectNothingOf(String title) {
  expect(find.text(title), findsNothing); // its header
  expect(find.textContaining("isn't installed"), findsNothing);
  expect(find.text('Couldn’t check'), findsNothing);
  expect(find.textContaining('Folder not trusted'), findsNothing);
}

void main() {
  setUpAll(loadFonts);

  for (final (agent, title) in [
    ('pig', 'PiG'),
    ('ante', 'Ante'),
    ('claude', 'Claude'),
    ('freehand', 'Freehand'),
  ]) {
    testWidgets('$title not installed, its config left behind: no part on '
        'the page, nothing checked, not offered in Add server', (tester) async {
      final fake = goneDaemon();
      uninstall(fake, agent);
      final d = await fake.connect(tester);
      await goneMcpPage(tester, d);
      expectNothingOf(title);
      expect(askedFor(fake), mcpKinds.keys.toSet()..remove(agent));
      for (final other in mcpKinds.keys.where((a) => a != agent)) {
        expect(find.text(agentTitle(other)), findsOneWidget);
      }
      await tester.tap(find.text('Add server'));
      await tester.pumpAndSettle();
      expect(find.text('For $title…'), findsNothing);
      expect(find.textContaining('For '), findsNWidgets(3));
      await closeView(tester, d);
    });

    testWidgets('$title removed while the app runs: the page lists the '
        'agents again as it opens, and its part goes', (tester) async {
      final fake = goneDaemon();
      final d = await fake.connect(tester); // it was installed
      expect(knownAgents[agent]!.path, isNotEmpty);
      uninstall(fake, agent);
      await goneMcpPage(tester, d);
      expectNothingOf(title);
      await closeView(tester, d);
    });
  }

  // The owner's report, 2026-12-09: PiG uninstalled, its folder left, and
  // its part said "Couldn’t check", "PiG isn't installed: there's no pig
  // on PATH", empty User and Project groups and "Folder not trusted: run
  // pig here in a terminal and trust it". Installed again, it shows as it
  // is, not as the check that ran while it was gone left it.
  testWidgets('PiG gone, then installed again: back with its servers, '
      'nothing kept from while it was gone', (tester) async {
    final fake = goneDaemon();
    final d = await fake.connect(tester);
    uninstall(fake, 'pig');
    // The page opens on the agents as the app last heard (PiG installed):
    // its check runs, and fails, before the agents come again.
    await goneMcpPage(tester, d);
    expectNothingOf('PiG');
    await tester.pumpWidget(const SizedBox()); // another section

    reinstall(fake, 'pig');
    final checks = fake.calls
        .whereType<ListMcpServersRequest>()
        .where((r) => r.agent == 'pig' && r.checkHealth)
        .length;
    await goneMcpPage(tester, d);
    expect(find.text('PiG'), findsOneWidget);
    expect(find.text('pig-notes'), findsOneWidget);
    expect(find.text('Couldn’t check'), findsNothing);
    expect(find.textContaining("isn't installed"), findsNothing);
    expect(
      fake.calls
          .whereType<ListMcpServersRequest>()
          .where((r) => r.agent == 'pig' && r.checkHealth)
          .length,
      greaterThan(checks),
    );
    await closeView(tester, d);
  });

  // A check of one whose CLI is gone fails at once: the page waits for its
  // own ListAgents, so PiG's part never shows, red, and goes. It asks who
  // is installed as the daemon remembers it, which waits on no CLI.
  testWidgets('PiG removed while the app runs: nothing of it while the '
      'agents are listed again, the page still', (tester) async {
    final fake = goneDaemon();
    final d = await fake.connect(tester); // it was installed
    uninstall(fake, 'pig');
    final held = Completer<ListAgentsResponse>();
    ListAgentsRequest? asked;
    fake.on((input) {
      if (input is! ListAgentsRequest) return null;
      asked = input;
      return held.future;
    });
    viewport(tester, const Size(1000, 1400), ratio: 3);
    await tester.pumpWidget(
      themed(McpView(daemon: d, folder: '/Users/me/garden'), banner: false),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    expectNothingOf('PiG');
    expect(find.text('Reading…'), findsOneWidget);
    expect(askedFor(fake), isEmpty); // no check runs on the old list
    expect(asked!.remembered, isTrue);
    held.complete(ListAgentsResponse(agents: fake.agents));
    await tester.pumpAndSettle();
    expectNothingOf('PiG');
    expect(find.text('Claude'), findsOneWidget);
    expect(askedFor(fake), mcpKinds.keys.toSet()..remove('pig'));
    await closeView(tester, d);
  });

  testWidgets('the agents can’t be listed again: the page shows them as '
      'the app last heard', (tester) async {
    final fake = goneDaemon();
    final d = await fake.connect(tester);
    fake.on(
      (input) => input is ListAgentsRequest
          ? Future<Object>.error(Exception('daemon busy'))
          : null,
    );
    await goneMcpPage(tester, d);
    for (final a in mcpKinds.keys) {
      expect(find.text(agentTitle(a)), findsOneWidget);
    }
    await closeView(tester, d);
  });

  testWidgets('PiG removed while the page shows: Check again lists the '
      'agents first, and checks only those still installed', (tester) async {
    final fake = goneDaemon();
    final d = await fake.connect(tester);
    await goneMcpPage(tester, d);
    expect(find.text('PiG'), findsOneWidget);
    uninstall(fake, 'pig');
    final held = Completer<ListAgentsResponse>();
    ListAgentsRequest? asked;
    fake.on((input) {
      if (input is! ListAgentsRequest) return null;
      asked = input;
      return held.future;
    });
    final checks = fake.calls.whereType<ListMcpServersRequest>().length;
    await tester.tap(find.text('Check again'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    expect(find.text('Checking…'), findsOneWidget); // the press shows
    expect(asked!.remembered, isFalse);
    expect(fake.calls.whereType<ListMcpServersRequest>().length, checks);
    expect(find.text('Couldn’t check'), findsNothing);
    held.complete(ListAgentsResponse(agents: fake.agents));
    await tester.pumpAndSettle();
    expectNothingOf('PiG');
    expect({
      for (final r in fake.calls.whereType<ListMcpServersRequest>().skip(
        checks,
      ))
        r.agent,
    }, mcpKinds.keys.toSet()..remove('pig'));
    await closeView(tester, d);
  });

  testWidgets('an installed agent whose check failed keeps its red state', (
    tester,
  ) async {
    final fake = goneDaemon(checkError: {'pig': 'pig mcp list: exit 1'});
    uninstall(fake, 'ante');
    final d = await fake.connect(tester);
    await goneMcpPage(tester, d);
    expect(find.text('PiG'), findsOneWidget);
    expect(find.text('Couldn’t check'), findsOneWidget);
    expect(find.text('pig mcp list: exit 1'), findsOneWidget);
    await closeView(tester, d);
  });

  // The chat's ⋯ leaves out what it can't do: MCP servers… would open a
  // page with no part for its agent.
  for (final (agent, installedNow) in [('pig', false), ('claude', true)]) {
    testWidgets("a chat's ⋯, its agent ${installedNow ? '' : 'not '}"
        'installed: MCP servers… ${installedNow ? '' : 'not '}offered', (
      tester,
    ) async {
      showDetails.value = false;
      viewport(tester, const Size(1700, 900));
      final fake = goneDaemon();
      fake.chats.add(chat('c', agent, 'Tidy the notes'));
      if (!installedNow) uninstall(fake, agent);
      final d = await fake.connect(tester)
        ..select('c');
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Chat menu'));
      await tester.pumpAndSettle();
      final row = find.text('MCP servers…', findRichText: true);
      expect(row, installedNow ? findsOne : findsNothing);
      expect(find.text('Skills…', findRichText: true), findsOne);
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (agent, title) in [
    ('pig', 'PiG'),
    ('ante', 'Ante'),
    ('claude', 'Claude'),
  ]) {
    testWidgets("a chat's MCP widget, $title not installed: a quiet note, "
        'no check, no Manage…', (tester) async {
      final fake = goneDaemon();
      uninstall(fake, agent);
      final d = await fake.connect(tester);
      final chat = ChatState('c1', '/Users/me/garden')..agent = agent;
      viewport(tester, const Size(340, 500), ratio: 3);
      await tester.pumpWidget(themed(PanelWidgets([mcpWidget(chat, d)])));
      await tester.pumpAndSettle();
      expect(find.text('$title isn’t installed'), findsOneWidget);
      expect(find.text('Manage…'), findsNothing);
      expect(find.textContaining("isn't installed"), findsNothing);
      expect(askedFor(fake), isNot(contains(agent)));
      await closeView(tester, d);
    });
  }
}
