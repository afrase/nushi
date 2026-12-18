import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'mcp_ante_project_fixtures.dart';

// Ante's MCP page with a project's servers at full size, to look at
// (`make renders TEST=test/mcp_ante_project_renders_test.dart`); its
// tests are mcp_ante_project_test.dart.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final tokens in [Tokens.dark, Tokens.light]) {
    for (final width in [1700.0, 720.0]) {
      final at = '${width.toInt()}_${tokens.brightness.name}';
      renderTest('Ante’s project servers, $at', (tester) async {
        final (_, d) = await antePage(
          tester,
          size: Size(width, 900),
          tokens: tokens,
        );
        viewport(tester, Size(width, 900));
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_ante_project_$at');
        await closeView(tester, d);
      });
      renderTest('Ante’s edit form for a .mcp.json server, $at', (
        tester,
      ) async {
        final (_, d) = await anteProjectDaemon(tester);
        viewport(tester, Size(width, 900));
        await openAnteForm(
          tester,
          d,
          server: anteProjectServers()[3],
          tokens: tokens,
        );
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_ante_edit_claude_file_$at',
        );
        await closeView(tester, d);
      });
    }
  }
}
