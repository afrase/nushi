// Settings › Model providers asks every provider as it opens: what each row
// says then, and an answer that comes late, after the page is gone, of an
// address that changed or of a provider that was deleted meanwhile.
import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter/semantics.dart' show SemanticsNode;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

final _works = TestConnectionResponse(models: 12);
final TestConnectionResponse _fails = failing('No answer in 30s');

Rect _row(WidgetTester tester, String provider) =>
    tester.getRect(find.byKey(ValueKey('connection-$provider')));

void main() {
  setUpAll(loadFonts);

  testWidgets('opening the page asks each once, side by side, and a slow one '
      'holds up nothing', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (_, d) = await providersPage(tester, c);
    expect(c.tested, ['bakery', 'garden']);
    // The list just read the shell's environment: not once more for each.
    expect(
      c.asked.whereType<TestConnectionRequest>().every(
        (r) => r.recentEnvironment,
      ),
      isTrue,
    );
    // What was known shows meanwhile.
    expect(find.text('models.bakery.example'), findsOne);
    expect(find.text(', 12 models'), findsOne);
    expect(saying('bakery', null), findsOne);
    final before = (_row(tester, 'bakery'), _row(tester, 'garden'));
    c.held[1].complete(TestConnectionResponse(models: 3));
    await tester.pumpAndSettle();
    expect(saying('bakery', null), findsOne);
    expect(saying('garden', .connected), findsOne);
    expect(find.text(', 3 models'), findsOne);
    c.held[0].complete(_works);
    await tester.pumpAndSettle();
    expect(saying('bakery', .connected), findsOne);
    expect((_row(tester, 'bakery'), _row(tester, 'garden')), before);
    expect(c.tested, hasLength(2));
    d.dispose();
  });

  testWidgets('a screen reader has each provider as one thing, with its own '
      'buttons', (tester) async {
    final semantics = tester.ensureSemantics();
    final c = FakeConnections(bakeryAndGarden())
      ..says['garden'] = failing('The oven is cold');
    final (_, d) = await providersPage(tester, c);
    (String, String) heard(String provider) {
      final node = tester.getSemantics(find.text(provider));
      final inside = <String>[];
      bool collect(SemanticsNode n) {
        if (n.label.isNotEmpty) inside.add(n.label);
        if (n.tooltip.isNotEmpty) inside.add(n.tooltip);
        n.visitChildren(collect);
        return true;
      }

      node.visitChildren(collect);
      return (node.label.replaceAll('\n', ' '), inside.join(' '));
    }

    expect(heard('bakery'), (
      'bakery models.bakery.example , 12 models Connected',
      'Edit More',
    ));
    expect(heard('garden'), (
      "garden 10.0.0.4:4000 , 1 model Can't connect The oven is cold "
          'Check that the server runs and that its address is right, then '
          'choose Check again.',
      'Edit More',
    ));
    d.dispose();
    semantics.dispose();
  });

  testWidgets('Check again shows its press, and the server’s words stay until '
      'it has answered', (tester) async {
    final c = FakeConnections(bakeryAndGarden())
      ..says['bakery'] = failing(
        'The server refused the key: no such key',
        failure: 'key_refused',
      );
    final (_, d) = await providersPage(tester, c);
    expect(saying('bakery', .keyRefused), findsOne);
    expect(find.textContaining('no such key'), findsOne);
    expect(find.text('Choose Edit to paste another key.'), findsOne);
    final before = _row(tester, 'bakery');
    c.says.clear();
    // Both controls are in view. pickMore's ensureVisible scrolls even a
    // visible row to the top when the Instructions below it are tall enough.
    await tester.tap(find.byKey(const ValueKey('provider-more-bakery')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Check again'));
    await tester.pumpAndSettle();
    // The answer is there at once, but a press is seen to do something.
    expect(saying('bakery', null), findsOne);
    expect(find.textContaining('no such key'), findsOne);
    expect(_row(tester, 'bakery'), before);
    await tester.pump(Waits.refreshShown);
    await tester.pumpAndSettle();
    expect(saying('bakery', .connected), findsOne);
    expect(find.textContaining('no such key'), findsNothing);
    expect(c.tested, ['bakery', 'garden', 'bakery']);
    // It may just have been set: the shell's environment is read anew.
    expect((c.asked.last as TestConnectionRequest).recentEnvironment, isFalse);
    d.dispose();
  });

  testWidgets('a check that fails leaves the count of the models that chats '
      'still offer', (tester) async {
    // Listed before it was ever asked, so the list knows of none.
    final c = FakeConnections([bakeryAndGarden().first..models = 0]);
    final (_, d) = await providersPage(tester, c);
    expect(find.text(', 12 models'), findsOne);
    c.says['bakery'] = _fails;
    await pickMore(tester, 'bakery', 'Check again');
    await tester.pump(Waits.refreshShown);
    await tester.pumpAndSettle();
    expect(saying('bakery', .cantConnect), findsOne);
    expect(find.text(', 12 models'), findsOne);
    d.dispose();
  });

  testWidgets('an answer after the page is gone is there when it opens again, '
      'and one still on its way is not asked for twice', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (_, d) = await providersPage(tester, c);
    d.closeSettings();
    await tester.pumpAndSettle();
    c.held[0].complete(_fails);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    d.openSettings(section: SettingsSection.connections);
    await tester.pumpAndSettle();
    expect(c.tested, ['bakery', 'garden', 'bakery']);
    expect(saying('bakery', null), findsOne);
    expect(find.text('No answer in 30s'), findsOne);
    c.held[1].complete(_works);
    c.held[2].complete(_works);
    await tester.pumpAndSettle();
    expect(saying('garden', .connected), findsOne);
    expect(saying('bakery', .connected), findsOne);
    expect(find.text('No answer in 30s'), findsNothing);
    d.dispose();
  });

  testWidgets('an answer of the address before a change says nothing of the '
      'new one', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (_, d) = await providersPage(tester, c);
    Future<void> move(String address) async {
      await editProvider(tester, 'bakery');
      await tester.enterText(
        fieldHinted('https://gateway.example.com'),
        address,
      );
      await tapInSight(tester, inForm(buttonLabeled('Save')));
    }

    // The new server fails, then the old one answers.
    await move('https://ovens.example');
    expect(c.tested, ['bakery', 'garden', 'bakery']);
    expect(find.text('ovens.example'), findsOne);
    c.held[2].complete(_fails);
    c.held[0].complete(_works);
    await tester.pumpAndSettle();
    expect(saying('bakery', .cantConnect), findsOne);
    expect(find.text('No answer in 30s'), findsOne);
    // The other way round: the old one's comes while the new one is asked.
    await move('https://typo.example');
    await move('https://models.bakery.example');
    c.held[3].complete(_fails);
    await tester.pumpAndSettle();
    expect(saying('bakery', null), findsOne);
    c.held[4].complete(_works);
    await tester.pumpAndSettle();
    expect(saying('bakery', .connected), findsOne);
    expect(find.text('No answer in 30s'), findsNothing);
    d.dispose();
  });

  testWidgets('one deleted while it is checked is gone, whatever its check '
      'says then', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Delete…');
    await tapInSight(tester, buttonLabeled('Delete'));
    expect(find.text('bakery'), findsNothing);
    c.held[0].completeError(
      ConnectException(Code.failedPrecondition, 'It was changed'),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ProviderRow), findsOne);
    expect(find.textContaining('It was changed'), findsNothing);
    // Another of its name starts with nothing known.
    expect(ProviderChecks.of(d).found(bakeryAndGarden().first), isNull);
    d.dispose();
  });

  testWidgets('one deleted goes at once, and stays gone when the list then '
      "can't be read", (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await providersPage(tester, c);
    final list = Completer<Object?>();
    fake.answer = (input) =>
        input is ListConnectionsRequest ? list.future : c.answer(input);
    await pickMore(tester, 'bakery', 'Delete…');
    await tapInSight(tester, buttonLabeled('Delete'));
    expect(find.text('bakery'), findsNothing);
    // The delete is over, so nothing says it still runs.
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Deleting bakery…'), findsNothing);
    list.completeError(ConnectException(Code.internal, 'no disk'));
    await tester.pumpAndSettle();
    expect(find.text('no disk'), findsOne);
    expect(find.byType(ProviderRow), findsOne);
    expect(find.text('garden'), findsOne);
    // Nor is it back while the page, opened again, reads the list.
    fake.answer = (input) => input is ListConnectionsRequest
        ? Completer<Object?>().future
        : c.answer(input);
    d.closeSettings();
    await tester.pumpAndSettle();
    d.openSettings(section: SettingsSection.connections);
    await tester.pumpAndSettle();
    expect(find.byType(ProviderRow), findsOne);
    expect(find.text('garden'), findsOne);
    d.dispose();
  });

  testWidgets('a delete that is refused leaves it, asked anew', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (fake, d) = await providersPage(tester, c);
    fake.answer = (input) => input is DeleteConnectionRequest
        ? throw ConnectException(Code.failedPrecondition, 'keychain locked')
        : c.answer(input);
    await pickMore(tester, 'bakery', 'Delete…');
    await tapInSight(tester, buttonLabeled('Delete'));
    expect(find.textContaining('keychain locked'), findsOne);
    expect(c.tested, ['bakery', 'garden', 'bakery']);
    c.held[2].complete(_works);
    await tester.pumpAndSettle();
    expect(saying('bakery', .connected), findsOne);
    await tester.pump(const Duration(seconds: 9)); // the toast
    d.dispose();
  });

  testWidgets('a daemon that went away says nothing of a server, which is '
      'asked once it is back', (tester) async {
    final c = FakeConnections([bakeryAndGarden().first])..hold = true;
    final (fake, d) = await providersPage(tester, c);
    fake.down = true;
    await d.ping();
    c.held[0].completeError(ConnectException(Code.unavailable, 'gone'));
    await tester.pumpAndSettle();
    expect(saying('bakery', .notChecked), findsOne);
    expect(find.textContaining('gone'), findsNothing);
    c.hold = false;
    fake.down = false;
    await d.ping();
    await tester.pumpAndSettle();
    expect(c.tested, ['bakery', 'bakery']);
    expect(saying('bakery', .connected), findsOne);
    d.dispose();
  });

  testWidgets('one the daemon has no more goes from the page', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..hold = true;
    final (_, d) = await providersPage(tester, c);
    c.all = [c.all.last];
    c.held[0].completeError(
      ConnectException(Code.failedPrecondition, 'There is no bakery'),
    );
    await tester.pumpAndSettle();
    expect(find.text('bakery'), findsNothing);
    expect(find.text('garden'), findsOne);
    d.dispose();
  });

  test('each answer in a word, and what to do about it', () {
    final [stored, variable] = bakeryAndGarden();
    final none = stored.deepCopy()..hasKey = false;
    final vendor = Connection(name: 'anthropic', hasKey: true);
    void check(
      Connection c,
      TestConnectionResponse said,
      ProviderState state,
      String advice,
    ) {
      final found = Found(c.modelsUrl, said: said);
      expect(found.stateOf(c), state);
      expect(found.adviceFor(c), advice);
    }

    final refused = failing('Refused', failure: 'key_refused');
    final noKey = failing('No key', failure: 'no_key');
    check(stored, _works, .connected, '');
    check(stored, refused, .keyRefused, 'Choose Edit to paste another key.');
    check(
      variable,
      refused,
      .keyRefused,
      'Check the key in GARDEN_KEY, or choose Edit to paste one.',
    );
    // It was sent none.
    check(none, refused, .noKey, 'Choose Edit to paste a key.');
    check(
      variable,
      noKey,
      .noKey,
      'Set GARDEN_KEY for your login shell, or choose Edit to paste a key.',
    );
    check(
      stored,
      noKey,
      .noKey,
      'Unlock your keychain, then choose Check again.',
    );
    check(
      vendor,
      _fails,
      .cantConnect,
      'Check your network, then choose Check again.',
    );
    check(
      stored,
      failing('Overloaded', failure: 'busy'),
      .busy,
      'Wait a little, then choose Check again.',
    );
    // Waiting mends neither of these.
    final spent = failing('The credit is used up', failure: 'failed');
    check(vendor, spent, .notWorking, 'Fix that, then choose Check again.');
    check(
      stored,
      failing('Something is wrong in the request', failure: 'failed'),
      .notWorking,
      'Fix that, or its address if it is wrong, then choose Check again.',
    );
    check(
      stored,
      TestConnectionResponse(),
      .noModels,
      'If its address is right, choose Edit and add the ids of its models.',
    );
    check(
      variable,
      failing('Nothing there', failure: 'failed')..noList = true,
      .noModels,
      'You can still pick the models you added.',
    );
    // An older daemon doesn't say the kind.
    expect(
      Found('', said: failing('Refused', failure: '')).stateOf(stored),
      ProviderState.cantConnect,
    );
  });
}
