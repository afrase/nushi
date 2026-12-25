import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/assistant/assistant_agent_sheet.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings_file.dart' show settingsAllApi;
import 'package:nushi/theme/theme.dart';

import 'assistant/u1_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

// Settings › Assistant's agent switch (spec 5.6): Change… and its sheet,
// each refusal in its words, the notes per agent kind, and turning on
// again on another agent.

const ValueKey<String> _change = ValueKey('assistant-agent-change');
const ValueKey<String> _switch = ValueKey('assistant-switch');
const ValueKey<String> _menu = ValueKey('assistant-switch-agent');
const _title = "Switch the assistant's agent";
const _noConnection =
    'No model provider yet. Add one in Settings › Model providers';

/// Deshi among [fake]'s agents, without a connection.
Agent _notReady(FakeDaemon fake) =>
    fake.agents.firstWhere((a) => a.name == 'deshi')
      ..ready = false
      ..problem = _noConnection;

/// The assistant on Claude, with no schedule's run going.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]))
      ..noRuns();

/// Settings on Assistant over the whole app.
Future<Daemon> _settings(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1000),
  bool bundled = false,
}) async {
  viewport(tester, size);
  final d = await fake.connect(tester);
  // A daemon of beta 1 updates once the chats are idle: the app bundles
  // a newer one.
  d
    ..bundled = bundled ? '7-2000' : null
    ..select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  d.openSettings(section: SettingsSection.assistant);
  await tester.pumpAndSettle();
  return d;
}

/// [fake] as a daemon below `settingsAllApi`, which refuses a switch the
/// chat can't take now.
FakeDaemon _older(FakeDaemon fake) => fake..api = settingsAllApi - 1;

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.byKey(_change));
  await tester.pumpAndSettle();
}

Future<void> _pick(WidgetTester tester, String title) async {
  await tester.tap(find.byKey(_menu));
  await tester.pumpAndSettle();
  // The one it runs on now reads "<title>   Now".
  await tester.tap(find.textContaining(title, findRichText: true).last);
  await tester.pumpAndSettle();
}

/// The agent Settings › Assistant's Agent row shows.
Finder _rowSays(String title) => find.descendant(
  of: find.byKey(const ValueKey('assistant-agent-text')),
  matching: find.text(title),
);

void main() {
  setUpAll(loadFonts);

  testWidgets('Change… opens the sheet on the agent it runs on, which it '
      "doesn't switch to", (tester) async {
    final d = await _settings(tester, _fake());
    expect(_rowSays('Claude'), findsOneWidget);
    await _open(tester);
    expect(find.text(_title), findsOneWidget);
    expect(
      find.descendant(of: find.byKey(_menu), matching: find.text('Claude')),
      findsOneWidget,
    );
    final sw = tester.widget<Button>(find.byKey(_switch));
    expect(sw.onPressed, isNull);
    expect(sw.tooltip, 'It runs on Claude now. Pick another.');
    // The menu offers every installed agent, the one now marked.
    await tester.tap(find.byKey(_menu));
    await tester.pumpAndSettle();
    expect(find.textContaining('Now', findRichText: true), findsOneWidget);
    expect(find.text('Codex'), findsOneWidget);
    await tester.tapAt(Offset.zero);
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the lines for the agent picked; Switch's spinner on itself, "
      'then the sheet closes and the row says the new agent', (tester) async {
    final fake = _fake();
    final d = await _settings(tester, fake);
    await _open(tester);
    await _pick(tester, 'Codex');
    const mcp =
        "Codex's MCP servers apply. Mail and calendar work only if Codex has "
        'them.';
    for (final line in [
      "Codex's last mode applies. Change it in the assistant's chat.",
      mcp,
      switchCarriesOn,
    ]) {
      expect(find.text(line), findsOneWidget);
    }
    final held = fake.holdSwitch();
    final before = tester.getRect(find.byKey(_switch));
    await tester.tap(find.byKey(_switch));
    await tester.pump();
    // Its label kept while it runs (spec 10.9).
    expect(shownLabel(tester, find.byKey(_switch)), 'Switch');
    expect(find.text(_title), findsOneWidget);
    expect(tester.getRect(find.byKey(_switch)), before);
    held.complete();
    await tester.pumpAndSettle();
    expect(find.text(_title), findsNothing);
    final asked = fake.beta2Calls.whereType<SetAssistantAgentRequest>();
    expect(asked.single.agent, 'codex');
    expect(d.assistant.value!.agent, 'codex');
    expect(_rowSays('Codex'), findsOneWidget);
    expect(d.settingsOpen?.section, SettingsSection.assistant);
    await closeView(tester, d);
  }, variant: onMac);

  // A daemon below settingsAllApi refuses a switch the chat can't take
  // now: the sheet says why before it asks. A newer one waits for it.
  group('each refusal in its words, with nothing asked', () {
    final cases = <String, void Function(FakeDaemon, ChatState)>{
      switchBusy: (_, c) => c.busy = true,
      switchSideChat: (_, c) => c.side.value = ChatState('side', assistantHome),
      switchQueued: (_, c) => c.queue = [QueuedMessage(text: 'And the shed')],
      switchQuestion: (_, c) => c
        ..busy = true
        ..waiting = true,
    };
    for (final MapEntry(key: words, value: set) in cases.entries) {
      testWidgets(words, (tester) async {
        final fake = _older(_fake());
        final d = await _settings(tester, fake, bundled: true);
        set(fake, d.assistantChat!);
        await _open(tester);
        await _pick(tester, 'Codex');
        await tester.tap(find.byKey(_switch));
        await tester.pumpAndSettle();
        expect(find.text(words), findsOneWidget);
        expect(find.text(_title), findsOneWidget);
        expect(fake.beta2Calls, isEmpty);
        // Picking again clears it.
        await _pick(tester, 'Claude');
        expect(find.text(words), findsNothing);
        await closeView(tester, d);
      }, variant: onMac);
    }
  });

  testWidgets('from settingsAllApi a switch while the chat works is asked '
      'for, and the Agent row says it waits', (tester) async {
    final fake = _fake();
    fake.on((input) {
      if (input is! SetAssistantAgentRequest) return null;
      fake.beta2Calls.add(input);
      fake.assistant = fake.assistant.deepCopy()..agentNext = input.agent;
      return SetAssistantAgentResponse(assistant: fake.assistant);
    });
    final d = await _settings(tester, fake);
    d.assistantChat!.busy = true;
    await _open(tester);
    await _pick(tester, 'Codex');
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsNothing);
    expect(fake.beta2Calls, [SetAssistantAgentRequest(agent: 'codex')]);
    expect(_rowSays('Claude'), findsOneWidget);
    expect(find.text('Switches to Codex once it is free.'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a switch that waits: the sheet opens on it, marked Next; '
      'Switch on the agent it runs on drops it', (tester) async {
    final fake = _fake();
    fake.assistant = fake.assistant.deepCopy()..agentNext = 'codex';
    final d = await _settings(tester, fake);
    expect(find.text('Switches to Codex once it is free.'), findsOneWidget);
    await _open(tester);
    expect(
      find.descendant(of: find.byKey(_menu), matching: find.text('Codex')),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: find.byType(Dialog),
        matching: find.text('Switches to Codex once it is free.'),
      ),
      findsOneWidget,
    );
    var sw = tester.widget<Button>(find.byKey(_switch));
    expect(sw.onPressed, isNull);
    expect(sw.tooltip, 'A switch to Codex waits already. Pick another.');
    await tester.tap(find.byKey(_menu));
    await tester.pumpAndSettle();
    expect(find.textContaining('Next', findRichText: true), findsOneWidget);
    expect(find.textContaining('Now', findRichText: true), findsOneWidget);
    await tester.tap(find.textContaining('Claude', findRichText: true).last);
    await tester.pumpAndSettle();
    expect(
      find.text('Switch keeps it on Claude and drops the switch to Codex.'),
      findsOneWidget,
    );
    expect(find.text(switchCarriesOn), findsNothing);
    sw = tester.widget<Button>(find.byKey(_switch));
    expect(sw.onPressed, isNotNull);
    expect(shownLabel(tester, find.byKey(_switch)), 'Switch');
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsNothing);
    expect(fake.beta2Calls, [SetAssistantAgentRequest(agent: 'claude')]);
    expect(_rowSays('Claude'), findsOneWidget);
    expect(find.text('Its chat and every scheduled run use it.'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a switch waiting on an open side chat says so on the Agent '
      'row', (tester) async {
    final fake = _fake();
    fake.assistant = fake.assistant.deepCopy()
      ..agentNext = 'codex'
      ..agentNextSideChat = true;
    final d = await _settings(tester, fake);
    expect(_rowSays('Claude'), findsOneWidget);
    expect(
      find.text('Switches to Codex once its side chat is closed.'),
      findsOneWidget,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a switch settings.json asked for that failed says why on the '
      'Agent row', (tester) async {
    final fake = _fake();
    fake.assistant = fake.assistant.deepCopy()
      ..agentProblem = "the agent's session didn't open";
    final d = await _settings(tester, fake);
    expect(_rowSays('Claude'), findsOneWidget);
    expect(
      find.text(
        "Didn't switch from settings.json: the agent's session "
        "didn't open",
      ),
      findsOneWidget,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a scheduled run going, or the dream, refuses', (tester) async {
    final fake = _older(
      withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')])),
    );
    final d = await _settings(tester, fake, bundled: true);
    await _open(tester);
    await _pick(tester, 'Codex');
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(find.text(switchQueued), findsOneWidget);
    fake.dreamGoing();
    await d.fetchSchedules();
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(find.text(switchDream), findsOneWidget);
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a permission waiting is the turn's", (tester) async {
    final d = await _settings(tester, _fake());
    final chat = d.assistantChat!
      ..busy = true
      ..waiting = true;
    expect(switchRefusal(d), switchQuestion);
    chat.items.add(
      Item(
        id: 'a-p1',
        kind: ItemKind.ITEM_KIND_PERMISSION,
        title: 'Write TODO.md',
        status: 'pending',
      ),
    );
    expect(switchRefusal(d), switchBusy);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a refusal the app didn't see coming: the daemon's words", (
    tester,
  ) async {
    final fake = _fake()
      ..refuseSwitch(
        'a message is waiting to go to the assistant; send or remove it, '
        'then switch its agent',
      );
    final d = await _settings(tester, fake);
    await _open(tester);
    await _pick(tester, 'Codex');
    await tester.tap(find.byKey(_switch));
    await tester.pumpAndSettle();
    expect(
      find.text(
        'A message is waiting to go to the assistant; send or remove it, '
        'then switch its agent.',
      ),
      findsOneWidget,
    );
    expect(find.text(_title), findsOneWidget);
    expect(d.assistant.value!.agent, 'claude');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("each kind's note: Freehand's with Copy path, oh-my-pi's, "
      "none for Claude; an MCP agent's page from the sheet", (tester) async {
    final fake = _fake()..readsMcpOf({'claude', 'freehand'});
    final d = await _settings(tester, fake);
    await _open(tester);
    const copy = ValueKey('assistant-copy-home');
    const mcp = ValueKey('assistant-switch-mcp-link');
    expect(find.byKey(copy), findsNothing);
    expect(find.textContaining('session list'), findsNothing);
    await _pick(tester, 'Freehand');
    expect(find.textContaining('Run freehand once in a terminal'), findsOne);
    expect(find.byKey(copy), findsOneWidget);
    await _pick(tester, 'oh-my-pi');
    expect(
      find.text(
        "Each consolidation leaves one session in oh-my-pi's session list.",
      ),
      findsOneWidget,
    );
    expect(find.byKey(copy), findsNothing);
    // oh-my-pi's servers are in its own config: no page.
    expect(find.byKey(mcp), findsNothing);
    await _pick(tester, 'Freehand');
    await tester.tap(find.byKey(mcp));
    await tester.pumpAndSettle();
    expect(find.text(_title), findsNothing);
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, assistantHome);
    expect(fake.beta2Calls, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("Deshi with servers of yours: their line and page, no mode's", (
    tester,
  ) async {
    final d = await _settings(tester, _fake()..readsMcpOf({'claude', 'deshi'}));
    await _open(tester);
    await _pick(tester, 'Deshi');
    expect(find.textContaining('last mode applies'), findsNothing);
    expect(
      find.text(
        "Deshi's MCP servers apply. Mail and calendar work only if Deshi has "
        'them.',
      ),
      findsOneWidget,
    );
    expect(find.textContaining("can't use your MCP servers"), findsNothing);
    await tester.tap(find.byKey(const ValueKey('assistant-switch-mcp-link')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.mcp);
    expect(d.mcpFolder, assistantHome);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Deshi from a daemon that reads none of its servers: what it '
      "lacks in place of its mode and servers, and why it can't start", (
    tester,
  ) async {
    final fake = _fake();
    final deshi = _notReady(fake);
    final d = await _settings(tester, fake);
    await _open(tester);
    await tester.tap(find.byKey(_menu));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Deshi   Not ready', findRichText: true),
      findsOneWidget,
    );
    await tester.tap(find.textContaining('Deshi', findRichText: true).last);
    await tester.pumpAndSettle();
    expect(find.text(_noConnection), findsOneWidget);
    expect(find.text(assistantAgentNote('deshi')!), findsOneWidget);
    expect(find.textContaining('last mode applies'), findsNothing);
    expect(find.textContaining('MCP servers apply'), findsNothing);
    expect(find.text(switchCarriesOn), findsOneWidget);
    deshi
      ..ready = true
      ..problem = '';
    await listAgents(d.client);
    await tester.pumpAndSettle();
    expect(find.text(_noConnection), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon of beta 1: Change… off, saying why', (tester) async {
    final d = await _settings(tester, _fake()..beforeBeta2(), bundled: true);
    final change = tester.widget<Button>(find.byKey(_change));
    expect(change.onPressed, isNull);
    expect(change.tooltip, assistantBeta2Why);
    expect(find.text(assistantBeta2Why), findsOneWidget);
    expect(_rowSays('Claude'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('turning on again on another agent switches as it turns on', (
    tester,
  ) async {
    final fake = _fake()
      ..assistantOn(agent: 'codex')
      ..assistantOff();
    final d = await _settings(tester, fake);
    await tester.tap(find.byKey(const ValueKey('assistant-turn-on-open')));
    await tester.pumpAndSettle();
    const agent = ValueKey('assistant-agent');
    expect(
      find.descendant(of: find.byKey(agent), matching: find.text('Codex')),
      findsOneWidget,
    );
    expect(
      find.text('Your memory, list, schedules and chat are kept.'),
      findsOneWidget,
    );
    await tester.tap(find.byKey(agent));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Freehand').last);
    await tester.pumpAndSettle();
    // Freehand's note, with its home's path to copy.
    expect(find.byKey(const ValueKey('assistant-copy-home')), findsOneWidget);
    expect(
      find.text('Your memory, list, schedules and chat are kept.'),
      findsOneWidget,
    );
    await tester.tap(find.byKey(const ValueKey('assistant-turn-on')));
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.agent, 'freehand');
    expect(d.assistant.value!.agent, 'freehand');
    expect(d.place, const AssistantPlace(AssistantPage.today));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('turning on again, a refused switch shows beside Turn on', (
    tester,
  ) async {
    final fake = _fake()
      ..assistantOn(agent: 'codex')
      ..assistantOff()
      ..on(
        (input) => input is SetAssistantRequest
            ? Future<Object?>.error(
                Exception(
                  'the consolidation is running; switch the agent once '
                  "it's done",
                ),
              )
            : null,
      );
    final d = await _settings(tester, fake);
    await tester.tap(find.byKey(const ValueKey('assistant-turn-on-open')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('assistant-turn-on')));
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('assistant-problem')), findsOneWidget);
    expect(find.text('Turn on the assistant'), findsOneWidget);
    expect(d.assistant.value!.on, isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  // In both themes: the sheet on Freehand.
  for (final (tokens, name) in [
    (Tokens.dark, 'dark'),
    (Tokens.light, 'light'),
  ]) {
    testWidgets('($name)', (tester) async {
      // A refusal, as a daemon below settingsAllApi has the sheet say.
      final fake = _older(_fake())..readsMcpOf({'claude', 'freehand'});
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.assistant,
        tokens: tokens,
        size: const Size(1000, 640),
      );
      await tester.tap(find.byKey(_change));
      await tester.pumpAndSettle();
      await _pick(tester, 'Freehand');
      d.assistantChat!.busy = true;
      await tester.tap(find.byKey(_switch));
      await tester.pumpAndSettle();
      await checkView(
        tester,
        find.byType(Dialog),
        'assistant_agent_switch_$name',
      );
      await tester.pumpWidget(const SizedBox());
      d.dispose();
    }, variant: onMac);
  }

  // The sheet over the whole window, wide and narrow, on Codex, and the
  // Agent row with a switch to Freehand waiting for a side chat.
  for (final (size, sizeName) in [
    (const Size(1700, 1000), '1700'),
    (const Size(720, 900), '720'),
  ]) {
    for (final brightness in Brightness.values) {
      final theme = brightness.name;
      renderTest('renders $sizeName $theme', (tester) async {
        final fake = withAssistant(settingsFake())
          ..noRuns()
          ..readsMcpOf({'claude', 'freehand'});
        _notReady(fake);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: brightness,
        );
        final app = find.byType(NushiApp);
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_settings_agent_${sizeName}_$theme',
        );
        await _open(tester);
        await _pick(tester, 'Codex');
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_switch_${sizeName}_$theme');
        await _pick(tester, 'Deshi');
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_switch_deshi_${sizeName}_$theme');
        await _pick(tester, 'Freehand');
        // A side chat open: the switch waits for it to close.
        fake.on((input) {
          if (input is! SetAssistantAgentRequest) return null;
          fake.assistant = fake.assistant.deepCopy()
            ..agentNext = input.agent
            ..agentNextSideChat = true;
          return SetAssistantAgentResponse(assistant: fake.assistant);
        });
        d.assistantChat!.side.value = ChatState('side', assistantHome);
        await tester.tap(find.byKey(_switch));
        await tester.pumpAndSettle();
        expect(
          find.text('Switches to Freehand once its side chat is closed.'),
          findsOne,
        );
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_settings_agent_waits_${sizeName}_$theme',
        );
        // The sheet again: on the waiting switch, then dropping it.
        await _open(tester);
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_switch_waits_${sizeName}_$theme');
        await _pick(tester, 'Claude');
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_switch_drop_${sizeName}_$theme');
        await tester.tap(find.text('Cancel'));
        await tester.pumpAndSettle();
        d.assistantChat!.side.value = null;
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
