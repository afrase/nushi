import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_ante_project_fixtures.dart';

// Ante's project servers on Settings › MCP servers (Ante 0.4.1): the
// nearest .ante/settings.json's and .mcp.json's, added, edited and
// removed here, with no switch; sign-in held, saying why. Yours-only, as
// an older daemon says Ante, is mcp_ante_test.dart's; the renders are
// mcp_ante_project_renders_test.dart.

Finder _inForm(Finder f) =>
    find.descendant(of: find.byType(Dialog), matching: f);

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

void main() {
  setUpAll(loadFonts);

  test('Ante’s shape is yours and a project’s, with no switch', () {
    final ante = readyAgents().firstWhere((a) => a.name == 'ante');
    expect(ante.mcpShape.scopes, ['user', 'project']);
    expect(ante.mcpShape.offSwitch, isFalse);
    expect(ante.mcpShape.approval, isFalse);
  });

  testWidgets('the page has Ante’s User and Project groups, the project’s '
      'changed here, sign-in held saying why', (tester) async {
    final (fake, d) = await antePage(tester);
    expect(find.text(McpView.userOnlyAbout('Ante')), findsNothing);
    expect(
      find.text(
        'The nearest .ante/settings.json and .mcp.json, shared with everyone '
        'on the repository. Claude reads .mcp.json too.',
      ),
      findsOne,
    );
    expect(find.byType(Toggle), findsNothing);
    expect(find.text('Not used: the Project one has the same name'), findsOne);
    final menu = _menu(tester, 'seed-catalog', 'project');
    expect(menu.map((e) => e.label), ['Edit…', 'Remove…', 'Log in', 'Log out']);
    const held =
        'Ante signs in to a project’s server only when run in its folder, '
        'which Nushi doesn’t do: run ante there in a terminal.';
    for (final e in menu.skip(2)) {
      expect(e.onPick, isNull, reason: e.label);
      expect(e.tooltip, held, reason: e.label);
    }
    expect(_menu(tester, 'seed-catalog', 'user').last.label, 'Log out');
    await tester.tap(
      find.descendant(
        of: find.byWidgetPredicate(
          (w) => w is McpActions && w.server.name == 'flour-scale',
        ),
        matching: find.byTooltip('More'),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Remove…'));
    await tester.pumpAndSettle();
    expect(
      find.text(
        'It goes from ${tildePath(anteClaudeFile)}, shared with everyone on '
        'the project. Claude reads this file too.',
      ),
      findsOne,
    );
    await tester.tap(find.text('Remove').last);
    await tester.pumpAndSettle();
    final rm = fake.calls.whereType<RemoveMcpServerRequest>().single;
    expect((rm.agent, rm.scope, rm.name), ('ante', 'project', 'flour-scale'));
    await closeView(tester, d);
  });

  testWidgets('a name in both of the project’s files: the unused row’s '
      'Edit… and Remove… are off, saying where, the used one’s work', (
    tester,
  ) async {
    final (_, d) = await antePage(
      tester,
      more: [
        McpServer(
          name: 'seed-catalog',
          scope: 'project',
          source: anteClaudeFile,
          configJson: '{"type":"http","url":"https://seeds.example.com/v1"}',
          shadowed: true,
        ),
      ],
    );
    List<MenuEntry> menu({required bool shadowed}) => tester
        .widget<Menu>(
          find.descendant(
            of: find.byWidgetPredicate(
              (w) =>
                  w is McpActions &&
                  w.server.name == 'seed-catalog' &&
                  w.server.scope == 'project' &&
                  w.server.shadowed == shadowed,
            ),
            matching: find.byType(Menu),
          ),
        )
        .entries;
    for (final e in menu(shadowed: true).take(2)) {
      expect(e.onPick, isNull, reason: e.label);
      expect(
        e.tooltip,
        'Change it in ${tildePath(anteClaudeFile)}: from here, seed-catalog '
        'is changed in ${tildePath(anteProjectFile)}, the one in use.',
      );
    }
    for (final e in menu(shadowed: false).take(2)) {
      expect(e.onPick, isNotNull, reason: e.label);
    }
    // Yours, replaced by the project's, is a file of its own: changed here.
    expect(_menu(tester, 'seed-catalog', 'user').first.onPick, isNotNull);
    await closeView(tester, d);
  });

  for (final (which, server, words) in [
    (
      'a .mcp.json as Claude’s too',
      anteProjectServers()[3],
      'In ${tildePath(anteClaudeFile)}, shared with everyone on it. '
          'Claude reads this file too.',
    ),
    (
      'its .ante/settings.json',
      anteProjectServers()[2],
      'In ${tildePath(anteProjectFile)}, shared with everyone on it.',
    ),
  ]) {
    testWidgets('editing a project’s server names its own file, $which', (
      tester,
    ) async {
      final (fake, d) = await anteProjectDaemon(tester);
      viewport(tester, const Size(1000, 900), ratio: 3);
      await openAnteForm(tester, d, server: server);
      expect(_inForm(find.text(words)), findsOne);
      await tester.tap(find.text('Save'));
      await tester.pumpAndSettle();
      final edit = fake.calls.whereType<EditMcpServerRequest>().single;
      expect((edit.scope, edit.name), ('project', server.name));
      await closeView(tester, d);
    });
  }

  testWidgets('the add form offers Ante’s project, in the nearest '
      '.ante/settings.json, tokens kept out', (tester) async {
    final (fake, d) = await anteProjectDaemon(tester);
    viewport(tester, const Size(1000, 900), ratio: 3);
    await openAnteForm(tester, d);
    await tester.tap(_inForm(find.text('Project')));
    await tester.pumpAndSettle();
    expect(
      _inForm(
        find.text(
          'In the nearest .ante/settings.json, shared with everyone on it.',
        ),
      ),
      findsOne,
    );
    expect(
      _inForm(
        find.text('This file is usually committed: keep tokens out of it.'),
      ),
      findsOne,
    );
    await tester.enterText(_inForm(find.byType(TextField)).at(0), 'hose');
    await tester.enterText(_inForm(find.byType(TextField)).at(1), 'hose-mcp');
    await tester.tap(find.text('Add').last);
    await tester.pumpAndSettle();
    final add = fake.calls.whereType<AddMcpServerRequest>().single;
    expect(
      (add.agent, add.folder, add.scope, add.name),
      ('ante', anteFolder, 'project', 'hose'),
    );
    await closeView(tester, d);
  });
}
