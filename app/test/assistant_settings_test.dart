import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_agent_sheet.dart';
import 'package:nushi/assistant/assistant_turn_on.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/files/files_open.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/conventions.dart' show linuxConventions;
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/history_section.dart' show assistantKept;
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_assistant.dart';
import 'package:nushi/theme/theme.dart';

import 'assistant_fixture.dart';
import 'fake_app_install.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

// Settings › Assistant (ADR 0168): the only part of the assistant there
// is before Turn on, the Turn on sheet, and Turn off's confirm.

/// Start at login as a test has it: [state], and the packaged daemon it
/// starts, so Settings offers it.
class _Login implements LoginItem {
  new(this.state) {
    fakeInstall.daemon = '/Applications/Nushi.app/nushid';
  }

  LoginItemState state;

  @override
  Future<LoginItemState?> status() async => state;

  @override
  Future<LoginItemState?> set({required bool on}) async =>
      state = on ? LoginItemState.on : LoginItemState.off;

  @override
  Future<LoginItemState?> openSettings() async => state;
}

/// Nushi's instructions as a render shows them: a few sections, invented
/// in their shape.
const _instructions = '''
# Assistant

You look after one person: their people, priorities, mail, calendar and
follow-ups. Prefer leaving code to the project chats.

## Remembering

Search chat/ and memory/ before saying you don't know something.
Keep MEMORY.md short; put detail in memory/<topic>.md.

## Scheduled turns

A turn that starts with <nushi-scheduled/> is a schedule's run. With
nothing worth saying, answer only <nushi-quiet/>.
''';

FakeDaemon _fake() => FakeDaemon([chat('c', 'claude', 'Prune the roses')]);

const ValueKey<String> _turnOnOpen = ValueKey('assistant-turn-on-open');
const ValueKey<String> _turnOn = ValueKey('assistant-turn-on');

/// Settings on Assistant over the whole app.
Future<Daemon> _settings(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1000),
  Brightness brightness = Brightness.dark,
  String? bundled,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d
    ..bundled = bundled
    ..select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  d.openSettings(section: SettingsSection.assistant);
  await tester.pumpAndSettle();
  return d;
}

Future<void> _openSheet(WidgetTester tester) async {
  await tester.tap(find.byKey(_turnOnOpen));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('off: the paragraph and Turn on…, and no mark in the nav', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _settings(tester, fake);
    expect(find.text(assistantAbout), findsOneWidget);
    final open = tester.widget<Button>(find.byKey(_turnOnOpen));
    expect(open.label, 'Turn on…');
    expect(open.onPressed, isNotNull);
    expect(
      find.byKey(const ValueKey('settings-nav-dot-assistant')),
      findsNothing,
    );
    // Nothing of it shows elsewhere while it's off.
    expect(fake.calls.whereType<ListSchedulesRequest>(), isEmpty);
    expect(fake.assistantSets, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('before the daemon said: the row as skeletons', (tester) async {
    final d = await _settings(tester, _fake());
    d.assistant.value = null;
    await tester.pump();
    expect(find.byType(Shimmer), findsOneWidget);
    expect(find.byKey(_turnOnOpen), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an older daemon: Turn on… muted, saying why, with Restart', (
    tester,
  ) async {
    // Its update waits for the chats to be idle (the app bundles a newer
    // one), so the app works meanwhile.
    final fake = _fake()
      ..api = assistantApi - 1
      ..answer = (input) =>
          input is RestartWhenIdleRequest ? RestartWhenIdleResponse() : null;
    final d = await _settings(tester, fake, bundled: '7-2000');
    expect(d.updatesWhenIdle, isTrue);
    final open = tester.widget<Button>(find.byKey(_turnOnOpen));
    expect(open.onPressed, isNull);
    expect(
      find.text("Restart Nushi's daemon to turn on the assistant."),
      findsOneWidget,
    );
    expect(open.tooltip, "Restart Nushi's daemon to turn on the assistant.");
    expect(
      find.text('Nushi will update its daemon when the chats are idle.'),
      findsWidgets,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the sheet the first time: Claude, About you, the note; '
      'Turn on opens the place on Today', (tester) async {
    final fake = _fake();
    final d = await _settings(tester, fake);
    await _openSheet(tester);
    expect(find.text('Turn on the assistant'), findsOneWidget);
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('assistant-agent')),
        matching: find.text('Claude'),
      ),
      findsOneWidget,
    );
    expect(
      find.text(
        'Runs in the mode you last picked for Claude. Change it in the '
        "assistant's chat.",
      ),
      findsOneWidget,
    );
    expect(find.textContaining('while this Mac is awake'), findsOneWidget);
    expect(
      find.text('Your memory, list, schedules and chat are kept.'),
      findsNothing,
    );
    // Codex picked from the menu.
    await tester.tap(find.byKey(const ValueKey('assistant-agent')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Codex').last);
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const ValueKey('assistant-about')),
      'I keep bees and a small orchard.',
    );
    await tester.tap(find.byKey(_turnOn));
    await tester.pumpAndSettle();
    final set = fake.assistantSets.single;
    expect(set.on, isTrue);
    expect(set.agent, 'codex');
    expect(set.about, 'I keep bees and a small orchard.');
    expect(find.text('Turn on the assistant'), findsNothing);
    expect(d.settingsOpen, isNull);
    expect(d.place, const AssistantPlace(AssistantPage.today));
    expect(d.assistantChat?.id, assistantChatId);
    expect(d.selectedId, assistantChatId);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the sheet on Deshi from a daemon that reads none of its '
      'servers: no mode, no mail and what it lacks', (tester) async {
    final d = await _settings(tester, _fake());
    await _openSheet(tester);
    await tester.tap(find.byKey(const ValueKey('assistant-agent')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Deshi').last);
    await tester.pumpAndSettle();
    expect(find.text(assistantAgentNote('deshi')!), findsOneWidget);
    // It has Nushi's own tools, the chats among them.
    expect(assistantAgentNote('deshi'), isNot(contains('chats')));
    expect(find.textContaining('Runs in the mode'), findsNothing);
    expect(find.textContaining('mail and calendar included'), findsNothing);
    expect(find.textContaining('while this Mac is awake'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the sheet on Deshi with servers of yours: what mail and '
      'calendar need', (tester) async {
    final d = await _settings(tester, _fake()..readsMcpOf({'deshi'}));
    await _openSheet(tester);
    await tester.tap(find.byKey(const ValueKey('assistant-agent')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Deshi').last);
    await tester.pumpAndSettle();
    expect(assistantAgentNote('deshi'), isNull);
    expect(find.textContaining('Runs in the mode'), findsNothing);
    expect(find.textContaining('mail and calendar included'), findsNothing);
    expect(
      find.textContaining(
        'Mail and calendar work only if you give Deshi MCP servers for them.',
      ),
      findsOneWidget,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on Linux the note says this computer', (tester) async {
    native.conventions = linuxConventions;
    final d = await _settings(tester, _fake());
    await _openSheet(tester);
    expect(find.textContaining('while this computer is awake'), findsOneWidget);
    expect(find.textContaining('this Mac'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the sheet again from a daemon of beta 1: the kept agent, '
      'fixed, and no About you', (tester) async {
    final fake = _fake()
      ..beforeBeta2()
      ..assistantOn(agent: 'codex')
      ..assistantOff();
    final d = await _settings(tester, fake, bundled: '7-2000');
    await _openSheet(tester);
    expect(find.byKey(const ValueKey('assistant-agent')), findsNothing);
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('assistant-agent-kept')),
        matching: find.text('Codex'),
      ),
      findsOneWidget,
    );
    expect(
      find.text('Your memory, list, schedules and chat are kept.'),
      findsOneWidget,
    );
    expect(find.byKey(const ValueKey('assistant-about')), findsNothing);
    await tester.tap(find.byKey(_turnOn));
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.agent, '');
    expect(fake.assistantSets.single.about, '');
    expect(d.place, const AssistantPlace(AssistantPage.today));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a problem shows beside Turn on, which stays put', (
    tester,
  ) async {
    const why =
        'The assistant keeps its history with git. Install the Command Line '
        'Tools first.';
    final fake = _fake()..turnOnProblem = why;
    final d = await _settings(tester, fake);
    await _openSheet(tester);
    final before = tester.getRect(find.byKey(_turnOn));
    await tester.tap(find.byKey(_turnOn));
    await tester.pumpAndSettle();
    expect(find.text(why), findsWidgets);
    final problem = tester.getRect(
      find.byKey(const ValueKey('assistant-problem')),
    );
    expect(problem.right, lessThan(before.left));
    expect(tester.getRect(find.byKey(_turnOn)), before);
    // Still off, the sheet still open.
    expect(find.text('Turn on the assistant'), findsOneWidget);
    expect(d.assistant.value!.on, isFalse);
    expect(d.place, const ChatPlace());
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Start at login off: said in the sheet and on the page, its '
      'link opening General', (tester) async {
    native.loginItem = _Login(LoginItemState.off);
    final fake = _fake();
    final d = await _settings(tester, fake);
    await _openSheet(tester);
    expect(find.text(loginOffNote), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('assistant-login-link')));
    await tester.pumpAndSettle();
    expect(find.text('Turn on the assistant'), findsNothing);
    expect(d.settingsOpen?.section, SettingsSection.general);
    fake.assistantOn();
    d.openSettings(section: SettingsSection.assistant);
    await d.fetchAssistant();
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('assistant-login-off')), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Start at login on: no line', (tester) async {
    native.loginItem = _Login(LoginItemState.on);
    final d = await _settings(tester, withAssistant(_fake()));
    expect(find.byKey(const ValueKey('assistant-login-off')), findsNothing);
    expect(find.text(loginOffNote), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on: its agent as text and its home; Open home in Files opens '
      'the place with its Files pane', (tester) async {
    final d = await _settings(tester, withAssistant(_fake()));
    expect(
      find.descendant(
        of: find.byKey(const ValueKey('assistant-agent-text')),
        matching: find.text('Claude'),
      ),
      findsOneWidget,
    );
    expect(find.textContaining('.nushi/assistant'), findsOneWidget);
    expect(find.byKey(_turnOnOpen), findsNothing);
    await tester.tap(find.byKey(const ValueKey('assistant-open-home')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull);
    expect(d.place, const AssistantPlace(AssistantPage.today));
    expect(filesShown(d.assistantChat!), isTrue);
    expect(filesTree.value, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("Nushi's instructions: folded, read only, shown on a press "
      'that keeps its place', (tester) async {
    final fake = withAssistant(_fake());
    final d = await _settings(tester, fake);
    expect(
      find.text(
        'The assistant reads your instructions last. They take priority '
        'over Nushi’s instructions.',
      ),
      findsOneWidget,
    );
    const fold = ValueKey('assistant-instructions-fold');
    const text = ValueKey('assistant-instructions-text');
    expect(find.byKey(text), findsNothing);
    final before = tester.getRect(find.byKey(fold));
    await tester.tap(find.byKey(fold));
    await tester.pumpAndSettle();
    expect(find.byKey(text), findsOneWidget);
    expect(
      tester.widget<SelectableText>(find.byType(SelectableText)).data,
      fake.instructions.trimRight(),
    );
    // Read only: nothing there takes typing.
    expect(
      find.descendant(of: find.byKey(text), matching: find.byType(TextField)),
      findsNothing,
    );
    expect(tester.getRect(find.byKey(fold)), before);
    expect(shownLabel(tester, find.byKey(fold)), 'Hide');
    await tester.tap(find.byKey(fold));
    await tester.pumpAndSettle();
    expect(find.byKey(text), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Edit your instructions opens SOUL.md in the place, as its '
      'source', (tester) async {
    final d = await _settings(tester, withAssistant(_fake()));
    await tester.tap(find.byKey(const ValueKey('assistant-edit-soul')));
    await tester.pumpAndSettle();
    expect(d.settingsOpen, isNull);
    expect(d.place, const AssistantPlace(AssistantPage.today));
    final chat = d.assistantChat!;
    final tab = chat.files.shown.value!;
    expect(tab.path, 'SOUL.md');
    expect(chat.files.sources, contains('SOUL.md'));
    expect(filesShown(chat), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Turn off… asks first; a no leaves it on, Turn off turns it '
      'off and the page offers Turn on… again', (tester) async {
    final fake = withAssistant(_fake());
    final d = await _settings(tester, fake);
    const off = ValueKey('assistant-turn-off');
    await tester.tap(find.byKey(off));
    await tester.pumpAndSettle();
    expect(find.text('Turn off the assistant?'), findsOneWidget);
    expect(
      find.text(
        'Schedules stop and Assistant disappears. Nushi keeps the assistant’s '
        'home, memory, list and chat for when you turn it back on.',
      ),
      findsOneWidget,
    );
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(fake.assistantSets, isEmpty);
    expect(d.assistant.value!.on, isTrue);
    await tester.tap(find.byKey(off));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Turn off').last);
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.on, isFalse);
    expect(d.assistant.value!.on, isFalse);
    expect(find.byKey(_turnOnOpen), findsOneWidget);
    expect(find.byKey(off), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Chat history says the assistant keeps its chat, only while '
      'it is on', (tester) async {
    final fake = _fake()
      ..answer = (input) =>
          input is ListTranscriptsRequest ? ListTranscriptsResponse() : null;
    final d = await _settings(tester, fake);
    d.openSettings(section: SettingsSection.history);
    await tester.pumpAndSettle();
    expect(find.text(assistantKept), findsNothing);
    fake.assistantOn();
    await d.fetchAssistant();
    d.openSettings(section: SettingsSection.assistant);
    await tester.pumpAndSettle();
    d.openSettings(section: SettingsSection.history);
    await tester.pumpAndSettle();
    expect(
      find.text(
        "The assistant's chat is always kept and never cleared here. Every "
        "word is also in its home's chat/ folder.",
      ),
      findsOneWidget,
    );
    await closeView(tester, d);
  }, variant: onMac);

  // In both themes: the page off and on, the sheet the
  // first time, and again with a problem.
  for (final (tokens, name) in [
    (Tokens.dark, 'dark'),
    (Tokens.light, 'light'),
  ]) {
    testWidgets('layouts ($name)', (tester) async {
      native.loginItem = _Login(LoginItemState.off);
      final fake = _fake();
      final d = await fake.connect(tester);
      await pumpSettings(
        tester,
        d,
        SettingsSection.assistant,
        tokens: tokens,
        size: const Size(1000, 640),
      );
      await checkView(
        tester,
        find.byType(AssistantSection),
        'assistant_settings_off_$name',
      );
      await tester.tap(find.byKey(_turnOnOpen));
      await tester.pumpAndSettle();
      await checkView(tester, find.byType(Dialog), 'assistant_turn_on_$name');
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      fake
        ..assistantOn(agent: 'codex')
        ..assistantOff()
        ..turnOnProblem =
            'The assistant keeps its history with git. Install the Command '
            'Line Tools first.';
      await d.fetchAssistant();
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(_turnOnOpen));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(_turnOn));
      await tester.pumpAndSettle();
      await checkView(
        tester,
        find.byType(Dialog),
        'assistant_turn_on_again_$name',
      );
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      fake
        ..turnOnProblem = null
        ..assistantOn(agent: 'codex');
      await d.fetchAssistant();
      await tester.pumpAndSettle();
      await checkView(
        tester,
        find.byType(AssistantSection),
        'assistant_settings_on_$name',
      );
      await tester.pumpWidget(const SizedBox());
      d.dispose();
    }, variant: onMac);
  }

  // Settings › Assistant over the whole window, wide and narrow: off, the
  // sheet over it, and on.
  for (final (size, sizeName) in [
    (const Size(1700, 1000), '1700'),
    (const Size(720, 900), '720'),
  ]) {
    for (final brightness in Brightness.values) {
      final theme = brightness.name;
      renderTest('renders $sizeName $theme', (tester) async {
        native.loginItem = _Login(LoginItemState.off);
        final fake = settingsFake();
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.assistant,
          size: size,
          brightness: brightness,
        );
        expectTextInside(tester, size.width);
        final app = find.byType(NushiApp);
        await render(tester, app, 'assistant_settings_off_${sizeName}_$theme');
        await tester.tap(find.byKey(_turnOnOpen));
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_turn_on_${sizeName}_$theme');
        await tester.tap(find.text('Cancel'));
        await tester.pumpAndSettle();
        fake
          ..instructions = _instructions
          ..assistantOn();
        await d.fetchAssistant();
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_settings_on_${sizeName}_$theme');
        await tester.tap(
          find.byKey(const ValueKey('assistant-instructions-fold')),
        );
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(
          tester,
          app,
          'assistant_settings_instructions_${sizeName}_$theme',
        );
        d.openSettings(section: SettingsSection.history);
        await tester.pumpAndSettle();
        expect(find.text(assistantKept), findsOneWidget);
        expectTextInside(tester, size.width);
        await render(tester, app, 'assistant_chat_history_${sizeName}_$theme');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
