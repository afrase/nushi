import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's place at 720 wide (ADR 0168), the sidebar shown: its
// tabs a menu field ("Today ▾"), Find its icon, and Today's column gone.

Future<Daemon> _open(WidgetTester tester, {required bool sidebar}) async {
  sidebarHidden.value = !sidebar;
  viewport(tester, const Size(720, 900));
  final d = await withAssistant(
    FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
  ).connect(tester);
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the tabs a menu, Find an icon, no column', (tester) async {
    final d = await _open(tester, sidebar: true);
    expect(find.byType(PlainTabs<AssistantPage>), findsNothing);
    expect(find.byType(MenuField), findsWidgets);
    expect(find.text('Schedules'), findsNothing);
    expect(find.text('Find'), findsNothing);
    expect(find.byType(TodayColumn), findsNothing);
    expect(find.byType(ChatView), findsOne);
    // The field's menu goes to Schedules, and says it then.
    final field = find.text('Today');
    final at = tester.getRect(field);
    await tester.tap(field);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Schedules').last);
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.schedules));
    // The page's own title says it too; the field is in the header.
    final shown = find.descendant(
      of: find.byType(AssistantHeader),
      matching: find.text('Schedules'),
    );
    expect(tester.getRect(shown).topLeft, at.topLeft);
    // Find's icon opens the find bar, on Today.
    await tester.tap(find.byIcon(Icons.search));
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.today));
    expect(find.byType(FindBar), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with the sidebar hidden the tabs stay a menu: past the '
      "traffic lights, Memory's tab would run under the pill", (tester) async {
    final d = await _open(tester, sidebar: false);
    expect(find.byType(PlainTabs<AssistantPage>), findsNothing);
    expect(find.text('Find'), findsNothing);
    // The column still waits for 864 (380 and 484 beside it).
    expect(find.byType(TodayColumn), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
