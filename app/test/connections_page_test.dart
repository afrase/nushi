// Settings › Model providers: a pasted key and Add are enough, the test that
// follows, a variable, typed models, a change that keeps or loses the key,
// the delete that says what is lost, and the page's looks.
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
import 'package:nushi/theme/theme.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

Future<(FakeDaemon, Daemon)> _page(
  WidgetTester tester,
  FakeConnections connections, {
  Tokens tokens = Tokens.dark,
}) async {
  final fake = FakeDaemon([])..answer = connections.answer;
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, SettingsSection.connections, tokens: tokens);
  return (fake, d);
}

Finder _field(String hint) => find.byWidgetPredicate(
  (w) => w is TextField && w.decoration?.hintText == hint,
);

Future<void> _tap(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.tap(f);
  await tester.pumpAndSettle();
}

/// A key as one looks, joined here so that no scan takes it for one.
final String _key = ['sk', 'bakery-0123'].join('-');

void main() {
  setUpAll(loadFonts);

  testWidgets('with none, a pasted key and Add are enough: it is saved, '
      'then tested', (tester) async {
    final c = FakeConnections();
    final (fake, d) = await _page(tester, c);
    // The form is open, with nothing to press first, and nothing to cancel.
    expect(find.text('Add a connection'), findsOneWidget);
    expect(find.text('Cancel'), findsNothing);
    expect(_field('anthropic'), findsOneWidget);
    await tester.enterText(_field('Paste your key'), ' $_key\n');
    await _tap(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isTrue);
    expect(utf8.decode(saved.key), _key);
    expect(
      saved.connection,
      Connection(name: 'anthropic', api: 'messages', baseUrl: '', keyEnv: ''),
    );
    expect(find.text('Asked https://api.anthropic.com/v1/models'), findsOne);
    expect(find.text('Works, 12 models'), findsOne);
    expect(find.text('12 models, key in your keychain'), findsOne);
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
    final (_, d) = await _page(tester, c);
    await _tap(tester, buttonLabeled('Add a connection'));
    await tester.enterText(_field('Paste your key'), _key);
    await tester.enterText(
      _field('https://api.anthropic.com'),
      'http://gate.example:8080/v1',
    );
    await tester.pump();
    expect(_field('gate.example'), findsOne);
    expect(find.textContaining('unencrypted'), findsOne);
    await _tap(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.connection.name, 'gate.example');
    expect(saved.connection.baseUrl, 'http://gate.example:8080/v1');
    d.dispose();
  });

  testWidgets('no key, no variable and a window that is no number are said '
      'before anything is asked', (tester) async {
    final c = FakeConnections();
    final (_, d) = await _page(tester, c);
    await _tap(tester, buttonLabeled('Add'));
    expect(find.text('Paste a key first'), findsOne);
    await _tap(tester, find.text('Environment variable'));
    await _tap(tester, buttonLabeled('Add'));
    expect(find.text('Name the variable that has the key'), findsOne);
    await tester.enterText(_field('ANTHROPIC_API_KEY'), 'BAKERY_KEY');
    await _tap(tester, buttonLabeled('Add an id'));
    await tester.enterText(_field('Model id'), 'rye-large');
    await tester.enterText(_field('Window'), 'big');
    await _tap(tester, buttonLabeled('Add'));
    expect(find.textContaining('are numbers of tokens'), findsOne);
    expect(c.asked.whereType<SaveConnectionRequest>(), isEmpty);
    await tester.enterText(_field('Window'), '200,000');
    c.says['anthropic'] = TestConnectionResponse(
      problem: 'The server has no such model or address',
      noList: true,
    );
    await _tap(tester, buttonLabeled('Add'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.key, isEmpty);
    expect(saved.connection.keyEnv, 'BAKERY_KEY');
    expect(saved.connection.typed, [
      TypedModel(id: 'rye-large', window: Int64(200000), output: Int64.ZERO),
    ]);
    expect(find.text('1 model, key from BAKERY_KEY'), findsOne);
    expect(find.text('You can still pick the ids you added'), findsOne);
    d.dispose();
  });

  testWidgets('a refused save says why and keeps what was typed', (
    tester,
  ) async {
    final c = FakeConnections()
      ..refuses = ConnectException(Code.failedPrecondition, 'keychain locked');
    final (_, d) = await _page(tester, c);
    await tester.enterText(_field('Paste your key'), _key);
    await _tap(tester, buttonLabeled('Add'));
    expect(find.text('keychain locked'), findsOne);
    await _tap(tester, buttonLabeled('Add'));
    final again = c.asked.whereType<SaveConnectionRequest>().last;
    expect(utf8.decode(again.key), _key);
    expect(find.text('Works, 12 models'), findsOne);
    d.dispose();
  });

  testWidgets('a change whose key the key store refuses shows what was saved '
      'all the same', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await _page(tester, c);
    await _tap(tester, buttonLabeled('Test').first);
    expect(find.text('Works, 12 models'), findsOne);
    await _tap(tester, find.byTooltip('More').first);
    await _tap(tester, find.text('Change…'));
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
      _field('https://api.anthropic.com'),
      'https://ovens.example',
    );
    await tester.enterText(_field('Stored, paste another to replace it'), _key);
    await _tap(tester, buttonLabeled('Save'));
    expect(find.text('keychain locked'), findsOne);
    expect(find.text('0 models, no key'), findsOne);
    expect(find.textContaining('Works'), findsNothing);
    expect(_field('Paste your key'), findsOne);
    fake.answer = c.answer;
    await _tap(tester, buttonLabeled('Save'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(utf8.decode(saved.key), _key);
    expect(find.text('12 models, key in your keychain'), findsOne);
    d.dispose();
  });

  testWidgets('Test shows its press, then the server’s own words', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await _page(tester, c);
    final held = Completer<TestConnectionResponse>();
    fake.answer = (input) =>
        input is TestConnectionRequest ? held.future : c.answer(input);
    await tester.tap(buttonLabeled('Test').first);
    await tester.pump();
    expect(find.text('Testing…'), findsOne);
    expect(
      find.text('Asking https://models.bakery.example/v1/models'),
      findsOne,
    );
    held.complete(
      TestConnectionResponse(
        problem:
            'The server refused the key: '
            'https://models.bakery.example/v1/models: no such key',
      ),
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('no such key'), findsOne);
    expect(find.textContaining('Asked'), findsNothing); // it names it itself
    d.dispose();
  });

  testWidgets('a test of the address before a change says nothing of the new '
      'one', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await _page(tester, c);
    final tests = <Completer<TestConnectionResponse>>[];
    fake.answer = (input) {
      if (input is! TestConnectionRequest) return c.answer(input);
      return (tests..add(Completer())).last.future;
    };
    Future<void> move(String address) async {
      await _tap(tester, find.byTooltip('More').first);
      await _tap(tester, find.text('Change…'));
      await tester.enterText(_field('https://api.anthropic.com'), address);
      await _tap(tester, buttonLabeled('Save'));
    }

    Future<void> answer(int test, TestConnectionResponse said) async {
      tests[test].complete(said);
      await tester.pumpAndSettle();
    }

    final works = TestConnectionResponse(models: 12);
    final fails = TestConnectionResponse(problem: 'No answer in 30s');
    // The new server fails, then the old one answers.
    await tester.tap(buttonLabeled('Test').first);
    await tester.pump();
    await move('https://ovens.example');
    expect(find.text('Asking https://ovens.example/v1/models'), findsOne);
    await answer(1, fails);
    await answer(0, works);
    expect(find.text('Asked https://ovens.example/v1/models'), findsOne);
    expect(find.text('No answer in 30s'), findsOne);
    expect(find.textContaining('Works'), findsNothing);
    // The other way round, and the old one answers while the new one is asked.
    await move('https://typo.example');
    await move('https://models.bakery.example');
    await answer(2, fails);
    expect(find.text('Testing…'), findsOne);
    await answer(3, works);
    expect(find.text('Works, 12 models'), findsOne);
    expect(find.text('No answer in 30s'), findsNothing);
    d.dispose();
  });

  testWidgets('a change keeps the name and the key, unless the server is '
      'another', (tester) async {
    final c = FakeConnections(bakeryAndGarden()..first.headers = true);
    final (_, d) = await _page(tester, c);
    await _tap(tester, find.byTooltip('More').first);
    await _tap(tester, find.text('Change…'));
    expect(find.text('Change bakery'), findsOne);
    expect(_field('Stored, paste another to replace it'), findsOne);
    final address = _field('https://api.anthropic.com');
    // The same server's other path: the key stays.
    await tester.enterText(address, 'https://models.bakery.example/api');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsNothing);
    await tester.enterText(address, 'https://ovens.example');
    await tester.pump();
    expect(find.textContaining('Paste the one for'), findsOne);
    expect(find.textContaining('extra headers'), findsOne);
    await tester.enterText(address, 'https://models.bakery.example/api');
    await _tap(tester, buttonLabeled('Save'));
    final saved = c.asked.whereType<SaveConnectionRequest>().single;
    expect(saved.add, isFalse);
    expect(saved.key, isEmpty);
    expect(saved.connection.name, 'bakery');
    d.dispose();
  });

  testWidgets('Delete says what is lost, and asks first', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await _page(tester, c);
    await _tap(tester, find.byTooltip('More').first);
    await _tap(tester, find.text('Delete…'));
    expect(find.text('Delete bakery?'), findsOne);
    expect(find.textContaining("can't go on"), findsOne);
    expect(find.textContaining('keychain too'), findsOne);
    await _tap(tester, buttonLabeled('Delete'));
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
        input is ListConnectionsRequest ? held.future : null;
    final d = await fake.connect(tester);
    d.openSettings(section: SettingsSection.connections);
    await tester.pumpWidget(themed(ConnectionsPage(d)));
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(Skeleton), findsWidgets);
    held.completeError(ConnectException(Code.internal, 'no disk'));
    await tester.pumpAndSettle();
    expect(find.text('no disk'), findsOne);
    held = Completer()..complete(c.answer(ListConnectionsRequest()));
    await _tap(tester, buttonLabeled('Try again'));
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
    const why = "Restart Nushi's daemon to set up connections.";
    expect(find.text(why), findsOne);
    expect(buttonLabeled('Add a connection'), findsNothing);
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
        final c = FakeConnections(bakeryAndGarden())
          ..says['garden'] = TestConnectionResponse(
            problem:
                "Couldn't reach the server: http://10.0.0.4:4000/v1/models: "
                'connection refused',
          );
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
        await look('list');
        await _tap(tester, buttonLabeled('Test').first);
        await _tap(tester, buttonLabeled('Test').last);
        expectTextInside(tester, size.width);
        await expectLater(
          find.byType(ConnectionsPage),
          matchesGoldenFile('goldens/connections_${sizeName}_${b.name}.png'),
        );
        await look('tested');
        await _tap(tester, find.byTooltip('More').last);
        await _tap(tester, find.text('Change…'));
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
