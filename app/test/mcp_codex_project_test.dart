import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_codex_fixtures.dart';

// Codex's project servers on Settings › MCP servers, as the daemon says
// them now: added, edited, removed and switched in the project's
// .codex/config.toml, which everyone on it shares; what the page says of
// trust and of tokens in that file; sign-in only where Codex in a
// terminal trusts the folder. An older daemon's read-only project is
// mcp_codex_test.dart's; the renders are mcp_codex_renders_test.dart.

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

/// The entries of the menu on [name]'s row in [scope].
List<MenuEntry> _menu(WidgetTester tester, String name, String scope) => tester
    .widget<Menu>(
      find.descendant(
        of: find.byWidgetPredicate(
          (w) =>
              w is McpActions &&
              w.server.name == name &&
              w.server.scope == scope,
        ),
        matching: find.byType(Menu),
      ),
    )
    .entries;

/// The entry [label] of seed-plot's menu.
MenuEntry _entry(WidgetTester tester, String label) =>
    _menu(tester, 'seed-plot', 'project').firstWhere((e) => e.label == label);

Finder _inForm(Finder f) =>
    find.descendant(of: find.byType(Dialog), matching: f);

/// Every tooltip's words on the screen.
List<String> _tips() => [
  for (final t in find.byType(Tooltip).evaluate())
    (t.widget as Tooltip).message ?? '',
];

const _trustNote =
    'Codex chats in Nushi use a project’s servers. Codex in a terminal '
    'uses them once you trust this folder there.';
const _committed =
    'This file is usually committed: keep tokens out of it. Codex can take '
    'one from your environment by its name: env_vars or '
    'bearer_token_env_var, in Edit as JSON.';

void main() {
  setUpAll(loadFonts);

  testWidgets('the Project group is changed here: its words, an active '
      'switch set in the shared file, Edit… and Remove… open', (tester) async {
    final (fake, d) = await codexPage(tester);
    final list = McpServers.of(d, codexFolder, agent: 'codex');
    expect(list.readOnly('project'), isFalse);
    expect(
      find.text(
        'The project’s .codex/config.toml, shared with everyone on it.',
      ),
      findsOne,
    );
    expect(find.textContaining('Change them in that file'), findsNothing);
    expect(find.text(codexProjectHeld), findsNothing);
    expect(find.text(_trustNote, findRichText: true), findsNothing);
    final project = _switch(tester, 'recipe-box', 'project');
    expect(project.run, isNotNull);
    expect(
      _tips(),
      contains(
        'On in this project, for everyone on it: set in '
        '${tildePath(codexProject)}. Chats pick up a change when they '
        'restart.',
      ),
    );
    await _switch(tester, 'seed-plot', 'project').run!(on: true);
    await tester.pumpAndSettle();
    final on = fake.calls.whereType<SetMcpServerOnRequest>().single;
    expect(
      (on.agent, on.folder, on.scope, on.name, on.on),
      ('codex', codexFolder, 'project', 'seed-plot', true),
    );

    await tester.tap(_more('recipe-box', 'project'));
    await tester.pumpAndSettle();
    expect(_entry(tester, 'Edit…').onPick, isNotNull);
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(find.text('Remove recipe-box?'), findsOne);
    expect(
      find.text(
        'It goes from the Project scope: the project’s .codex/config.toml, '
        'shared with everyone on it.',
      ),
      findsOne,
    );
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
    final rm = fake.calls.whereType<RemoveMcpServerRequest>().single;
    expect((rm.scope, rm.name), ('project', 'recipe-box'));
    await closeView(tester, d);
  });

  testWidgets('in a folder Codex in a terminal doesn’t trust, the group '
      'says both, and sign-in is held, saying why', (tester) async {
    final (fake, d) = await codexPage(tester, trusted: false);
    expect(find.text('Folder not trusted in Codex: $_trustNote'), findsOne);
    await tester.tap(_more('seed-plot', 'project'));
    await tester.pumpAndSettle();
    const held =
        'Codex signs in to a project’s server only in a folder it trusts: '
        'run codex here in a terminal and trust it first.';
    for (final label in ['Log in', 'Log out']) {
      final e = _entry(tester, label);
      expect(e.onPick, isNull, reason: label);
      expect(e.tooltip, held, reason: label);
    }
    await tester.tap(find.text('Log in').last); // the menu's
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<LoginMcpServerRequest>(), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('where Codex trusts the folder, a project’s URL server signs '
      'in and out from its menu; a command’s has neither', (tester) async {
    final (fake, d) = await codexPage(tester, trusted: true);
    expect(find.textContaining('Folder not trusted'), findsNothing);
    await tester.tap(_more('recipe-box', 'project'));
    await tester.pumpAndSettle();
    expect(_menu(tester, 'recipe-box', 'project').map((e) => e.label), [
      'Edit…',
      'Remove…',
    ]);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    for (final label in ['Log in', 'Log out']) {
      await tester.tap(_more('seed-plot', 'project'));
      await tester.pumpAndSettle();
      await tester.tap(find.text(label).last); // the menu's
      await tester.pumpAndSettle();
    }
    final login = fake.calls.whereType<LoginMcpServerRequest>().single;
    final logout = fake.calls.whereType<LogoutMcpServerRequest>().single;
    expect(
      [(login.agent, login.folder, login.name), (logout.agent, logout.name)],
      [('codex', codexFolder, 'seed-plot'), ('codex', 'seed-plot')],
    );
    await closeView(tester, d);
  });

  testWidgets('the add form offers yours and the project’s; the project’s '
      'says where it goes, who uses it, and to keep tokens out', (
    tester,
  ) async {
    final (fake, d) = await codexDaemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openCodexForm(tester, d);
    expect(_inForm(find.text('User')), findsOne);
    expect(_inForm(find.text('Project')), findsOne);
    expect(_inForm(find.text('Yours, in every folder.')), findsOne);
    expect(_inForm(find.textContaining('usually committed')), findsNothing);
    await tester.tap(_inForm(find.text('Project')));
    await tester.pumpAndSettle();
    expect(
      _inForm(
        find.text(
          'In the project’s .codex/config.toml, shared with everyone on it. '
          '$_trustNote',
        ),
      ),
      findsOne,
    );
    expect(_inForm(find.text(_committed)), findsOne);
    await tester.tap(_inForm(find.text('HTTP')));
    await tester.pumpAndSettle();
    expect(_inForm(find.text(_committed)), findsOne); // under the headers too
    await tester.enterText(_inForm(find.byType(TextField)).at(0), 'seed-plot');
    await tester.enterText(
      _inForm(find.byType(TextField)).at(1),
      'https://plots.example.com/mcp',
    );
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect(
      (add.agent, add.folder, add.scope, add.name),
      ('codex', codexFolder, 'project', 'seed-plot'),
    );
    expect(jsonDecode(add.configJson), {
      'type': 'http',
      'url': 'https://plots.example.com/mcp',
    });
    await closeView(tester, d);
  });

  testWidgets('where the daemon says the folder is trusted, the form says '
      'no more of trust', (tester) async {
    final (_, d) = await codexDaemon(tester, trusted: true);
    viewport(tester, const Size(1000, 900), ratio: 3);
    final list = McpServers.of(d, codexFolder, agent: 'codex');
    await list.refresh();
    await openCodexForm(tester, d);
    await tester.tap(_inForm(find.text('Project')));
    await tester.pumpAndSettle();
    expect(
      _inForm(
        find.text(
          'In the project’s .codex/config.toml, shared with everyone on it.',
        ),
      ),
      findsOne,
    );
    await closeView(tester, d);
  });

  testWidgets('editing a project’s server keeps its scope and its masked '
      'secret, and says to keep tokens out of the file', (tester) async {
    final (fake, d) = await codexDaemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    final server = McpServer(
      name: 'oven-timer',
      scope: 'project',
      source: codexProject,
      configJson: '{"command":"oven-timer-mcp","env":{"OVEN_TOKEN":"••••"}}',
      state: 'unknown',
    );
    await openCodexForm(tester, d, server: server);
    expect(find.text('Edit Codex’s oven-timer'), findsOne);
    expect(_inForm(find.text('Project')), findsOne); // its scope, as text
    expect(_inForm(find.text(_committed)), findsOne);
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final edit = fake.calls.whereType<EditMcpServerRequest>().single;
    expect((edit.scope, edit.name), ('project', 'oven-timer'));
    expect(jsonDecode(edit.configJson), {
      'command': 'oven-timer-mcp',
      'env': {'OVEN_TOKEN': '••••'},
    });
    await closeView(tester, d);
  });

  testWidgets('Claude’s project scope says to keep tokens out of its file '
      'too, without Codex’s keys; its local scope doesn’t', (tester) async {
    final fake = FakeDaemon([])
      ..answer = (input) => switch (input) {
        ListMcpServersRequest() => ListMcpServersResponse(),
        _ => null,
      };
    for (final a in fake.agents) {
      a.mcp = a.name == 'claude';
    }
    final d = await fake.connect(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(
      MaterialApp(
        theme: const NushiTheme(Tokens.dark).toThemeData(),
        home: Builder(
          builder: (context) => Scaffold(
            body: TextButton(
              onPressed: () => mcpForm(
                context,
                McpServers.of(d, codexFolder, agent: 'claude'),
              ),
              child: const Text('open'),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    await tester.tap(_inForm(find.text('Project')));
    await tester.pumpAndSettle();
    expect(
      _inForm(
        find.text('This file is usually committed: keep tokens out of it.'),
      ),
      findsOne,
    );
    await tester.tap(_inForm(find.text('Local')));
    await tester.pumpAndSettle();
    expect(_inForm(find.textContaining('usually committed')), findsNothing);
    await closeView(tester, d);
  });
}
