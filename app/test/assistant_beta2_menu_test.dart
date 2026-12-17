import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/assistant_menu.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's ⋯ in beta 2: Offers as a checked row with its toast,
// and MCP servers… on the home and the assistant's agent, in the order
// Offers, Open home in Files, MCP servers…, Agent, Turn off.

/// Nushi reads Claude's MCP servers, not OpenCode's.
FakeDaemon _fake({String agent = 'claude'}) => withAssistant(
  FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
  agent: agent,
)..readsMcpOf({'claude'});

Future<Daemon> _open(
  WidgetTester tester, {
  FakeDaemon? fake,
  Size size = const Size(1700, 900),
  Brightness? brightness,
  String? bundled,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  if (bundled != null) d.bundled = bundled;
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// The menu's rows as the header builds them now.
List<MenuEntry> _menu(WidgetTester tester, Daemon d) => assistantMenu(
  tester.element(find.byType(AssistantHeader)),
  d,
  d.assistantChat!,
);

MenuEntry _row(WidgetTester tester, Daemon d, String label) =>
    _menu(tester, d).firstWhere((e) => e.label == label);

Future<void> _pick(WidgetTester tester, String label) async {
  await tester.tap(find.byTooltip('Assistant menu'));
  await tester.pumpAndSettle();
  // The menu's row: Today's Offers card, while options.json doesn't
  // read, says Offers too.
  await tester.tap(
    find.descendant(
      of: find.byType(AssistantHeader),
      matching: find.text(label),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('its rows in their order', (tester) async {
    final d = await _open(tester);
    expect(_menu(tester, d).map((e) => e.label), [
      'Offers',
      'Open home in Files',
      'MCP servers…',
      'Agent: Claude',
      '',
      'Turn off assistant…',
    ]);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Offers: checked while on; a pick flips it with its toast', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    expect(_row(tester, d, 'Offers').checked, isTrue);
    await _pick(tester, 'Offers');
    expect(fake.beta2Calls.single, SetAssistantOffersRequest(on: false));
    expect(find.text(offersOffToast), findsOne);
    expect(d.assistant.value!.offersOff, isTrue);
    expect(_row(tester, d, 'Offers').checked, isFalse);
    // The menu's row keeps its words and its place.
    expect(_menu(tester, d).first.label, 'Offers');
    await tester.pump(const Duration(seconds: 5));
    await _pick(tester, 'Offers');
    expect(fake.beta2Calls.last, SetAssistantOffersRequest(on: true));
    expect(find.text(offersOnToast), findsOne);
    expect(_row(tester, d, 'Offers').checked, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an offers change from elsewhere shows in the open menu', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    Future<void> open() async {
      await tester.tap(find.byTooltip('Assistant menu'));
      await tester.pumpAndSettle();
    }

    await open();
    expect(find.byIcon(Icons.check), findsOne);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    fake
      ..assistant.offersOff = true
      ..sendAssistant();
    await tester.pumpAndSettle();
    await open();
    // The menu's row (Today's card says Offers too, as they're off).
    expect(
      find.descendant(
        of: find.byType(AssistantHeader),
        matching: find.text('Offers'),
      ),
      findsOne,
    );
    expect(find.byIcon(Icons.check), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('MCP servers… opens on the home, the agent unfolded', (
    tester,
  ) async {
    mcpFolded.value = {'claude', 'pig'};
    final d = await _open(tester);
    await _pick(tester, 'MCP servers…');
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, assistantHome);
    expect(mcpFolded.value, {'pig'});
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('showMcp with no agent leaves the folds as they are', (
    tester,
  ) async {
    mcpFolded.value = {'claude'};
    final d = await _open(tester)
      ..showMcp('/Users/me/herbs');
    expect(d.mcpFolder, '/Users/me/herbs');
    expect(mcpFolded.value, {'claude'});
    d.showMcp('/Users/me/herbs', agent: 'claude');
    expect(mcpFolded.value, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on Codex: MCP servers… opens on the home and Codex', (
    tester,
  ) async {
    mcpFolded.value = {'codex'};
    final d = await _open(
      tester,
      fake: _fake(agent: 'codex')..readsMcpOf({'claude', 'codex'}),
    );
    final row = _row(tester, d, 'MCP servers…');
    expect(row.onPick, isNotNull);
    expect(row.tooltip, isEmpty);
    await _pick(tester, 'MCP servers…');
    expect(d.mcpFolder, assistantHome);
    expect(mcpFolded.value, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an agent whose servers Nushi reads not: MCP servers… says '
      'why', (tester) async {
    final d = await _open(tester, fake: _fake(agent: 'opencode'));
    final row = _row(tester, d, 'MCP servers…');
    expect(row.onPick, isNull);
    expect(row.tooltip, 'In OpenCode’s own config');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon at 170: Offers stays, off, saying why', (tester) async {
    final fake = _fake()..api = assistantBeta2Api - 1;
    final d = await _open(tester, fake: fake, bundled: '7-2000');
    final row = _row(tester, d, 'Offers');
    expect(row.onPick, isNull);
    expect(row.checked, isFalse);
    expect(row.tooltip, assistantBeta2Why);
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon at 170: MCP servers… stays, off, saying why', (
    tester,
  ) async {
    final fake = _fake()..api = assistantBeta2Api - 1;
    final d = await _open(tester, fake: fake, bundled: '7-2000');
    final row = _row(tester, d, 'MCP servers…');
    expect(row.onPick, isNull);
    expect(row.tooltip, assistantBeta2Why);
    await closeView(tester, d);
  }, variant: onMac);

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        renderTest('the menu, $w wide, ${b.name}', (tester) async {
          final fake = _fake();
          final d = await _open(
            tester,
            fake: fake,
            size: Size(width, 900),
            brightness: b,
          );
          await tester.tap(find.byTooltip('Assistant menu'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_menu_offers_on_${w}_${b.name}',
          );
          await tester.tap(find.text('Offers'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_menu_offers_toast_${w}_${b.name}',
          );
          await tester.pump(const Duration(seconds: 5));
          await tester.tap(find.byTooltip('Assistant menu'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_menu_offers_off_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}
