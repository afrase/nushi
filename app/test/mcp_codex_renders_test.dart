import 'package:flutter/gestures.dart' show PointerDeviceKind;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_codex_fixtures.dart';

// Codex's MCP page and its sheets at full size, to look at (`make renders
// TEST=test/mcp_codex_renders_test.dart`); its tests are
// mcp_codex_test.dart.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final tokens in [Tokens.dark, Tokens.light]) {
    for (final width in [1700.0, 720.0]) {
      final at = '${width.toInt()}_${tokens.brightness.name}';
      renderTest('Codex’s page beside Claude’s, $at', (tester) async {
        final (_, d) = await codexPage(
          tester,
          claude: true,
          size: Size(width, 1560),
          tokens: tokens,
        );
        viewport(tester, Size(width, 1560));
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_codex_page_$at');
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s project servers, folder not trusted, $at', (
        tester,
      ) async {
        final (_, d) = await codexPage(
          tester,
          size: Size(width, 1100),
          tokens: tokens,
          trusted: false,
        );
        viewport(tester, Size(width, 1100));
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_codex_project_untrusted_$at',
        );
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s project server’s menu, $at', (tester) async {
        final (_, d) = await codexPage(
          tester,
          size: Size(width, 1100),
          tokens: tokens,
          trusted: false,
        );
        viewport(tester, Size(width, 1100));
        await tester.pumpAndSettle();
        await tester.tap(
          find.descendant(
            of: find.byWidgetPredicate(
              (w) =>
                  w is McpActions &&
                  w.server.scope == 'project' &&
                  w.server.name == 'seed-plot',
            ),
            matching: find.byTooltip('More'),
          ),
        );
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_codex_menu_$at');
        // Its tooltip, as a hover shows it.
        final gesture = await tester.createGesture(
          kind: PointerDeviceKind.mouse,
        );
        addTearDown(gesture.removePointer);
        await gesture.moveTo(tester.getCenter(find.text('Log in').last));
        await tester.pumpAndSettle(const Duration(seconds: 2));
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_codex_menu_tip_$at',
        );
        await gesture.moveTo(Offset.zero);
        await tester.pumpAndSettle();
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s add form, stdio, $at', (tester) async {
        final (_, d) = await codexDaemon(tester);
        viewport(tester, Size(width, 900));
        await openCodexForm(tester, d, tokens: tokens);
        await _fill(tester, 'oven-timer', 'oven-timer-mcp');
        await render(tester, find.byType(MaterialApp), 'mcp_codex_add_$at');
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s add form, the project’s scope, $at', (tester) async {
        final (_, d) = await codexDaemon(tester);
        viewport(tester, Size(width, 900));
        await openCodexForm(tester, d, tokens: tokens);
        await tester.tap(_inForm(find.text('Project')));
        await tester.pumpAndSettle();
        await _fill(tester, 'oven-timer', 'oven-timer-mcp');
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_codex_add_project_$at',
        );
        await tester.tap(_inForm(find.text('HTTP')));
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_codex_add_project_http_$at',
        );
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s add form, HTTP, $at', (tester) async {
        final (_, d) = await codexDaemon(tester);
        viewport(tester, Size(width, 900));
        await openCodexForm(tester, d, tokens: tokens);
        await tester.tap(_inForm(find.text('HTTP')));
        await tester.pumpAndSettle();
        await _fill(tester, 'seed-catalog', 'https://seeds.example.com/mcp');
        await render(tester, find.byType(MaterialApp), 'mcp_codex_http_$at');
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s add refused, $at', (tester) async {
        final (_, d) = await codexDaemon(tester, addError: codexNushiRefused);
        viewport(tester, Size(width, 900));
        await openCodexForm(tester, d, tokens: tokens);
        await _fill(tester, 'nushi', 'tools-mcp');
        await tester.tap(find.text('Add').last);
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_codex_refused_$at');
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('Codex’s edit form, a masked secret, $at', (tester) async {
        final (_, d) = await codexDaemon(tester);
        viewport(tester, Size(width, 900));
        await openCodexForm(
          tester,
          d,
          tokens: tokens,
          server: codexServers().first,
        );
        FocusManager.instance.primaryFocus?.unfocus();
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_codex_edit_$at');
        await tester.tap(find.text('Edit as JSON'));
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_codex_json_$at');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

Finder _inForm(Finder f) =>
    find.descendant(of: find.byType(Dialog), matching: f);

/// Types [name] and [target] (a command or a URL) into the open form,
/// then leaves the fields.
Future<void> _fill(WidgetTester tester, String name, String target) async {
  await tester.enterText(_inForm(find.byType(TextField)).at(0), name);
  await tester.enterText(_inForm(find.byType(TextField)).at(1), target);
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
}
