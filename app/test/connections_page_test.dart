// Settings › Model providers: what Add asks, a key alone is enough, a variable,
// typed models, a change that keeps or loses the key, the delete that says
// what is lost, and the page's looks. The checks: provider_checks_test.dart.
import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/api_field.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/connections_page.dart';
import 'package:nushi/connections/provider_choices.dart';
import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/settings/settings_file.dart'
    show
        deshiApisApi,
        deshiLivePlansApi,
        deshiProjectInstructionsApi,
        deshiPruningApi;
import 'package:nushi/settings/settings_rows.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

final Finder _address = fieldHinted('https://gateway.example.com');

/// A key as one looks, joined here so that no scan takes it for one.
final String _key = ['sk', 'bakery-0123'].join('-');

void main() {
  setUpAll(loadFonts);

  testWidgets('with none the choices show at once, and for Anthropic a pasted '
      'key is all it takes: it is saved, then asked', (tester) async {
    final c = FakeConnections();
    final (fake, d) = await providersPage(tester, c);
    // Nothing to press first, and nothing to cancel.
    expect(find.byType(ProviderChoice), findsNWidgets(3));
    expect(buttonLabeled('Add'), findsNothing);
    expect(find.text('Cancel'), findsNothing);
    await tapInSight(tester, find.text('Anthropic'));
    expect(find.text('Your key goes to https://api.anthropic.com.'), findsOne);
    // Just the key is required.
    expect(inForm(find.byType(TextField)), findsOne);
    expect(find.text('Cancel'), findsNothing);
    await tester.enterText(fieldHinted('Paste your key'), ' $_key\n');
    await tapInSight(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isTrue);
    expect(utf8.decode(saved.key), _key);
    expect(
      saved.connection,
      Connection(
        name: 'anthropic',
        api: '',
        baseUrl: 'https://api.anthropic.com',
        keyEnv: '',
      ),
    );
    expect(saved.choosesApis, isTrue);
    expect(c.tested, ['anthropic']);
    expect(saying('anthropic', .connected), findsOne);
    expect(find.text('Anthropic'), findsOne);
    expect(find.text(', 12 models'), findsOne);
    expect(find.byType(ConnectionForm), findsNothing);
    // The agents are asked again: Deshi can start now.
    expect(fake.calls.last, isA<ListConnectionsRequest>());
    expect(fake.calls.whereType<ListAgentsRequest>().last.remembered, isTrue);
    d.dispose();
  });

  testWidgets('a gateway: its host is the name, and plain http is said', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await tapInSight(tester, buttonLabeled('Add'));
    await tapInSight(tester, find.text('Gateway or other server'));
    // Address and key.
    expect(inForm(find.byType(TextField)), findsNWidgets(2));
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('Type the server’s address first'), findsOne);
    await tester.enterText(
      fieldHinted('Paste your key, if it needs one'),
      _key,
    );
    await tester.enterText(_address, 'http://gate.example:8080/v1');
    await tester.pump();
    expect(find.textContaining('without encryption'), findsOne);
    await tapInSight(tester, find.text('More options'));
    expect(fieldHinted('gate.example'), findsOne);
    await tapInSight(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.connection.name, 'gate.example');
    expect(saved.connection.baseUrl, 'http://gate.example:8080/v1');
    d.dispose();
  });

  testWidgets('Add keeps its place as Cancel while it asks what to add, and '
      'Back returns there from a form', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    final add = tester.getRect(buttonLabeled('Add'));
    final title = tester.getTopLeft(find.text('Providers for Deshi'));
    await tapInSight(tester, buttonLabeled('Add'));
    expect(tester.getRect(buttonLabeled('Cancel')).topRight, add.topRight);
    expect(find.byType(ProviderChoice), findsNWidgets(3));
    expect(find.text('bakery'), findsOne); // they stay in sight
    await tapInSight(tester, find.text('Gateway or other server'));
    expect(find.byType(ProviderChoice), findsNothing);
    await tapInSight(tester, buttonLabeled('Back'));
    expect(find.byType(ProviderChoice), findsNWidgets(3));
    await tapInSight(tester, buttonLabeled('Cancel'));
    expect(find.byType(ProviderChoice), findsNothing);
    expect(tester.getRect(buttonLabeled('Add')), add);
    expect(tester.getTopLeft(find.text('Providers for Deshi')), title);
    // One thing stands open at a time.
    await editProvider(tester, 'bakery');
    expect(find.byType(ConnectionForm), findsOne);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.byType(ConnectionForm), findsNothing);
    d.dispose();
  });

  testWidgets('the keyboard alone adds one', (tester) async {
    final c = FakeConnections();
    final (_, d) = await providersPage(tester, c);
    final choice = find.descendant(
      of: find.byType(ProviderChoice).first,
      matching: find.byType(Text),
    );
    for (var i = 0; i < 40; i++) {
      if (Focus.of(tester.element(choice.first)).hasPrimaryFocus) break;
      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();
    }
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    // The key's field has the caret.
    expect(find.byType(ConnectionForm), findsOne);
    tester.testTextInput.enterText(_key);
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(saying('openai', .connected), findsOne);
    // By its address, it is OpenAI's still.
    expect(c.all.single.baseUrl, 'https://api.openai.com');
    expect(find.text('OpenAI'), findsOne);
    d.dispose();
  });

  testWidgets('no key, no variable and a window that is no number are said '
      'before anything is asked', (tester) async {
    final c = FakeConnections();
    final (_, d) = await providersPage(tester, c);
    await tapInSight(tester, find.text('Anthropic'));
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('Paste a key or choose Variable first'), findsOne);
    await tester.enterText(fieldHinted('Paste your key'), _key);
    await tapInSight(tester, find.byTooltip('Key source'));
    await tapInSight(tester, find.text('Variable'));
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('Enter the variable name first'), findsOne);
    await tester.enterText(fieldHinted('ANTHROPIC_API_KEY'), 'BAKERY_KEY');
    await tester.pump();
    expect(fieldHinted('Paste your key'), findsNothing);
    expect(find.textContaining('Commands it runs'), findsOne);
    await tapInSight(tester, find.text('More options'));
    await tapInSight(tester, buttonLabeled('Add an id'));
    await tester.enterText(fieldHinted('Model id'), 'rye-large');
    await tester.enterText(fieldHinted('Window'), 'big');
    await tapInSight(tester, find.text('More options'));
    expect(fieldHinted('Window'), findsNothing);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.textContaining('Use token counts'), findsOne);
    expect(c.asked.whereType<SaveConnectionRequest>(), isEmpty);
    await tester.enterText(fieldHinted('Window'), '200,000');
    c.says['anthropic'] = TestConnectionResponse(
      problem: 'The server has no such model or address',
      noList: true,
    );
    await tapInSight(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.key, isEmpty);
    expect(saved.connection.keyEnv, 'BAKERY_KEY');
    expect(saved.connection.typed, [
      TypedModel(
        id: 'rye-large',
        api: '',
        window: Int64(200000),
        output: Int64.ZERO,
      ),
    ]);
    expect(saying('anthropic', .noModels), findsOne);
    expect(find.text('You can still pick the models you added.'), findsOne);
    d.dispose();
  });

  testWidgets('a refused save says why and keeps what was typed', (
    tester,
  ) async {
    final c = FakeConnections()
      ..refuses = ConnectException(Code.failedPrecondition, 'keychain locked');
    final (_, d) = await providersPage(tester, c);
    await tapInSight(tester, find.text('Anthropic'));
    await tester.enterText(fieldHinted('Paste your key'), _key);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('keychain locked'), findsOne);
    await tapInSight(tester, buttonLabeled('Add'));
    final again = c.asked.whereType<SaveConnectionRequest>().last;
    expect(utf8.decode(again.key), _key);
    expect(saying('anthropic', .connected), findsOne);
    d.dispose();
  });

  testWidgets('a change whose key the key store refuses shows what was saved '
      'all the same', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await providersPage(tester, c);
    expect(saying('bakery', .connected), findsOne);
    c.says['bakery'] = failing(
      'The server refused the key',
      failure: 'key_refused',
    );
    await editProvider(tester, 'bakery');
    // As the daemon does: another server, so the old key is gone.
    fake.answer = (input) {
      if (input is! SaveConnectionRequest) return c.answer(input);
      c.all.first
        ..baseUrl = input.connection.baseUrl
        ..modelsUrl = '${input.connection.baseUrl}/v1/models'
        ..hasKey = false
        ..models = 0;
      throw ConnectException(Code.failedPrecondition, 'keychain locked');
    };
    await tester.enterText(_address, 'https://ovens.example');
    await tester.enterText(
      fieldHinted('Stored, paste another to replace it'),
      _key,
    );
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    expect(find.text('keychain locked'), findsOne);
    // Asked anew where it is now, without the key it had.
    expect(find.text('ovens.example'), findsOne);
    expect(saying('bakery', .noKey), findsOne);
    c.says.remove('bakery');
    expect(fieldHinted('Paste your key, if it needs one'), findsOne);
    fake.answer = c.answer;
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(utf8.decode(saved.key), _key);
    expect(saying('bakery', .connected), findsOne);
    d.dispose();
  });

  testWidgets('a change keeps the name and the key, unless the server is '
      'another', (tester) async {
    final c = FakeConnections(bakeryAndGarden()..first.headers = true);
    final (_, d) = await providersPage(tester, c);
    await editProvider(tester, 'bakery');
    expect(find.byType(ConnectionForm), findsOne);
    expect(fieldHinted('Stored, paste another to replace it'), findsOne);
    // The same server's other path: the key stays.
    await tester.enterText(_address, 'https://models.bakery.example/api');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsNothing);
    await tester.enterText(_address, 'https://ovens.example');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsOne);
    expect(find.textContaining('extra headers'), findsOne);
    await tester.enterText(_address, 'https://models.bakery.example/api');
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isFalse);
    expect(saved.key, isEmpty);
    expect(saved.connection.name, 'bakery');
    d.dispose();
  });

  testWidgets('Edit shows the current key source and model overrides', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await editProvider(tester, 'bakery');
    expect(fieldHinted('GATEWAY_API_KEY'), findsNothing);
    await editProvider(tester, 'garden');
    expect(find.text('Variable'), findsOne);
    expect(find.text('GARDEN_KEY'), findsOne);
    expect(find.text('tomato-large'), findsOne);
    expect(fieldHinted('Paste your key, if it needs one'), findsNothing);
    // The name can't change.
    expect(find.text('Name'), findsNothing);
    // Without the variable a key can be pasted.
    await tapInSight(tester, find.byTooltip('Key source'));
    final store = conventions.keyring;
    await tapInSight(
      tester,
      find.text(store[0].toUpperCase() + store.substring(1)),
    );
    await tester.enterText(
      fieldHinted('Paste your key, if it needs one'),
      _key,
    );
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(utf8.decode(saved.key), _key);
    expect(saved.connection.keyEnv, isEmpty);
    expect(saved.connection.typed.single.id, 'tomato-large');
    d.dispose();
  });

  testWidgets('Delete says what is lost, and asks first', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Delete…');
    expect(find.text('Delete bakery?'), findsOne);
    expect(find.textContaining("can't go on"), findsOne);
    expect(find.textContaining('keychain too'), findsOne);
    await tapInSight(tester, buttonLabeled('Delete'));
    expect(c.all.single.name, 'garden');
    expect(find.text('bakery'), findsNothing);
    d.dispose();
  });

  testWidgets('skeletons while it loads; a failure says so, with Try again', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden())..problem = 'oven: no address';
    final fake = FakeDaemon([]);
    var held = Completer<Object?>();
    fake.answer = (input) =>
        input is ListConnectionsRequest ? held.future : c.answer(input);
    final d = await fake.connect(tester);
    d.openSettings(section: SettingsSection.connections);
    await tester.pumpWidget(
      themed(SingleChildScrollView(child: ConnectionsPage(d))),
    );
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(Skeleton), findsWidgets);
    held.completeError(ConnectException(Code.internal, 'no disk'));
    await tester.pumpAndSettle();
    expect(find.text('no disk'), findsOne);
    held = Completer()..complete(c.answer(ListConnectionsRequest()));
    await tapInSight(tester, buttonLabeled('Try again'));
    expect(find.text('garden'), findsOne);
    expect(find.textContaining('oven: no address'), findsOne);
    d.dispose();
  });

  testWidgets('a daemon from before connections has to restart first, and is '
      'asked nothing until it has', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final fake = FakeDaemon([])
      ..answer = c.answer
      ..api = connectionsApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    const why = "Restart Nushi's daemon to set up model providers.";
    expect(find.text(why), findsOne);
    expect(buttonLabeled('Add'), findsNothing);
    expect(c.asked, isEmpty);
    fake.api = connectionsApi;
    await d.ping();
    await tester.pumpAndSettle();
    expect(find.text(why), findsNothing);
    expect(find.text('garden'), findsOne);
    d.dispose();
  });

  testWidgets('a daemon from before the APIs keeps its provider, says what '
      'waits for a restart, and is sent what it knows', (tester) async {
    final c = FakeConnections([
      bakeryAndGarden().first
        ..api = 'messages'
        ..listed.clear(),
    ]);
    final fake = FakeDaemon([])
      ..answer = c.answer
      ..api = deshiApisApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    expect(find.textContaining("use OpenAI's APIs"), findsOne);
    expect(find.textContaining('models.dev'), findsNothing);
    expect(find.text('System prompt'), findsNothing);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.byType(ProviderChoice), findsNWidgets(2));
    expect(find.textContaining('OpenAI’s'), findsNothing);
    await tapInSight(tester, find.text('Gateway or other server'));
    expect(find.textContaining('OpenAI’s'), findsNothing);
    await editProvider(tester, 'bakery');
    // Nobody chose it, so nothing of it is shown.
    expect(find.byType(ApiField), findsNothing);
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.connection.api, 'messages');
    expect(saved.choosesApis, isFalse);
    d.dispose();
  });

  testWidgets('Deshi pruning is opt-in and follows the settings file', (
    tester,
  ) async {
    const id = 'deshi.pruneContext';
    final fake = settingsFake();
    fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    Finder toggle(String name) => find.descendant(
      of: find.byWidgetPredicate((w) => w is SettingsRow && w.setting == name),
      matching: find.byType(SettingsSwitch),
    );
    bool on(String name) => tester.widget<SettingsSwitch>(toggle(name)).value;
    expect(on('deshi.modelsDev'), isTrue);
    expect(on(id), isFalse);
    expect(find.text('Let Deshi trim old tool results'), findsOne);
    expect(find.textContaining('cache miss'), findsNothing);
    await tapInSight(tester, find.byTooltip(RegExp('cache miss')));
    expect(find.textContaining('cache miss', findRichText: true), findsOne);
    await tapInSight(tester, toggle(id));
    expect(fake.settingsValues[id], 'true');
    expect(on(id), isTrue);
    expect(find.byKey(const ValueKey('setting-changed $id')), findsOne);
    expect(on('deshi.modelsDev'), isTrue);
    fake.settingsValues.remove(id);
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(on(id), isFalse);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('Deshi live plans are on unless turned off', (tester) async {
    const id = 'deshi.livePlans';
    final fake = settingsFake();
    fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    final toggle = find.descendant(
      of: find.byWidgetPredicate((w) => w is SettingsRow && w.setting == id),
      matching: find.byType(SettingsSwitch),
    );
    expect(find.text('Let Deshi show live plans'), findsOne);
    expect(tester.widget<SettingsSwitch>(toggle).value, isTrue);
    await tapInSight(tester, toggle);
    expect(fake.settingsValues[id], 'false');
    expect(tester.widget<SettingsSwitch>(toggle).value, isFalse);
    expect(find.byKey(const ValueKey('setting-changed $id')), findsOne);
    fake.settingsValues.remove(id);
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(tester.widget<SettingsSwitch>(toggle).value, isTrue);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('an older daemon cannot disable Deshi live plans', (
    tester,
  ) async {
    final fake = FakeDaemon([])
      ..answer = FakeConnections(bakeryAndGarden()).answer
      ..api = deshiLivePlansApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    expect(d.settingsFile.knows('deshi.livePlans'), isFalse);
    expect(find.text('Let Deshi show live plans'), findsNothing);
    expect(find.textContaining('to change Deshi’s live plans'), findsOne);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('Deshi includes project files unless turned off', (tester) async {
    const id = 'deshi.projectInstructions';
    final fake = settingsFake();
    fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    final toggle = find.descendant(
      of: find.byWidgetPredicate((w) => w is SettingsRow && w.setting == id),
      matching: find.byType(SettingsSwitch),
    );
    Future<void> example({required bool instructions}) async {
      await tapInSight(tester, buttonLabeled('Show example'));
      expect(find.text('What Deshi sees in a new chat'), findsOne);
      final fixture = FakeConnections();
      final blocks = tester.widgetList<SelectableText>(
        find.byType(SelectableText),
      );
      expect(
        blocks.first.textSpan!.toPlainText(),
        '${fixture.deshisPrompt}\n\n${fixture.prompt}',
      );
      final text = blocks.last.textSpan!.toPlainText();
      expect(
        text,
        startsWith('<context>\n<environment>\ncwd: /work/atlas/web'),
      );
      expect(text, contains('system: macOS (arm64)\nstarted: 2026-12-29'));
      expect(text, contains('<mcp_servers>\n- gopls\n- nushi\n</mcp_servers>'));
      expect(text, contains('<skills>'));
      expect(text, contains('<jira>\nLOAF-21\n</jira>'));
      expect(text.contains('AGENTS.md'), instructions);
      final last = instructions ? '</instructions>' : '</jira>';
      expect(text, contains('$last\n</context>\n\nHow do I know'));
      await tapInSight(tester, buttonLabeled('Done'));
    }

    expect(find.text('Context'), findsOne);
    expect(find.text('Include project instructions'), findsOne);
    await example(instructions: true);
    expect(tester.widget<SettingsSwitch>(toggle).value, isTrue);
    await tapInSight(tester, toggle);
    expect(fake.settingsValues[id], 'false');
    expect(tester.widget<SettingsSwitch>(toggle).value, isFalse);
    await example(instructions: false);
    expect(find.byKey(const ValueKey('setting-changed $id')), findsOne);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('older daemons keep automatic project instructions', (
    tester,
  ) async {
    final fake = FakeDaemon([])
      ..answer = FakeConnections(bakeryAndGarden()).answer
      ..api = deshiProjectInstructionsApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    expect(d.settingsFile.knows('deshi.projectInstructions'), isFalse);
    expect(find.text('Include project instructions'), findsNothing);
    expect(buttonLabeled('Show example'), findsNothing);
    expect(
      find.textContaining('to change Deshi’s project instructions'),
      findsOne,
    );
    expect(find.text('Let Deshi trim old tool results'), findsOne);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('an older daemon cannot change the pruning setting', (
    tester,
  ) async {
    final fake = FakeDaemon([])
      ..answer = FakeConnections(bakeryAndGarden()).answer
      ..api = deshiPruningApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    expect(d.settingsFile.knows('deshi.pruneContext'), isFalse);
    expect(find.text('Let Deshi trim old tool results'), findsNothing);
    expect(find.textContaining('to let Deshi trim old tool results'), findsOne);
    expect(find.text('Look up models on models.dev'), findsOne);
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('a daemon restarted into a newer one is asked anew, and what it '
      'says of a provider reaches the form that is open', (tester) async {
    final bakery = bakeryAndGarden().first;
    final c = FakeConnections([
      bakery.deepCopy()
        ..api = 'messages'
        ..listed.clear(),
    ])..deshisPrompt = '';
    final fake = FakeDaemon([])
      ..answer = c.answer
      ..api = deshiApisApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    await editProvider(tester, 'bakery');
    await tester.enterText(
      fieldHinted('Stored, paste another to replace it'),
      _key,
    );
    // The new one has no list yet, as it waits for the login shell.
    final list = Completer<Object?>();
    fake
      ..api = deshiApisApi
      ..answer = (input) =>
          input is ListConnectionsRequest ? list.future : c.answer(input);
    c
      ..deshisPrompt = 'You are a coding agent.'
      ..all = [
        bakery
          ..api = 'chat'
          ..typed.add(TypedModel(id: 'spelt', api: 'responses')),
      ];
    await d.ping();
    await tester.pumpAndSettle();
    expect(find.byType(ApiField), findsNothing); // the old one's are nobody's
    list.complete(c.answer(ListConnectionsRequest()));
    await tester.pumpAndSettle();
    expect(find.byType(ApiField), findsNWidgets(2));
    expect(
      tester
          .widget<Button>(find.byKey(const ValueKey('edit-system-prompt')))
          .onPressed,
      isNotNull,
    );
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.choosesApis, isTrue);
    expect(utf8.decode(saved.key), _key);
    expect(saved.connection.api, 'chat');
    expect(saved.connection.typed.single.api, 'responses');
    d.dispose();
  });

  testWidgets('the page opened again while a newer daemon has no list yet '
      'takes no API from the older one’s', (tester) async {
    final bakery = bakeryAndGarden().first;
    final c = FakeConnections([bakery.deepCopy()..api = 'messages']);
    final fake = FakeDaemon([])
      ..answer = c.answer
      ..api = deshiApisApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    await tester.pumpWidget(const SizedBox());
    final list = Completer<Object?>();
    fake
      ..api = deshiApisApi
      ..answer = (input) =>
          input is ListConnectionsRequest ? list.future : c.answer(input);
    await d.ping();
    c.all = [bakery];
    await tester.pumpWidget(
      themed(SingleChildScrollView(child: ConnectionsPage(d))),
    );
    await tester.pump(const Duration(seconds: 1));
    await editProvider(tester, 'bakery');
    expect(find.byType(ApiField), findsNothing);
    list.complete(c.answer(ListConnectionsRequest()));
    await tester.pumpAndSettle();
    await tapInSight(tester, inForm(buttonLabeled('Save')));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect((saved.choosesApis, saved.connection.api), (true, ''));
    d.dispose();
  });

  test('what a provider is goes by its address', () {
    ProviderKind of(String address) =>
        ProviderKind.of(Connection(baseUrl: address));
    expect(of(''), ProviderKind.anthropic);
    expect(of('https://api.anthropic.com'), ProviderKind.anthropic);
    expect(of('https://api.openai.com/v1/'), ProviderKind.openai);
    expect(of('https://api.openai.com/other'), ProviderKind.gateway);
    expect(of('http://api.openai.com'), ProviderKind.gateway);
    expect(of('https://models.bakery.example'), ProviderKind.gateway);
  });

  test('a name nothing else has', () {
    expect(nameFor('https://api.anthropic.com', {}), 'anthropic');
    expect(nameFor('https://api.openai.com/v1/', {'openai'}), 'openai-2');
    expect(nameFor(' ', {}), 'server');
    expect(nameFor('https://ovens.example/v1', {}), 'ovens.example');
    expect(nameFor('http://[::1]:80', {}), '1');
    expect(nameFor('not an address', {}), 'server');
  });

  for (final (sizeName, size) in const [
    ('wide', Size(1700, 1000)),
    ('narrow', Size(720, 1000)),
  ]) {
    for (final b in Brightness.values) {
      testWidgets('looks: $sizeName, ${b.name}', (tester) async {
        final c = everyState();
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'connections_${state}_${sizeName}_${b.name}',
        );
        final fake = settingsFake();
        fake.answer = c.over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        expectTextInside(tester, size.width);
        await checkView(
          tester,
          find.byType(ConnectionsPage),
          'connections_${sizeName}_${b.name}',
        );
        await look('list');
        await tapInSight(tester, buttonLabeled('Add'));
        expectTextInside(tester, size.width);
        await look('choice');
        await tapInSight(tester, find.text('Anthropic').first);
        await look('add_anthropic');
        await tapInSight(tester, buttonLabeled('Back'));
        await tapInSight(tester, find.text('Gateway or other server'));
        await look('add_gateway');
        await tapInSight(tester, find.text('More options'));
        await tester.enterText(_address, 'http://oven.example:8080');
        await tapInSight(tester, buttonLabeled('Add an id'));
        await tester.ensureVisible(find.text('Add a gateway or other server'));
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await look('add_gateway_more');
        await tapInSight(tester, buttonLabeled('Cancel'));
        await editProvider(tester, 'garden');
        await tester.ensureVisible(inForm(buttonLabeled('Save')));
        await tester.pumpAndSettle();
        await look('change');
        expect(tester.takeException(), isNull);
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('looks, an older daemon: $sizeName, ${b.name}', (
        tester,
      ) async {
        final fake = settingsFake();
        final rest = fake.answer;
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        // The app bundles a newer one, whose turn comes when all is idle.
        d.bundled = '7-2000';
        fake.answer = (input) => switch (input) {
          PingRequest() => PingResponse(
            apiVersion: connectionsApi - 1,
            build: '7-1000',
          ),
          RestartWhenIdleRequest() => RestartWhenIdleResponse(),
          _ => rest?.call(input),
        };
        await d.ping();
        await tester.pumpAndSettle();
        expect(find.byType(ConnectionForm), findsNothing);
        await render(
          tester,
          find.byType(NushiApp),
          'connections_older_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('looks, all being checked, and on their way: $sizeName, '
          '${b.name}', (tester) async {
        final fake = settingsFake();
        final c = everyState()..hold = true;
        final list = Completer<Object?>();
        final rest = fake.answer;
        fake.answer = (input) => input is ListConnectionsRequest
            ? list.future
            : c.answer(input) ?? rest?.call(input);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        await tester.pump(const Duration(seconds: 1));
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'connections_${state}_${sizeName}_${b.name}',
        );
        await look('loading');
        list.complete(c.answer(ListConnectionsRequest()));
        await tester.pumpAndSettle();
        await look('checking');
        await closeView(tester, d);
      }, variant: onMac);

      testWidgets('looks, none yet: $sizeName, ${b.name}', (tester) async {
        final fake = settingsFake();
        fake.answer = FakeConnections().over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'connections_none_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
