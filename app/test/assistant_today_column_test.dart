import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Today's column in beta 2: its cards in their order, a card with
// nothing to show (Offers while they're on) left out rather than drawn
// empty; To do today first (beta 4), Notes, then MCP servers last. No
// card of the dream's: its runs show on Memory.

void main() {
  setUpAll(loadFonts);

  testWidgets('the column leaves out the cards that show nothing', (
    tester,
  ) async {
    viewport(tester, const Size(1700, 900));
    final d = await withAssistant(
      FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
    ).connect(tester);
    d
      ..select('c')
      ..go(const AssistantPlace(AssistantPage.today));
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    final column = find.byType(TodayColumn);
    expect(tester.widget<TodayColumn>(column).chat, d.assistantChat);
    final cards = tester
        .widget<PanelWidgets>(
          find.descendant(of: column, matching: find.byType(PanelWidgets)),
        )
        .widgets;
    expect(cards.map((c) => c.title), [
      'To do today',
      'Coming up',
      'Notes',
      'MCP servers',
    ]);
    await closeView(tester, d);
  }, variant: onMac);
}
