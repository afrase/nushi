import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/controls.dart' show Segmented, Toggle;
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'assistant/u5_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Settings › MCP servers on the assistant's home (scope G, lean call 8):
// a line on whom its servers reach, Claude's groups as This assistant
// only and Yours, the form's scope on the home's own, no Local and no
// PiG project scope, no switch on one of yours, and a server only a
// terminal asks about Ready. Another folder keeps the page as it was.

/// Another folder (invented).
const _elsewhere = '/Users/me/garden-log';

Future<Daemon> _page(
  WidgetTester tester,
  FakeDaemon fake, {
  String folder = assistantHome,
}) async {
  viewport(tester, const Size(1000, 900));
  final d = await fake.connect(tester);
  await tester.pumpWidget(themed(McpView(daemon: d, folder: folder)));
  await tester.pumpAndSettle();
  return d;
}

/// The row of the server named [name].
Finder _rowOf(String name) => find.ancestor(
  of: find.text(name),
  matching: find.byWidgetPredicate((w) => w.runtimeType.toString() == '_Row'),
);

void main() {
  setUpAll(loadFonts);

  testWidgets("the home's line and groups; another folder keeps Project, "
      'User and Local', (tester) async {
    final d = await _page(tester, assistantWithMcp());
    expect(find.text(homeLine), findsOne);
    expect(find.text('This assistant only'), findsOne);
    expect(find.text('Yours'), findsOne);
    // No claude.ai group while it's empty: the assistant's data comes
    // through MCP servers. Plugins stay.
    for (final gone in ['Local', 'Project', 'User', 'claude.ai']) {
      expect(find.text(gone), findsNothing, reason: gone);
    }
    expect(find.text('Plugins'), findsOne);
    await tester.pumpWidget(themed(McpView(daemon: d, folder: _elsewhere)));
    await tester.pumpAndSettle();
    expect(find.text(homeLine), findsNothing);
    for (final shown in ['Local', 'Project', 'User', 'claude.ai']) {
      expect(find.text(shown), findsOne, reason: shown);
    }
    expect(find.text('This assistant only'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('in the home, one of yours has words for a switch; a home '
      'server keeps its switch; elsewhere both have one', (tester) async {
    final fake = assistantWithMcp(
      servers: [
        mailServer(),
        calendarServer(state: 'connected'),
      ],
    );
    final d = await _page(tester, fake);
    // The daemon's way out of its refusal, never a terminal.
    expect(homeNoSwitch, 'Remove it, or keep it on.');
    expect(
      find.descendant(of: _rowOf('mail'), matching: find.text(homeNoSwitch)),
      findsOne,
    );
    expect(
      find.descendant(of: _rowOf('mail'), matching: find.byType(Toggle)),
      findsNothing,
    );
    expect(
      find.descendant(of: _rowOf('calendar'), matching: find.byType(Toggle)),
      findsOne,
    );
    expect(find.text('for the assistant'), findsOne);
    await tester.tap(
      find.descendant(of: _rowOf('calendar'), matching: find.byType(Toggle)),
    );
    await tester.pumpAndSettle();
    final set = fake.calls.whereType<SetMcpServerOnRequest>().single;
    expect(
      (set.folder, set.scope, set.name, set.on),
      (assistantHome, 'project', 'calendar', false),
    );

    await tester.pumpWidget(themed(McpView(daemon: d, folder: _elsewhere)));
    await tester.pumpAndSettle();
    expect(find.text(homeNoSwitch), findsNothing);
    expect(
      find.descendant(of: _rowOf('mail'), matching: find.byType(Toggle)),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("nothing on the home's page sends you to a terminal: a "
      "plugin's server offers its plugin; elsewhere the trust note keeps "
      'it', (tester) async {
    final plugin = McpServer(
      name: 'plugin:sketchbook:draw',
      scope: 'plugin',
      configJson: '{"command":"sketch-mcp"}',
      state: 'connected',
    );
    final d = await _page(
      tester,
      assistantWithMcp(servers: [mailServer(), calendarServer(), plugin]),
    );
    final says = [
      for (final t in tester.widgetList<Text>(find.byType(Text))) ?t.data,
      for (final t in tester.widgetList<Tooltip>(find.byType(Tooltip)))
        ?t.message,
    ];
    expect(says.where((s) => s.contains('terminal')), isEmpty);
    expect(
      find.descendant(
        of: _rowOf('plugin:sketchbook:draw'),
        matching: find.text('Off only with its plugin'),
      ),
      findsOne,
    );
    expect(
      find.byTooltip(
        'In the assistant’s home turning it off would change Claude’s own '
        'settings. Keep it on, or turn off its whole plugin.',
      ),
      findsOne,
    );
    expect(
      McpServers.untrustedNote('pig', home: true),
      isNot(contains('terminal')),
    );

    await tester.pumpWidget(themed(McpView(daemon: d, folder: _elsewhere)));
    await tester.pumpAndSettle();
    expect(find.text('Off only with its plugin'), findsNothing);
    expect(McpServers.untrustedNote('pig'), contains('in a terminal'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a home server only a terminal asks about is Ready, with no '
      'Approve; elsewhere it waits for approval', (tester) async {
    final d = await _page(tester, assistantWithMcp());
    final list = McpServers.of(d, assistantHome, agent: 'claude');
    expect(find.text('Ready'), findsOne);
    expect(find.byTooltip(list.readyTip), findsWidgets);
    expect(list.readyTip, 'The assistant’s chat loads it without asking.');
    expect(find.text('Approve'), findsNothing);
    expect(find.text('Waiting for approval'), findsNothing);
    expect(find.text('1 waiting for approval'), findsNothing);

    await tester.pumpWidget(themed(McpView(daemon: d, folder: _elsewhere)));
    await tester.pumpAndSettle();
    expect(find.text('Ready'), findsNothing);
    expect(find.text('Waiting for approval'), findsOne);
    expect(find.text('Approve'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("one of yours Claude didn't check for want of trust says the "
      "chat loads it, never to run Claude in the home; elsewhere Claude's "
      'words stay', (tester) async {
    const words = 'Not checked (folder not trusted; run `claude` here)';
    final mail = mailServer(state: 'unknown')..detail = words;
    final d = await _page(
      tester,
      assistantWithMcp(servers: [mail, calendarServer()]),
    );
    const line =
        'Claude checks your servers only in a folder it trusts. The '
        'assistant’s chat still loads them.';
    expect(
      McpServers.of(d, assistantHome, agent: 'claude').detailIn(mail),
      line,
    );
    expect(McpServers.of(d, _elsewhere, agent: 'claude').detailIn(mail), words);
    for (final width in [1700.0, 720.0]) {
      viewport(tester, Size(width, 900));
      await tester.pumpAndSettle();
      expect(
        find.descendant(of: _rowOf('mail'), matching: find.text(line)),
        findsOne,
      );
      expect(find.textContaining('run `claude`'), findsNothing);
      expectTextInside(tester, width);
      await render(
        tester,
        find.byType(MaterialApp),
        'assistant_mcp_unchecked_${width.toInt()}',
      );
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the form in the home: This assistant only first and picked, '
      'Yours, no Local; it adds to the home', (tester) async {
    final fake = assistantWithMcp();
    final d = await _page(tester, fake);
    await tester.tap(find.text('Add server'));
    await tester.pumpAndSettle();
    final scopes = tester.widget<Segmented<String>>(
      find.byType(Segmented<String>).first,
    );
    expect(scopes.value, 'project');
    expect(scopes.segments.map((s) => s.$2), ['This assistant only', 'Yours']);
    expect(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.text(
          'The home’s .mcp.json: only the assistant’s chat loads it.',
        ),
      ),
      findsOne,
    );
    await tester.enterText(find.byType(TextField).first, 'notes');
    await tester.enterText(find.byType(TextField).at(1), 'notes-mcp');
    await tester.tap(buttonLabeled('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect(
      (add.folder, add.scope, add.name),
      (assistantHome, 'project', 'notes'),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('elsewhere the form keeps User, Project and Local, Yours '
      'picked', (tester) async {
    final d = await _page(tester, assistantWithMcp(), folder: _elsewhere);
    await tester.tap(find.text('Add server'));
    await tester.pumpAndSettle();
    final scopes = tester.widget<Segmented<String>>(
      find.byType(Segmented<String>).first,
    );
    expect(scopes.value, 'user');
    expect(scopes.segments.map((s) => s.$2), ['User', 'Project', 'Local']);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("PiG's project scope: not in the home's page or form, there "
      'elsewhere', (tester) async {
    final fake = assistantWithMcp(reads: {'claude', 'pig'}, servers: []);
    final d = await _page(tester, fake);
    final pig = McpServers.of(d, assistantHome, agent: 'pig');
    expect(pig.addScopes, ['user']);
    expect(pig.offers('project'), isFalse);
    // Claude's This assistant only, PiG's Yours and Claude's: no
    // project group of PiG's.
    expect(find.text('Project'), findsNothing);
    final ctx = tester.element(find.byType(McpView));
    final opened = mcpForm(ctx, pig);
    await tester.pumpAndSettle();
    expect(find.byType(Segmented<String>), findsNWidgets(1)); // transport
    expect(find.text('Yours'), findsWidgets);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    await opened;
    final there = McpServers.of(d, _elsewhere, agent: 'pig');
    expect(there.addScopes, ['user', 'project']);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Log in on a home server signs in with the home', (tester) async {
    final fake = assistantWithMcp(
      servers: [calendarServer(state: 'needs_auth')],
    );
    final d = await _page(tester, fake);
    await tester.tap(find.text('Log in'));
    await tester.pumpAndSettle();
    final login = fake.calls.whereType<LoginMcpServerRequest>().single;
    expect(
      (login.agent, login.folder, login.name),
      ('claude', assistantHome, 'calendar'),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the page opened on the home stays there: the folders' menu "
      'never offers it', (tester) async {
    viewport(tester, const Size(1700, 900));
    final d = await assistantWithMcp().connect(tester);
    d.showMcp(assistantHome, agent: 'claude');
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(tester.widget<McpView>(find.byType(McpView)).folder, assistantHome);
    expect(find.text(homeLine), findsOne);
    final picks = folderEntries(d, onPick: (_) {});
    expect(picks.map((e) => e.label), isNot(contains('home')));
    await closeView(tester, d);
  }, variant: onMac);
}
