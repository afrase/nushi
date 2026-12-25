import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/agents/mcp/mcp_widget.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_codex_fixtures.dart';

// Codex on Settings › MCP servers (API 182), as an older daemon says it
// (codexOlderShape): yours to add, edit, remove and turn off in every
// folder; a project's listed, changed only in its file, saying so;
// Other's from a profile; Codex's own words for what failed. Its tests;
// the renders are mcp_codex_renders_test.dart.

/// The ⋯ of [name]'s row in [scope].
Finder _more(String name, String scope) => find.descendant(
  of: find.byWidgetPredicate(
    (w) => w is McpActions && w.server.name == name && w.server.scope == scope,
  ),
  matching: find.byTooltip('More'),
);

/// The switch of [name]'s row in [scope].
SettingsSwitch _switch(WidgetTester tester, String name, String scope) =>
    tester.widget<SettingsSwitch>(
      find.descendant(
        of: find.byWidgetPredicate(
          (w) =>
              w is McpActions &&
              w.server.name == name &&
              w.server.scope == scope,
        ),
        matching: find.byType(SettingsSwitch),
      ),
    );

Finder _inForm(Finder f) =>
    find.descendant(of: find.byType(Dialog), matching: f);

/// Every tooltip's words on the screen.
List<String> _tips() => [
  for (final t in find.byType(Tooltip).evaluate())
    (t.widget as Tooltip).message ?? '',
];

void main() {
  setUpAll(loadFonts);

  test('Codex’s shape is yours and a project’s, each switch in the file '
      'that has the server', () {
    final codex = readyAgents().firstWhere((a) => a.name == 'codex');
    expect(codex.mcpShape.scopes, ['user', 'project']);
    expect(codex.mcpShape.readOnlyScopes, isEmpty);
    expect(codex.mcpShape.projectSwitchShared, isTrue);
    expect(codex.mcpShape.sse, isFalse);
  });

  testWidgets('the page lists Codex’s servers beside Claude’s, each in its '
      'state, with Codex’s words for why', (tester) async {
    final (fake, d) = await codexPage(older: true, tester, claude: true);
    final asked = fake.calls.whereType<ListMcpServersRequest>();
    expect(asked.map((r) => r.agent).toSet(), {'claude', 'codex'});
    expect(asked.where((r) => r.agent == 'codex' && r.checkHealth), isNotEmpty);
    expect(find.text('Codex'), findsOneWidget);
    expect(find.text('Claude'), findsOneWidget);
    final list = McpServers.of(d, codexFolder, agent: 'codex');
    expect(list.userOnly, isFalse);
    expect(list.readOnly('project'), isTrue);
    expect(list.readOnly('user'), isFalse);
    // Not the yours-only words: Codex reads a project's servers and has a
    // switch.
    expect(find.text(McpView.userOnlyAbout('Codex')), findsNothing);
    expect(
      find.text(
        'The project’s .codex/config.toml, shared with everyone on it. '
        'Change them in that file: Codex itself changes only yours.',
      ),
      findsOneWidget,
    );
    expect(find.text('Other'), findsOneWidget);
    for (final (word, n) in [
      ('Connected', 3), // oven-timer, flour-scale and Claude's
      ('Needs login', 1),
      ('Failed to connect', 1),
      ('Off', 1),
      ('Not checked', 1),
    ]) {
      expect(find.text(word), findsNWidgets(n), reason: word);
    }
    expect(find.text('No such file or directory (os error 2)'), findsOne);
    expect(find.text(codexNotChecked), findsOne);
    expect(find.text(codexProjectHeld), findsOne);
    expect(find.text(codexOtherHeld), findsOne);
    // Codex merges the two, the project's keys winning: not "Not used".
    expect(
      find.text('Merged into the Project one of the same name: its keys win'),
      findsOne,
    );
    expect(find.textContaining('Not used'), findsNothing);
    expect(find.text('Log in'), findsOne); // seed-catalog's
    // Secrets masked, as the daemon sends them.
    expect(find.text('OVEN_TOKEN=••••'), findsOne);
    expect(find.text('X-Garden-Key: ••••'), findsOne);
    expect(find.textContaining('·'), findsNothing);
    // Yours reach every folder; the project's switch is held by its file.
    expect(find.text('in every folder'), findsWidgets);
    final project = _switch(tester, 'recipe-box', 'project');
    expect(project.run, isNull);
    expect(_switch(tester, 'oven-timer', 'user').run, isNotNull);
    expect(_tips(), contains(codexProjectHeld));
    // Other's, from a profile: off only where it's set, not in a terminal.
    expect(find.text('Off only where it’s set'), findsOne);
    expect(find.text('Off only in a terminal'), findsNothing);
    expect(
      _tips(),
      contains(
        'Codex turns this off only where it’s set: '
        '${tildePath('/Users/me/.codex/weekend.config.toml')}.',
      ),
    );
    await closeView(tester, d);
  });

  testWidgets('a project server’s Edit… and Remove… stay in its menu, off, '
      'saying where it changes; yours open the form', (tester) async {
    final (fake, d) = await codexPage(older: true, tester);
    await tester.tap(_more('recipe-box', 'project'));
    await tester.pumpAndSettle();
    final why =
        'Change it in ${tildePath(codexProject)}: Codex itself changes only '
        'your servers.';
    for (final label in ['Edit…', 'Remove…']) {
      final row = tester
          .widgetList<Menu>(find.byType(Menu))
          .last
          .entries
          .firstWhere((e) => e.label == label);
      expect(row.onPick, isNull, reason: label);
      expect(row.tooltip, why, reason: label);
    }
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(find.text('Remove recipe-box?'), findsNothing);
    expect(fake.calls.whereType<RemoveMcpServerRequest>(), isEmpty);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await tester.tap(_more('oven-timer', 'user'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Edit…'));
    await tester.pumpAndSettle();
    expect(find.text('Edit Codex’s oven-timer'), findsOneWidget);
    await closeView(tester, d);
  });

  testWidgets('a project server’s Log out stays in its menu, off, saying '
      'why; yours signs out', (tester) async {
    final (fake, d) = await codexPage(
      older: true,
      tester,
      servers: () => [
        ...codexOlderServers(),
        McpServer(
          name: 'seed-plot',
          scope: 'project',
          source: codexProject,
          configJson: '{"type":"http","url":"https://plots.example.com/mcp"}',
          state: 'unknown',
          detail: codexNotChecked,
          held: codexProjectHeld,
        ),
      ],
    );
    await tester.tap(_more('seed-plot', 'project'));
    await tester.pumpAndSettle();
    final logout = tester
        .widgetList<Menu>(find.byType(Menu))
        .last
        .entries
        .firstWhere((e) => e.label == 'Log out');
    expect(logout.onPick, isNull);
    expect(
      logout.tooltip,
      'Codex can’t sign out of a project’s server from here: its logout '
      'reads only your servers.',
    );
    await tester.tap(find.text('Log out'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<LogoutMcpServerRequest>(), isEmpty);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await tester.tap(_more('seed-catalog', 'user'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Log out'));
    await tester.pumpAndSettle();
    final out = fake.calls.whereType<LogoutMcpServerRequest>().single;
    expect((out.agent, out.name), ('codex', 'seed-catalog'));
    await closeView(tester, d);
  });

  testWidgets('Remove… on one of yours asks first, then removes it', (
    tester,
  ) async {
    final (fake, d) = await codexPage(older: true, tester);
    await tester.tap(_more('broken-mixer', 'user'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(find.text('Remove broken-mixer?'), findsOneWidget);
    expect(
      find.text('It goes from the User scope: yours, in every folder.'),
      findsOneWidget,
    );
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
    final rm = fake.calls.whereType<RemoveMcpServerRequest>().single;
    expect((rm.agent, rm.scope, rm.name), ('codex', 'user', 'broken-mixer'));
    await closeView(tester, d);
  });

  testWidgets('the switch turns one of yours on in every folder, saying '
      'where it’s set', (tester) async {
    final (fake, d) = await codexPage(older: true, tester);
    expect(
      _tips(),
      contains(
        'Off in every folder, for you only: set in ${tildePath(codexYours)}. '
        'Chats pick up a change when they restart.',
      ),
    );
    await _switch(tester, 'off-proofer', 'user').run!(on: true);
    await tester.pumpAndSettle();
    final on = fake.calls.whereType<SetMcpServerOnRequest>().single;
    expect(
      (on.agent, on.scope, on.name, on.on),
      ('codex', 'user', 'off-proofer', true),
    );
    await closeView(tester, d);
  });

  testWidgets('Add server › For Codex…: yours, stdio or HTTP, SSE said '
      'why not; a name with Codex’s : @ / . goes to the daemon', (
    tester,
  ) async {
    final (fake, d) = await codexPage(older: true, tester, claude: true);
    await tester.tap(find.text('Add server'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('For Codex…'));
    await tester.pumpAndSettle();
    expect(find.text('Add an MCP server for Codex'), findsOneWidget);
    expect(_inForm(find.text('User')), findsOne); // the one scope, as text
    expect(_inForm(find.text('Project')), findsNothing);
    // Why Project isn't offered, in the Project group's words.
    expect(
      _inForm(
        find.text(
          'Yours, in every folder. A project’s servers go in the project’s '
          '.codex/config.toml: Codex itself changes only yours.',
        ),
      ),
      findsOne,
    );
    expect(_inForm(find.text('stdio')), findsOne);
    expect(_inForm(find.text('HTTP')), findsOne);
    expect(_inForm(find.text('SSE')), findsNothing);
    expect(
      _inForm(find.text('Codex doesn’t speak SSE, so it isn’t offered.')),
      findsOne,
    );
    await tester.enterText(
      _inForm(find.byType(TextField)).at(0),
      'proof:rye@shop/v1.2',
    );
    await tester.enterText(_inForm(find.byType(TextField)).at(1), 'proof-mcp');
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect(
      (add.agent, add.scope, add.name),
      ('codex', 'user', 'proof:rye@shop/v1.2'),
    );
    expect(add.configJson, '{"command":"proof-mcp"}');
    expect(find.byType(Dialog), findsNothing);
    await closeView(tester, d);
  });

  testWidgets('an HTTP server for Codex goes with its URL and headers', (
    tester,
  ) async {
    final (fake, d) = await codexDaemon(older: true, tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openCodexForm(tester, d);
    await tester.tap(_inForm(find.text('HTTP')));
    await tester.pumpAndSettle();
    await tester.enterText(_inForm(find.byType(TextField)).at(0), 'plot-map');
    await tester.enterText(
      _inForm(find.byType(TextField)).at(1),
      'https://plots.example.com/mcp',
    );
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect(jsonDecode(add.configJson), {
      'type': 'http',
      'url': 'https://plots.example.com/mcp',
    });
    await closeView(tester, d);
  });

  testWidgets('an add the daemon refuses keeps the form, saying why in '
      'Codex’s words', (tester) async {
    final (_, d) = await codexDaemon(
      older: true,
      tester,
      addError: codexNushiRefused,
    );
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openCodexForm(tester, d);
    await tester.enterText(_inForm(find.byType(TextField)).at(0), 'nushi');
    await tester.enterText(_inForm(find.byType(TextField)).at(1), 'tools-mcp');
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    expect(_inForm(find.text(codexNushiRefused)), findsOne);
    expect(find.text('Add').last, findsOne); // ready to try again
    await closeView(tester, d);
  });

  testWidgets('a name starting with - is refused before the daemon', (
    tester,
  ) async {
    final (fake, d) = await codexDaemon(older: true, tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openCodexForm(tester, d);
    await tester.enterText(_inForm(find.byType(TextField)).at(0), '-v');
    await tester.enterText(_inForm(find.byType(TextField)).at(1), 'proof-mcp');
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    expect(_inForm(find.text('A name can’t start with -.')), findsOne);
    expect(fake.calls.whereType<AddMcpServerRequest>(), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('Edit… keeps a masked secret and the keys the form doesn’t '
      'show', (tester) async {
    final (fake, d) = await codexDaemon(older: true, tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openCodexForm(tester, d, server: codexOlderServers().first);
    expect(find.text('Edit Codex’s oven-timer'), findsOneWidget);
    expect(_inForm(find.text('••••')), findsOne);
    expect(
      _inForm(find.textContaining('reenter all values shown as ••••')),
      findsOne,
    );
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final edit = fake.calls.whereType<EditMcpServerRequest>().single;
    expect(
      (edit.agent, edit.scope, edit.name),
      ('codex', 'user', 'oven-timer'),
    );
    expect(jsonDecode(edit.configJson), {
      'command': 'oven-timer-mcp',
      'args': ['--stdio'],
      'env': {'OVEN_TOKEN': '••••'},
      'startup_timeout_sec': 20.0,
    });
    await closeView(tester, d);
  });

  testWidgets('Edit as JSON shows Codex’s HTTP server as the daemon gives '
      'it, and saves it back', (tester) async {
    final (fake, d) = await codexDaemon(older: true, tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    final server = codexOlderServers()[1]; // seed-catalog
    await openCodexForm(tester, d, server: server);
    await tester.tap(find.text('Edit as JSON'));
    await tester.pumpAndSettle();
    final json = tester.widget<TextField>(_inForm(find.byType(TextField)).last);
    expect(jsonDecode(json.controller!.text), jsonDecode(server.configJson));
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final edit = fake.calls.whereType<EditMcpServerRequest>().single;
    expect(jsonDecode(edit.configJson), jsonDecode(server.configJson));
    await closeView(tester, d);
  });

  testWidgets('Check again lists Codex’s servers again and checks them', (
    tester,
  ) async {
    final (fake, d) = await codexPage(older: true, tester);
    final before = fake.calls
        .whereType<ListMcpServersRequest>()
        .where((r) => r.agent == 'codex' && r.checkHealth)
        .length;
    await tester.tap(find.text('Check again'));
    await tester.pumpAndSettle();
    final after = fake.calls
        .whereType<ListMcpServersRequest>()
        .where((r) => r.agent == 'codex' && r.checkHealth)
        .length;
    expect(after, before + 1);
    await closeView(tester, d);
  });

  testWidgets('a Codex chat’s MCP widget lists the servers it uses, the '
      'project’s switch held', (tester) async {
    final (fake, d) = await codexDaemon(older: true, tester);
    final chat = ChatState('c1', codexFolder)..agent = 'codex';
    viewport(tester, const Size(340, 600), ratio: 3);
    await tester.pumpWidget(themed(PanelWidgets([mcpWidget(chat, d)])));
    await tester.pumpAndSettle();
    expect(find.text("In Codex's own config"), findsNothing);
    for (final name in ['oven-timer', 'seed-catalog', 'recipe-box']) {
      expect(find.text(name), findsOne, reason: name);
    }
    expect(find.text('Manage…'), findsOne);
    expect(
      fake.calls.whereType<ListMcpServersRequest>().map((r) => r.agent),
      everyElement('codex'),
    );
    expect(find.byType(Toggle), findsWidgets);
    await closeView(tester, d);
  });

  testWidgets('a Codex chat’s ⋯ offers MCP servers…, which opens the page '
      'on its folder', (tester) async {
    showDetails.value = false;
    viewport(tester, const Size(1700, 900));
    final fake = codexFake(older: true)
      ..chats.add(chat('c', 'codex', 'Proof the rye', folder: codexFolder));
    final d = await fake.connect(tester)
      ..select('c');
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Chat menu'));
    await tester.pumpAndSettle();
    final row = find.text('MCP servers…', findRichText: true);
    expect(row, findsOne);
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, codexFolder);
    await closeView(tester, d);
  }, variant: onMac);

  // A daemon before API 182 says Codex has no MCP Nushi reads: no part on
  // the page, no MCP servers… in its chat's ⋯, its widget's note.
  testWidgets('an older daemon: Codex keeps its servers in its own config', (
    tester,
  ) async {
    final (fake, d) = await codexDaemon(older: true, tester, claude: true);
    for (final a in fake.agents) {
      if (a.name == 'codex') {
        a
          ..mcp = false
          ..mcpShape = (a.mcpShape.deepCopy()..readOnlyScopes.clear());
      }
    }
    await listAgents(d.client);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(themed(McpView(daemon: d, folder: codexFolder)));
    await tester.pumpAndSettle();
    expect(find.text('Claude'), findsOne);
    expect(find.text('Codex'), findsNothing);
    expect(
      fake.calls.whereType<ListMcpServersRequest>().map((r) => r.agent),
      isNot(contains('codex')),
    );
    expect(knownAgents['codex']!.mcp, isFalse);
    final chat = ChatState('c1', codexFolder)..agent = 'codex';
    await tester.pumpWidget(themed(PanelWidgets([mcpWidget(chat, d)])));
    await tester.pumpAndSettle();
    expect(find.text("In Codex's own config"), findsOne);
    expect(find.text('Manage…'), findsNothing);
    await closeView(tester, d);
  });

  // Codex's part, its groups in every state, beside Claude's: wide in
  // the dark, narrow in the light.
  for (final (name, width, tokens) in [
    ('wide_dark', 1700.0, Tokens.dark),
    ('narrow_light', 720.0, Tokens.light),
  ]) {
    testWidgets('golden, Codex’s servers, $name', (tester) async {
      final (_, d) = await codexPage(
        older: true,
        tester,
        size: Size(width, 1100),
        tokens: tokens,
      );
      await expectLater(
        find.byType(McpView),
        matchesGoldenFile('goldens/mcp_codex_$name.png'),
      );
      await closeView(tester, d);
    });
  }
}
