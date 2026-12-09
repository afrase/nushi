import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart' show chat, loadFonts;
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
        await goneMcpPage(tester, d, size: Size(width, 1200), tokens: tokens);
        viewport(tester, Size(width, 1200));
        await tester.pumpAndSettle();
        await render(tester, find.byType(MaterialApp), 'mcp_pig_gone_$at');
        await closeView(tester, d);
      });

      // Removed while the app ran: the page opens while the daemon finds
      // the agents again.
      renderTest('PiG removed, the agents being listed, $at', (tester) async {
        final fake = goneDaemon();
        final d = await fake.connect(tester);
        uninstall(fake, 'pig');
        final held = Completer<ListAgentsResponse>();
        fake.on((input) => input is ListAgentsRequest ? held.future : null);
        viewport(tester, Size(width, 1200));
        await tester.pumpWidget(
          themed(
            McpView(daemon: d, folder: '/Users/me/garden'),
            tokens: tokens,
            banner: false,
          ),
        );
        await tester.pump(const Duration(milliseconds: 300));
        await render(
          tester,
          find.byType(MaterialApp),
          'mcp_pig_gone_listing_$at',
        );
        held.complete(ListAgentsResponse(agents: fake.agents));
        await tester.pumpAndSettle();
        await closeView(tester, d);
      });
    }
  }

  // A PiG chat's ⋯ once PiG is removed: no MCP servers….
  for (final b in Brightness.values) {
    renderTest('a PiG chat ⋯, PiG removed, ${b.name}', (tester) async {
      showDetails.value = false;
      viewport(tester, const Size(1700, 900), brightness: b);
      final fake = goneDaemon();
      fake.chats.add(chat('c', 'pig', 'Tidy the notes'));
      uninstall(fake, 'pig');
      final d = await fake.connect(tester)
        ..select('c');
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Chat menu'));
      await tester.pumpAndSettle();
      await render(
        tester,
        find.byType(MaterialApp),
        'chat_menu_pig_gone_${b.name}',
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
