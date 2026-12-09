import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

// The MCP page with PiG removed, its config left behind, at full size, to
// look at (`make renders TEST=test/mcp_gone_renders_test.dart`); its tests
// are mcp_gone_test.dart.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final tokens in [Tokens.dark, Tokens.light]) {
    for (final width in [1700.0, 720.0]) {
      final at = '${width.toInt()}_${tokens.brightness.name}';
      renderTest('PiG removed, $at', (tester) async {
        final fake = goneDaemon();
        uninstall(fake, 'pig');
        final d = await fake.connect(tester);
        await goneMcpPage(
          tester,
          d,
          size: Size(width, 1200),
          tokens: tokens,
        );
        viewport(tester, Size(width, 1200));
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_pig_gone_$at');
        await closeView(tester, d);
      });
    }
  }
}
