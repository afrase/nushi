// Settings › Model providers: a pasted key and Add are enough, a variable,
// typed models, a change that keeps or loses the key, the delete that says
// what is lost, and the page's looks. The checks: provider_checks_test.dart.
import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/connections_page.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

/// A key as one looks, joined here so that no scan takes it for one.
final String _key = ['sk', 'bakery-0123'].join('-');

void main() {
  setUpAll(loadFonts);

  testWidgets('with none, a pasted key and Add are enough: it is saved, '
      'then tested', (tester) async {
    final c = FakeConnections();
    final (fake, d) = await providersPage(tester, c);
    // The form is open, with nothing to press first, and nothing to cancel.
    expect(find.text('Add a connection'), findsOneWidget);
    expect(find.text('Cancel'), findsNothing);
    expect(fieldHinted('anthropic'), findsOneWidget);
    await tester.enterText(fieldHinted('Paste your key'), ' $_key\n');
    await tapInSight(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isTrue);
    expect(utf8.decode(saved.key), _key);
    expect(
      saved.connection,
      Connection(name: 'anthropic', api: 'messages', baseUrl: '', keyEnv: ''),
    );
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
    await tester.enterText(fieldHinted('Paste your key'), _key);
    await tester.enterText(
      fieldHinted('https://api.anthropic.com'),
      'http://gate.example:8080/v1',
    );
    await tester.pump();
    expect(fieldHinted('gate.example'), findsOne);
    expect(find.textContaining('unencrypted'), findsOne);
    await tapInSight(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.connection.name, 'gate.example');
    expect(saved.connection.baseUrl, 'http://gate.example:8080/v1');
    d.dispose();
  });

  testWidgets('no key, no variable and a window that is no number are said '
      'before anything is asked', (tester) async {
    final c = FakeConnections();
    final (_, d) = await providersPage(tester, c);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('Paste a key first'), findsOne);
    await tapInSight(tester, find.text('Environment variable'));
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('Name the variable that has the key'), findsOne);
    await tester.enterText(fieldHinted('ANTHROPIC_API_KEY'), 'BAKERY_KEY');
    await tapInSight(tester, buttonLabeled('Add an id'));
    await tester.enterText(fieldHinted('Model id'), 'rye-large');
    await tester.enterText(fieldHinted('Window'), 'big');
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.textContaining('are numbers of tokens'), findsOne);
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
      TypedModel(id: 'rye-large', window: Int64(200000), output: Int64.ZERO),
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
    await pickMore(tester, 'bakery', 'Change…');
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
    await tester.enterText(
      fieldHinted('https://api.anthropic.com'),
      'https://ovens.example',
    );
    await tester.enterText(
      fieldHinted('Stored, paste another to replace it'),
      _key,
    );
    await tapInSight(tester, buttonLabeled('Save'));
    expect(find.text('keychain locked'), findsOne);
    // Asked anew where it is now, without the key it had.
    expect(find.text('ovens.example'), findsOne);
    expect(saying('bakery', .noKey), findsOne);
    c.says.remove('bakery');
    expect(fieldHinted('Paste your key'), findsOne);
    fake.answer = c.answer;
    await tapInSight(tester, buttonLabeled('Save'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(utf8.decode(saved.key), _key);
    expect(saying('bakery', .connected), findsOne);
    d.dispose();
  });

  testWidgets('a change keeps the name and the key, unless the server is '
      'another', (tester) async {
    final c = FakeConnections(bakeryAndGarden()..first.headers = true);
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    expect(find.text('Change bakery'), findsOne);
    expect(fieldHinted('Stored, paste another to replace it'), findsOne);
    final address = fieldHinted('https://api.anthropic.com');
    // The same server's other path: the key stays.
    await tester.enterText(address, 'https://models.bakery.example/api');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsNothing);
    await tester.enterText(address, 'https://ovens.example');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsOne);
    expect(find.textContaining('extra headers'), findsOne);
    await tester.enterText(address, 'https://models.bakery.example/api');
    await tapInSight(tester, buttonLabeled('Save'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isFalse);
    expect(saved.key, isEmpty);
    expect(saved.connection.name, 'bakery');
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
    await tester.pumpWidget(themed(ConnectionsPage(d)));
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

  test('a name nothing else has', () {
    expect(nameFor('', {}), 'anthropic');
    expect(nameFor(' ', {'anthropic'}), 'anthropic-2');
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
        await expectLater(
          find.byType(ConnectionsPage),
          matchesGoldenFile('goldens/connections_${sizeName}_${b.name}.png'),
        );
        await look('list');
        await pickMore(tester, 'garden', 'Change…');
        await tester.ensureVisible(buttonLabeled('Save'));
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
