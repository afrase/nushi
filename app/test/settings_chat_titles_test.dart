import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart' show settingsMoved;
import 'package:nushi/settings/settings_chat_titles.dart';
import 'package:nushi/settings/settings_file.dart' show chatTitlesApi;
import 'package:nushi/settings/settings_rows.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

const _on = 'chats.generateTitles';
const _model = 'chats.titleModel';

/// The bakery's gateway, the garden's, and OpenAI's own.
List<Connection> _providers() => [
  ...bakeryAndGarden(),
  Connection(
    name: 'work',
    api: 'responses',
    baseUrl: 'https://api.openai.com',
    modelsUrl: 'https://api.openai.com/v1/models',
    hasKey: true,
    models: 1,
    listed: [ListedModel(id: 'pastry-mini', name: 'Pastry mini')],
  ),
];

FakeDaemon _fake(FakeConnections connections, {String? model, bool on = true}) {
  final fake = settingsFake();
  fake.answer = connections.over(fake.answer);
  if (on) fake.settingsValues[_on] = 'true';
  if (model != null) fake.settingsValues[_model] = '"$model"';
  return fake;
}

/// Settings › General on [fake], scrolled to the group.
Future<Daemon> _general(WidgetTester tester, FakeDaemon fake) async {
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, SettingsSection.general);
  await tester.ensureVisible(find.byType(ChatTitlesGroup));
  await tester.pumpAndSettle();
  return d;
}

/// What the model's row says under its title.
Finder _says(String text) => find.descendant(
  of: find.byType(ChatTitlesGroup),
  matching: find.text(text),
);

Finder get _switch => find.descendant(
  of: find.byType(ChatTitlesGroup),
  matching: find.byType(SettingsSwitch),
);

void main() {
  setUpAll(loadFonts);

  testWidgets('titles are off, say where the first message goes, and ask for '
      'no provider until they are on', (tester) async {
    final connections = FakeConnections(_providers());
    final fake = _fake(connections, on: false);
    final d = await _general(tester, fake);
    expect(tester.widget<SettingsSwitch>(_switch).value, isFalse);
    expect(
      _says(
        'Sends your first message to the title model. Its provider may be '
        'different from your chat’s.',
      ),
      findsOneWidget,
    );
    expect(_says('Title model'), findsNothing);
    expect(connections.asked, isEmpty);

    await tapInSight(tester, _switch);
    expect(fake.settingsValues, {_on: 'true'});
    expect(
      _says(
        'Choose one of Deshi’s models. No titles are generated until you do.',
      ),
      findsOneWidget,
    );
    d.dispose();
  });

  testWidgets('a pick names its provider and is saved whole', (tester) async {
    final fake = _fake(FakeConnections(_providers()));
    final d = await _general(tester, fake);
    await tapInSight(tester, find.text('Choose a model'));
    for (final (model, who) in [
      ('Rye Large', 'models.bakery.example (bakery)'),
      ('tomato-large', '10.0.0.4:4000 (garden)'),
      ('Pastry mini', 'OpenAI (work)'),
    ]) {
      expect(find.textContaining(model), findsWidgets);
      expect(find.textContaining(who), findsWidgets);
    }
    await tester.tap(find.textContaining('Pastry mini'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues[_model], '"deshi/work/pastry-mini"');
    expect(_says('Deshi sends first messages to OpenAI (work).'), findsOne);
    expect(_says('Deshi Pastry mini'), findsOneWidget);
    d.dispose();
  });

  for (final (what, model, connections, words) in [
    (
      'whose provider is gone',
      'deshi/mill/rye-large-2',
      _providers(),
      'Deshi’s provider “mill” is gone, so no titles are generated. Choose '
          'another model.',
    ),
    (
      'of another agent',
      'codex/rye-large-2',
      _providers(),
      '“codex/rye-large-2” isn’t one of Deshi’s models, so no titles are '
          'generated.',
    ),
    (
      'its provider doesn’t list, with slashes',
      'deshi/bakery/bakers/rye',
      _providers(),
      'Deshi sends first messages to models.bakery.example (bakery).',
    ),
  ]) {
    testWidgets('a model $what', (tester) async {
      final d = await _general(
        tester,
        _fake(FakeConnections(connections), model: model),
      );
      expect(_says(words), findsOneWidget);
      d.dispose();
    });
  }

  for (final (what, connections, words) in [
    (
      'no provider',
      <Connection>[],
      'Add a model provider for Deshi first. No titles are generated yet.',
    ),
    (
      'providers without a model',
      [Connection(name: 'mill', baseUrl: 'https://mill.example')],
      'Deshi’s providers list no models, so no titles are generated.',
    ),
  ]) {
    testWidgets('with $what it leads to them', (tester) async {
      final d = await _general(tester, _fake(FakeConnections(connections)));
      expect(_says(words), findsOneWidget);
      expect(find.text('Choose a model'), findsNothing);
      await tapInSight(tester, _says('Model providers'));
      expect(d.settingsOpen?.section, SettingsSection.connections);
      d.dispose();
    });
  }

  testWidgets('providers that can’t be listed are asked for again', (
    tester,
  ) async {
    final connections = FakeConnections(_providers());
    final fake = _fake(connections, model: 'deshi/work/pastry-mini');
    final answer = fake.answer!;
    var fails = true;
    fake.answer = (input) => input is ListConnectionsRequest && fails
        ? throw ConnectException(Code.internal, 'the oven is cold')
        : answer(input);
    final d = await _general(tester, fake);
    expect(_says('the oven is cold'), findsOneWidget);
    fails = false;
    await tapInSight(tester, find.text('Try again'));
    expect(_says('Deshi sends first messages to OpenAI (work).'), findsOne);
    d.dispose();
  });

  testWidgets('an older daemon has no such setting', (tester) async {
    final fake = _fake(FakeConnections(_providers()));
    final answer = fake.answer!;
    fake.answer = (input) => input is PingRequest
        ? PingResponse(apiVersion: chatTitlesApi - 1)
        : answer(input);
    final d = await _general(tester, fake);
    expect(find.text('Chat titles'), findsNothing);
    expect(_switch, findsNothing);
    d.dispose();
  });

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    for (final b in renderThemes) {
      for (final (name, model, on) in [
        ('off', null, false),
        ('unpicked', null, true),
        ('picked', 'deshi/work/pastry-mini', true),
        ('menu', 'deshi/bakery/rye-small-2', true),
      ]) {
        renderTest('Chat titles $name, $w, ${b.name}', (tester) async {
          settingsMoved.value = true;
          final d = await pumpSettingsApp(
            tester,
            _fake(FakeConnections(_providers()), model: model, on: on),
            SettingsSection.general,
            size: size,
            brightness: b,
          );
          await tester.ensureVisible(find.byType(ChatTitlesGroup));
          await tester.pumpAndSettle();
          if (name == 'menu') {
            await tapInSight(tester, find.text('Deshi Rye Small'));
          }
          await render(
            tester,
            find.byType(NushiApp),
            'chat_titles_${name}_${w}_${b.name}',
          );
          d.dispose();
        }, variant: onMac);
      }
    }
  }
}
