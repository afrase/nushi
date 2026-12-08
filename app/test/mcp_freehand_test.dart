import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';

/// Freehand's servers (yours only, from its config.json) beside Claude's:
/// one connected, one failed in Freehand's words, one persistent the check
/// leaves alone.
Future<(FakeDaemon, Daemon)> _daemon(WidgetTester tester) async {
  const source = '/Users/me/.freehand/config.json';
  final fake = FakeDaemon([])
    ..answer = (input) => switch (input) {
      ListMcpServersRequest(agent: 'freehand') => ListMcpServersResponse(
        servers: [
          McpServer(
            name: 'docs-search',
            scope: 'user',
            source: source,
            configJson:
                '{"type":"http","url":"https://docs.example.com/mcp",'
                '"headers":{"Authorization":"••••"}}',
            state: 'connected',
          ),
          McpServer(
            name: 'notes',
            scope: 'user',
            source: source,
            configJson:
                '{"command":"notes-mcp","args":["--root","~/notes"],'
                '"env":{"NOTES_KEY":"••••"}}',
            state: 'failed',
            detail: 'could not start `notes-mcp --root ~/notes` (No such file)',
          ),
          McpServer(
            name: 'sqlite',
            scope: 'user',
            source: source,
            configJson: '{"command":"sqlite-mcp","persistent":true}',
            state: 'unknown',
            detail:
                'Persistent: Nushi doesn’t start Freehand’s background '
                'process to check it',
          ),
        ],
      ),
      ListMcpServersRequest() => ListMcpServersResponse(
        servers: [
          McpServer(
            name: 'github',
            scope: 'user',
            configJson: '{"type":"http","url":"https://api.example.com/mcp"}',
            state: 'connected',
          ),
        ],
      ),
      RemoveMcpServerRequest() => RemoveMcpServerResponse(),
      _ => null,
    };
  for (final a in fake.agents) {
    a.mcp = a.name == 'claude' || a.name == 'freehand';
  }
  return (fake, await fake.connect(tester));
}

/// The add form for Freehand, opened from a button; the edit form for
/// [server].
Widget _form(Daemon d, Tokens tokens, {McpServer? server}) => MaterialApp(
  debugShowCheckedModeBanner: false,
  theme: NushiTheme(tokens).toThemeData(),
  home: Builder(
    builder: (context) => Scaffold(
      body: Center(
        child: TextButton(
          onPressed: () => mcpForm(
            context,
            McpServers.of(d, '/Users/me/form', agent: 'freehand'),
            server: server,
          ),
          child: const Text('open'),
        ),
      ),
    ),
  ),
);

void main() {
  setUpAll(loadFonts);

  final calls = agentWords('freehand').mcpCalls!;

  testWidgets('the page lists Freehand’s servers under Freehand, without a '
      'switch, and says it has yours only, called from its bash tool', (
    tester,
  ) async {
    final (fake, d) = await _daemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(
      themed(McpView(daemon: d, folder: '/Users/me/app')),
    );
    await tester.pumpAndSettle();
    final asked = fake.calls.whereType<ListMcpServersRequest>();
    expect(asked.map((r) => r.agent).toSet(), {'claude', 'freehand'});
    expect(find.text('Freehand'), findsOneWidget);
    expect(
      find.text('${McpView.userOnlyAbout('Freehand')} $calls'),
      findsOneWidget,
    );
    expect(calls, isNot(contains('—'))); // no dash as a separator
    for (final name in ['docs-search', 'notes', 'sqlite']) {
      expect(find.text(name), findsOneWidget);
    }
    expect(find.text('NOTES_KEY=••••'), findsOneWidget);
    expect(find.text('Authorization: ••••'), findsOneWidget);
    expect(find.textContaining('could not start'), findsOneWidget);
    expect(find.text('Not checked'), findsOneWidget); // the persistent one
    expect(find.textContaining('Persistent: Nushi doesn’t'), findsOneWidget);
    expect(find.byType(Toggle), findsOneWidget); // Claude's alone
    await closeView(tester, d);
  });

  testWidgets('Add server › For Freehand… opens its form: yours only, no '
      'SSE, and how Freehand calls the tools', (tester) async {
    final (fake, d) = await _daemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(
      themed(McpView(daemon: d, folder: '/Users/me/app')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add server'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('For Freehand…'));
    await tester.pumpAndSettle();
    expect(find.text('Add an MCP server for Freehand'), findsOneWidget);
    Finder inForm(Finder f) =>
        find.descendant(of: find.byType(Dialog), matching: f);
    expect(
      inForm(find.textContaining('reads no project’s MCP servers')),
      findsOne,
    );
    expect(inForm(find.textContaining(calls)), findsOne);
    expect(inForm(find.text('Project')), findsNothing); // no scope to pick
    expect(inForm(find.text('SSE')), findsNothing);
    await tester.enterText(inForm(find.byType(TextField)).at(0), 'git');
    await tester.enterText(inForm(find.byType(TextField)).at(1), 'git-mcp');
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect((add.agent, add.scope, add.name), ('freehand', 'user', 'git'));
    expect(add.configJson, '{"command":"git-mcp"}');
    await closeView(tester, d);
  });

  testWidgets('a URL’s server offers no Log out, since Freehand has no '
      'sign-in; Claude’s still does', (tester) async {
    final (_, d) = await _daemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(
      themed(McpView(daemon: d, folder: '/Users/me/app')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('More').at(1)); // docs-search
    await tester.pumpAndSettle();
    expect(find.text('Remove…'), findsOneWidget);
    expect(find.text('Log out'), findsNothing);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('More').at(0)); // Claude's github
    await tester.pumpAndSettle();
    expect(find.text('Log out'), findsOneWidget);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });

  testWidgets('Remove… asks first, naming Freehand’s file, then removes', (
    tester,
  ) async {
    final (fake, d) = await _daemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await tester.pumpWidget(
      themed(McpView(daemon: d, folder: '/Users/me/app')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('More').at(2)); // notes
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(find.text('Remove notes?'), findsOneWidget);
    expect(
      find.textContaining('It goes from your Freehand settings ('),
      findsOneWidget,
    );
    expect(fake.calls.whereType<RemoveMcpServerRequest>(), isEmpty);
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
    final rm = fake.calls.whereType<RemoveMcpServerRequest>().single;
    expect((rm.agent, rm.scope, rm.name), ('freehand', 'user', 'notes'));
    await closeView(tester, d);
  });

  testWidgets('Edit… saves a server whose name Freehand took and the add '
      'form wouldn’t (a dot in it)', (tester) async {
    final (fake, d) = await _daemon(tester);
    final answer = fake.answer;
    fake.answer = (input) => input is EditMcpServerRequest
        ? EditMcpServerResponse()
        : answer?.call(input);
    viewport(tester, const Size(720, 900), ratio: 3);
    final server = McpServer(
      name: 'docs.v2',
      scope: 'user',
      configJson: '{"command":"docs-mcp"}',
    );
    await tester.pumpWidget(_form(d, Tokens.dark, server: server));
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    final edit = fake.calls.whereType<EditMcpServerRequest>().single;
    expect((edit.agent, edit.name), ('freehand', 'docs.v2'));
    expect(find.byType(Dialog), findsNothing);
    await closeView(tester, d);
  });

  for (final (name, width, tokens) in [
    ('wide_dark', 1700.0, Tokens.dark),
    ('narrow_light', 720.0, Tokens.light),
  ]) {
    testWidgets('golden, Claude’s and Freehand’s, $name', (tester) async {
      final (_, d) = await _daemon(tester);
      viewport(tester, Size(width, 1300), ratio: 3);
      await tester.pumpWidget(
        themed(
          McpView(daemon: d, folder: '/Users/me/$name'),
          tokens: tokens,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(McpView),
        matchesGoldenFile('goldens/mcp_freehand_$name.png'),
      );
      await render(tester, find.byType(MaterialApp), 'mcp_freehand_$name');
      await closeView(tester, d);
    });
  }

  for (final tokens in [Tokens.dark, Tokens.light]) {
    final theme = tokens.brightness.name;
    testWidgets('golden, Freehand’s add form, $theme', (tester) async {
      final (_, d) = await _daemon(tester);
      viewport(tester, const Size(720, 900), ratio: 3);
      await tester.pumpWidget(_form(d, tokens));
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      FocusManager.instance.primaryFocus?.unfocus();
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(Dialog),
        matchesGoldenFile('goldens/mcp_freehand_form_$theme.png'),
      );
      await closeView(tester, d);
    });
  }

  // The page in the looks the goldens leave out (`make renders`).
  if (rendering) {
    for (final (name, width, tokens) in [
      ('wide_light', 1700.0, Tokens.light),
      ('narrow_dark', 720.0, Tokens.dark),
    ]) {
      testWidgets('Claude’s and Freehand’s, $name', (tester) async {
        final (_, d) = await _daemon(tester);
        viewport(tester, Size(width, 1300));
        await tester.pumpWidget(
          themed(
            McpView(daemon: d, folder: '/Users/me/$name'),
            tokens: tokens,
            banner: false,
          ),
        );
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_freehand_$name');
        await closeView(tester, d);
      });
    }
  }

  // The form and the page to look at, full size (`make renders`).
  for (final tokens in [Tokens.dark, if (rendering) Tokens.light]) {
    for (final width in [1700.0, 720.0]) {
      final name =
          'mcp_form_freehand_${width.toInt()}_${tokens.brightness.name}';
      testWidgets('Freehand’s form, $name', (tester) async {
        final (_, d) = await _daemon(tester);
        viewport(tester, Size(width, 900));
        await tester.pumpWidget(_form(d, tokens));
        await tester.tap(find.text('open'));
        await tester.pumpAndSettle();
        FocusManager.instance.primaryFocus?.unfocus();
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), name);
        await closeView(tester, d);
      });
    }
  }
}
