import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/controls/menu.dart' show Menu, MenuEntry;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart' show SettingsGroup;

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_deshi_fixtures.dart';

// Deshi's part of Settings › MCP servers, and its chat's widget: a change
// counts from the next message, a project's switch is yours alone, and
// Nushi's own trust card says whether a project's servers count.

const _nextMessage = 'A chat picks up a change with its next message.';
const _notTrusted =
    'Folder not trusted: start a new Deshi chat in this folder and choose '
    'Start with them, then Check again.';

Finder _group(String title) =>
    find.ancestor(of: find.text(title), matching: find.byType(SettingsGroup));

/// [title]'s group's row [n].
Finder _actions(String title, int n) =>
    find.descendant(of: _group(title), matching: find.byType(McpActions)).at(n);

/// Opens the ⋯ menu of [title]'s group's row [n].
Future<void> _more(WidgetTester tester, String title, int n) async {
  final more = find.descendant(
    of: _actions(title, n),
    matching: find.byTooltip('More'),
  );
  await tester.ensureVisible(more);
  await tester.pumpAndSettle();
  await tester.tap(more);
  await tester.pumpAndSettle();
}

List<T> _asked<T>(FakeDaemon fake) => fake.calls.whereType<T>().toList();

void main() {
  setUpAll(loadFonts);

  testWidgets('its groups say where the servers are, that Claude reads the '
      'project’s too, and that nothing asks', (tester) async {
    final d = await deshiPage(tester, deshiFake());
    expect(
      find.text(
        'Yours, in every folder. Deshi calls their tools without asking.',
      ),
      findsOne,
    );
    expect(
      find.text(
        'The nearest .mcp.json, shared with everyone on the repository. '
        'Claude reads it too.',
      ),
      findsOne,
    );
    expect(find.text('Not used: the Project one has the same name'), findsOne);
    expect(find.text(longReason), findsOne);
    expect(find.text(_notTrusted), findsNothing);
    expect(find.text('3 need login'), findsOne);
    expect(find.text(refusedKey), findsOne);
    // No word of a chat that has to restart, on the page or in a tooltip.
    expect(find.textContaining('restart'), findsNothing);
    expect(deshiTooltips().where((t) => t.contains('restart')), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a switch of yours acts everywhere, a project’s for you alone, '
      'its file as it is', (tester) async {
    final fake = deshiFake();
    final d = await deshiPage(tester, fake);
    for (final now in ['On', 'Off']) {
      expect(
        deshiTooltips(),
        contains(
          '$now in every folder, for you only: set in $deshiYours. '
          '$_nextMessage',
        ),
      );
      expect(
        deshiTooltips(),
        contains(
          '$now in this project, for you only: $deshiProject stays as it is. '
          '$_nextMessage',
        ),
      );
    }
    final labels = find.descendant(
      of: _actions('Project', 2),
      matching: find.byType(Toggle),
    );
    await tester.ensureVisible(labels);
    await tester.pumpAndSettle();
    await tester.tap(labels);
    await tester.pumpAndSettle();
    final set = _asked<SetMcpServerOnRequest>(fake).single;
    expect(
      (set.agent, set.folder, set.scope, set.name, set.on),
      ('deshi', bakery, 'project', 'labels', true),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Log in for yours and the project’s, Log out under ⋯', (
    tester,
  ) async {
    final fake = deshiFake();
    final d = await deshiPage(tester, fake);
    expect(buttonLabeled('Log in'), findsNWidgets(3));
    await tester.ensureVisible(buttonLabeled('Log in').last);
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Log in').last);
    await tester.pumpAndSettle();
    expect(_asked<LoginMcpServerRequest>(fake).single.name, 'seed-shop');
    await _more(tester, 'Project', 1);
    await tester.tap(find.text('Log out'));
    await tester.pumpAndSettle();
    final out = _asked<LogoutMcpServerRequest>(fake).single;
    expect((out.agent, out.name), ('deshi', 'seed-shop'));
    // A program here has nothing to sign in to.
    await _more(tester, 'Project', 0);
    expect(find.text('Edit…'), findsOne);
    expect(find.text('Log out'), findsNothing);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Log out is off where it would sign out of another server of '
      'the name, saying so', (tester) async {
    MenuEntry logOut(String title) => tester
        .widget<Menu>(
          find.descendant(of: _actions(title, 0), matching: find.byType(Menu)),
        )
        .entries
        .firstWhere((e) => e.label == 'Log out');

    McpServer shed(String scope, String state) => McpServer(
      name: 'shed',
      scope: scope,
      configJson: '{"type":"http","url":"https://$scope.example/mcp"}',
      state: state,
    );
    var servers = [shed('user', 'connected'), shed('project', '')];
    servers.last.untrusted = true;
    final d = await deshiPage(tester, deshiFake(servers: () => servers));
    expect(logOut('User').onPick, isNotNull);
    final untrusted = logOut('Project');
    expect(untrusted.onPick, isNull);
    expect(
      untrusted.tooltip,
      'Deshi logs out of a project’s server only in a folder it trusts.',
    );

    servers = [shed('user', '')..shadowed = true, shed('project', 'connected')];
    await tester.tap(buttonLabeled('Check again'));
    await tester.pumpAndSettle();
    expect(logOut('Project').onPick, isNotNull);
    final hidden = logOut('User');
    expect(hidden.onPick, isNull);
    expect(
      hidden.tooltip,
      'Log out acts on the Project one of the same name, which is in use here.',
    );

    // The project's can't be used, so yours is.
    servers = [shed('user', 'connected'), shed('project', 'failed')];
    await tester.tap(buttonLabeled('Check again'));
    await tester.pumpAndSettle();
    expect(logOut('User').onPick, isNotNull);
    expect(logOut('Project').onPick, isNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('removing an address says that its sign-in goes, unless the '
      'other scope keeps it', (tester) async {
    McpServer shed(String scope) => McpServer(
      name: 'shed',
      scope: scope,
      source: scope == 'user' ? deshiYours : deshiProject,
      configJson: '{"type":"http","url":"https://shed.example/mcp"}',
      state: 'connected',
    );
    var servers = [shed('project')];
    final d = await deshiPage(tester, deshiFake(servers: () => servers));
    const goes = 'A sign-in to it is forgotten, in other projects too.';
    for (final said in [true, false]) {
      await _more(tester, 'Project', 0);
      await tester.tap(find.text('Remove…'));
      await tester.pumpAndSettle();
      expect(find.textContaining(goes), said ? findsOne : findsNothing);
      await tester.tap(buttonLabeled('Cancel'));
      await tester.pumpAndSettle();
      servers = [shed('user')..shadowed = true, shed('project')];
      await tester.tap(buttonLabeled('Check again'));
      await tester.pumpAndSettle();
    }
    await closeView(tester, d);
  }, variant: onMac);

  test('a program that has a url too is shown as a program', () {
    final c = {'type': 'stdio', 'command': 'rake', 'url': 'https://a.example'};
    expect((transport(c), target(c)), ('stdio', 'rake'));
  });

  testWidgets('a new chat past the trust card: its servers are asked for '
      'again, on the page too', (tester) async {
    var trusted = false;
    final fake = deshiFake(
      servers: () => trusted ? deshiServers() : deshiUntrusted(),
    );
    final lists = fake.answer!;
    fake.answer = (input) => switch (input) {
      CheckFolderRequest() => CheckFolderResponse(
        key: 'k',
        runs: [
          if (!trusted)
            FolderRun(
              file: deshiProject,
              what: 'MCP server oven-timer',
              command: 'oven-mcp --site',
            ),
        ],
      ),
      TrustFolderRequest() => () {
        trusted = true;
        return TrustFolderResponse();
      }(),
      _ => lists(input),
    };
    final d = await openApp(tester, fake);
    expect(find.text('Folder not trusted'), findsNWidgets(3));

    // Without them: a chat, and nothing is trusted.
    var start = d.startChat(bakery, 'deshi');
    await tester.pumpAndSettle();
    expect(find.text('bakery-site has MCP servers of its own'), findsOne);
    expect(find.text('Start anyway'), findsNothing);
    await tester.tap(buttonLabeled('Start without them'));
    await tester.pumpAndSettle();
    expect(await start, isNotNull);
    expect(fake.started, hasLength(1));
    expect(_asked<TrustFolderRequest>(fake), isEmpty);
    expect(find.text('Folder not trusted'), findsNWidgets(3));

    start = d.startChat(bakery, 'deshi');
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Start with them'));
    await tester.pumpAndSettle();
    expect(await start, isNotNull);
    expect(fake.started, hasLength(2));
    expect(_asked<TrustFolderRequest>(fake).single.key, 'k');
    expect(find.text('Folder not trusted'), findsNothing);
    d.showMcp(bakery);
    await tester.pumpAndSettle();
    expect(find.text('Folder not trusted'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a folder that isn’t trusted: the project’s servers stay, '
      'marked, without a switch, and the group says what to do', (
    tester,
  ) async {
    final d = await deshiPage(tester, deshiFake(servers: deshiUntrusted));
    expect(find.text(_notTrusted), findsOne);
    expect(
      find.descendant(
        of: _group('Project'),
        matching: find.text('Folder not trusted'),
      ),
      findsNWidgets(3),
    );
    expect(
      find.descendant(of: _group('Project'), matching: find.byType(Toggle)),
      findsNothing,
    );
    expect(find.textContaining('Not used:'), findsNothing);
    expect(find.textContaining('in a terminal'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('removing a project’s server names its file and who reads it', (
    tester,
  ) async {
    final fake = deshiFake();
    final d = await deshiPage(tester, fake);
    await _more(tester, 'Project', 0);
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(
      find.text(
        'It goes from $deshiProject, shared with everyone on the '
        'project. Claude reads this file too.',
      ),
      findsOne,
    );
    await tester.tap(buttonLabeled('Remove'));
    await tester.pumpAndSettle();
    final gone = _asked<RemoveMcpServerRequest>(fake).single;
    expect((gone.scope, gone.name), ('project', 'oven-timer'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the add form: yours or the project’s, no SSE, a token from '
      'the environment, and as JSON', (tester) async {
    final fake = deshiFake(trusted: false);
    final d = await deshiPage(tester, fake);
    await tester.tap(buttonLabeled('Add server'));
    await tester.pumpAndSettle();
    expect(find.text('Add an MCP server for Deshi'), findsOne);
    expect(find.text('Yours, in every folder.'), findsOne);
    expect(
      find.text('Deshi doesn’t speak SSE, so it isn’t offered.'),
      findsOne,
    );
    await tester.tap(find.text('Project').last);
    await tester.pumpAndSettle();
    expect(
      find.text(
        'In the nearest .mcp.json, shared with everyone on it. Claude reads '
        'this file too. Deshi loads it once you trust this folder.',
      ),
      findsOne,
    );
    expect(
      find.text(
        'This file is usually committed: keep tokens out of it. Deshi can '
        r'take one from your environment: write ${NAME} for it.',
      ),
      findsOne,
    );
    await tester.enterText(find.widgetWithText(TextField, 'my-server'), 'rye');
    await tester.tap(buttonLabeled('Edit as JSON'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byWidgetPredicate((w) => w is TextField && w.expands),
      r'{"url": "https://rye.example/mcp", "headers": {"X-Key": "${RYE}"}}',
    );
    await tester.tap(buttonLabeled('Add'));
    await tester.pumpAndSettle();
    final add = _asked<AddMcpServerRequest>(fake).single;
    expect((add.agent, add.scope, add.name), ('deshi', 'project', 'rye'));
    expect(jsonDecode(add.configJson), {
      'url': 'https://rye.example/mcp',
      'headers': {'X-Key': r'${RYE}'},
    });
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no server at all: the page and the widget say how to add '
      'one', (tester) async {
    final d = await openApp(tester, deshiFake(servers: () => []));
    expect(find.text('No MCP servers. Choose Manage… to add one.'), findsOne);
    d.showMcp(bakery);
    await tester.pumpAndSettle();
    expect(
      find.text('None yet. Choose Add server at the top to add one.'),
      findsOne,
    );
    expect(find.text('None'), findsNWidgets(2)); // the header, the project's
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its chat’s widget: the servers with their switches, and why '
      'the project’s aren’t loaded', (tester) async {
    final fake = deshiFake(servers: deshiUntrusted);
    final d = await openApp(tester, fake);
    expect(find.text('Deshi has none'), findsNothing);
    expect(find.text('oven-timer'), findsNWidgets(2));
    expect(find.byTooltip(_notTrusted), findsNWidgets(3));
    expect(find.byTooltip(refusedKey), findsOne);
    final toggle = find.byTooltip(
      'On in every folder, for you only: set in $deshiYours. '
      '$_nextMessage',
    );
    await tester.ensureVisible(toggle.first);
    await tester.pumpAndSettle();
    await tester.tap(
      find.descendant(of: toggle.first, matching: find.byType(Toggle)),
    );
    await tester.pumpAndSettle();
    expect(_asked<SetMcpServerOnRequest>(fake).single.name, 'garden');
    // The daemon says of no Deshi chat that its servers changed.
    expect(find.textContaining('restart'), findsNothing);
    expect(buttonLabeled('Reload'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  test('in the assistant’s home the note sends nobody to a terminal', () {
    expect(
      McpServers.untrustedNote('deshi', home: true),
      'Folder not trusted: Deshi doesn’t load these in the assistant’s home. '
      'Add a server under Yours instead.',
    );
  });

  testWidgets('a project server in the assistant’s home isn’t said to load', (
    tester,
  ) async {
    final fake = withAssistant(
      deshiFake(servers: deshiUntrusted),
      agent: 'deshi',
    );
    final d = await openApp(tester, fake);
    d.showMcp(assistantHome, agent: 'deshi');
    await tester.pumpAndSettle();
    expect(_group('This assistant only'), findsOne);
    expect(
      find.textContaining('only the assistant’s chat loads'),
      findsNothing,
    );
    expect(find.text('The home’s .mcp.json.'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);
}
