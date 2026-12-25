// Settings › Model providers, a provider's More options: the API it is asked
// over, and what is set for single models: chosen from those it lists, or an
// id typed by hand.

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/palette.dart';
import 'package:nushi/connections/api_field.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/model_settings.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';
import 'settings_harness.dart';

SaveConnectionRequest _saved(FakeConnections c) =>
    c.asked.whereType<SaveConnectionRequest>().last;

/// Picks [api] in the [n]th API field of the form.
Future<void> _pickApi(WidgetTester tester, int n, String api) async {
  await tapInSight(tester, find.byType(ApiField).at(n));
  await tester.tap(
    find.descendant(
      of: find.byType(MenuItemButton),
      matching: find.textContaining(api),
    ),
  );
  await tester.pumpAndSettle();
}

/// The name the [n]th API field shows.
String _api(WidgetTester tester, int n) {
  final names = tester.widget<IndexedStack>(
    find.descendant(
      of: find.byType(ApiField).at(n),
      matching: find.byType(IndexedStack),
    ),
  );
  return (names.children[names.index!] as Text).data!;
}

Future<void> _save(WidgetTester tester) =>
    tapInSight(tester, inForm(buttonLabeled('Save')));

void main() {
  setUpAll(loadFonts);

  testWidgets('an API is chosen for a provider, and left open again', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    await tapInSight(tester, find.text('More options'));
    expect(_api(tester, 0), 'Automatic');
    final field = tester.getSize(find.byType(ApiField));
    await _pickApi(tester, 0, 'Messages');
    expect(tester.getSize(find.byType(ApiField)), field);
    await _save(tester);
    expect(_saved(c).connection.api, 'messages');
    expect(_saved(c).choosesApis, isTrue);
    // Set, it stands in sight.
    await pickMore(tester, 'bakery', 'Change…');
    expect(_api(tester, 0), 'Messages');
    await _pickApi(tester, 0, 'Automatic');
    await _save(tester);
    expect(_saved(c).connection.api, isEmpty);
    d.dispose();
  });

  testWidgets('a model is chosen from those the provider lists, with search, '
      'and gets an API of its own', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    await tapInSight(tester, find.text('More options'));
    await tapInSight(tester, buttonLabeled('Choose a model'));
    final box = find.byType(PickBox<ListedModel>);
    Finder row(String s) => find.descendant(of: box, matching: find.text(s));
    expect(row('Rye Large'), findsOne);
    expect(row('rye-large-2'), findsOne);
    expect(row('spelt'), findsOne); // its id is its name: said once
    await tester.enterText(
      find.descendant(of: box, matching: find.byType(TextField)),
      'small',
    );
    await tester.pump();
    expect(row('Rye Large'), findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(box, findsNothing);
    expect(inForm(find.text('Rye Small')), findsOne);
    expect(fieldHinted('Model id'), findsNothing); // nothing to type
    await _pickApi(tester, 1, 'Chat Completions');
    await tester.enterText(fieldHinted('Window'), '64,000');
    // One that has a row isn't offered again.
    await tapInSight(tester, buttonLabeled('Choose a model'));
    expect(row('Rye Small'), findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    await _save(tester);
    expect(_saved(c).connection.typed, [
      TypedModel(
        id: 'rye-small-2',
        api: 'chat',
        window: Int64(64000),
        output: Int64.ZERO,
      ),
    ]);
    d.dispose();
  });

  testWidgets("a model without an API of its own goes by its provider's, and "
      'says so once one is chosen there', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'garden', 'Change…');
    expect(_api(tester, 1), 'Automatic');
    await _pickApi(tester, 0, 'Responses');
    expect(_api(tester, 1), 'As the provider');
    await _save(tester);
    expect(_saved(c).connection.api, 'responses');
    expect(_saved(c).connection.typed.single.api, isEmpty);
    d.dispose();
  });

  testWidgets('why no model can be chosen is said, and those just listed are '
      'offered in the form that is open', (tester) async {
    final c = FakeConnections(bakeryAndGarden())..slow.add('garden');
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'garden', 'Change…');
    Button choose() => tester.widget(buttonLabeled('Choose a model'));
    expect(choose().onPressed, isNull);
    expect(choose().tooltip, contains('being asked'));
    c.all.last.listed.addAll([
      ListedModel(id: 'tomato-large', name: 'Tomato Large'),
      ListedModel(id: 'basil', name: 'Basil'),
    ]);
    c.held.single.complete(TestConnectionResponse(models: 2));
    await tester.pumpAndSettle();
    expect(choose().onPressed, isNotNull);
    expect(inForm(find.text('Tomato Large')), findsOne);
    // Another server has others.
    await tester.enterText(
      fieldHinted('https://gateway.example.com'),
      'http://10.0.0.9:4000',
    );
    await tester.pump();
    expect(choose().onPressed, isNull);
    expect(choose().tooltip, contains('once it is saved'));
    d.dispose();
  });

  testWidgets('a provider being added has no list yet, and says when it comes; '
      'an id is typed once', (tester) async {
    final c = FakeConnections();
    final (_, d) = await providersPage(tester, c);
    await tapInSight(tester, find.text('Gateway or other server'));
    await tapInSight(tester, find.text('More options'));
    expect(buttonLabeled('Choose a model'), findsNothing);
    expect(find.textContaining('once it is added'), findsOne);
    await tester.enterText(
      fieldHinted('https://gateway.example.com'),
      'https://mill.example.com',
    );
    for (var i = 0; i < 2; i++) {
      await tapInSight(tester, buttonLabeled('Add an id'));
      await tester.enterText(fieldHinted('Model id').last, 'oat');
    }
    await tapInSight(tester, buttonLabeled('Add'));
    expect(find.text('oat is there twice.'), findsOne);
    expect(c.asked.whereType<SaveConnectionRequest>(), isEmpty);
    await tapInSight(tester, find.byTooltip('Remove oat').last);
    expect(find.byType(ModelRow), findsOne);
    await tapInSight(tester, buttonLabeled('Add'));
    expect(_saved(c).connection.typed.single.id, 'oat');
    d.dispose();
  });

  testWidgets('a provider that could not be asked is not said to list '
      'nothing', (tester) async {
    final c = FakeConnections(bakeryAndGarden())
      ..says['garden'] = failing(
        'The server refused the key',
        failure: 'key_refused',
      );
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'garden', 'Change…');
    String why() =>
        tester.widget<Button>(buttonLabeled('Choose a model')).tooltip;
    expect(why(), contains('couldn’t be listed'));
    await tapInSight(tester, inForm(buttonLabeled('Cancel')));
    c.says['garden'] = failing('Not found', failure: 'failed')..noList = true;
    await pickMore(tester, 'garden', 'Check again');
    await pickMore(tester, 'garden', 'Change…');
    expect(why(), 'The provider lists no models.');
    d.dispose();
  });

  testWidgets('a model with something set needs its id, an empty one goes', (
    tester,
  ) async {
    final c = FakeConnections(bakeryAndGarden());
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    await tapInSight(tester, find.text('More options'));
    await tapInSight(tester, buttonLabeled('Add an id'));
    for (final (set, unset) in [
      (
        () => _pickApi(tester, 1, 'Responses'),
        () => _pickApi(tester, 1, 'Automatic'),
      ),
      (
        () => tester.enterText(fieldHinted('Window'), '200000'),
        () => tester.enterText(fieldHinted('Window'), ' '),
      ),
    ]) {
      await set();
      await _save(tester);
      expect(find.textContaining('A model has no id'), findsOne);
      expect(c.asked.whereType<SaveConnectionRequest>(), isEmpty);
      await unset();
    }
    await _save(tester);
    expect(_saved(c).connection.typed, isEmpty);
    d.dispose();
  });

  testWidgets('a model that comes to have a row while the form is open gets '
      'it there, so a second save keeps it', (tester) async {
    final c = FakeConnections(bakeryAndGarden());
    final (fake, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    await tapInSight(tester, find.text('More options'));
    await tapInSight(tester, buttonLabeled('Add an id'));
    await tester.enterText(fieldHinted('Model id'), 'oat');
    // As the daemon does: another server, whose list isn't here yet, so a
    // model that only its file says more of has no list to stand in.
    fake.answer = (input) {
      if (input is! SaveConnectionRequest) return c.answer(input);
      c.all.first
        ..baseUrl = input.connection.baseUrl
        ..modelsUrl = '${input.connection.baseUrl}/v1/models'
        ..listed.clear()
        ..typed.clear()
        ..typed.addAll([TypedModel(id: 'oat'), TypedModel(id: 'rye-large-2')]);
      throw ConnectException(Code.failedPrecondition, 'keychain locked');
    };
    await tester.enterText(
      fieldHinted('https://gateway.example.com'),
      'https://ovens.example',
    );
    await _save(tester);
    expect(find.text('keychain locked'), findsOne);
    expect(find.byType(ModelRow), findsNWidgets(2));
    fake.answer = c.answer;
    await _save(tester);
    expect(
      [for (final m in _saved(c).connection.typed) m.id],
      ['oat', 'rye-large-2'],
    );
    d.dispose();
  });

  testWidgets('a screen reader hears what each field is and of which model', (
    tester,
  ) async {
    final semantics = tester.ensureSemantics();
    final c = FakeConnections([
      bakeryAndGarden().first
        ..typed.addAll([
          TypedModel(id: 'rye-large-2', api: 'messages'),
          TypedModel(id: 'oat', window: Int64(200000), output: Int64(32000)),
        ]),
    ]);
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'bakery', 'Change…');
    String label(Finder f) => tester
        .getSemantics(
          find.descendant(of: f, matching: find.byType(EditableText)),
        )
        .label;
    expect(label(fieldHinted('https://gateway.example.com')), 'Address');
    expect(label(fieldHinted('Model id')), 'Model id');
    expect(label(fieldHinted('Window').last), 'Window of oat');
    expect(label(fieldHinted('Longest reply').last), 'Longest reply of oat');
    expect(find.byTooltip('API of Rye Large'), findsOne);
    expect(find.byTooltip('API of oat'), findsOne);
    await tester.enterText(fieldHinted('Model id'), 'oat-fine');
    await tester.pump();
    expect(label(fieldHinted('Window').last), 'Window of oat-fine');
    d.dispose();
    semantics.dispose();
  });

  for (final (sizeName, size) in const [
    ('wide', Size(1700, 1000)),
    ('narrow', Size(720, 1000)),
  ]) {
    for (final b in Brightness.values) {
      renderTest('looks: $sizeName, ${b.name}', (tester) async {
        final fake = settingsFake();
        final c = FakeConnections([
          Connection(
            name: 'openai',
            baseUrl: 'https://api.openai.com',
            modelsUrl: 'https://api.openai.com/v1/models',
            hasKey: true,
            models: 12,
          ),
          bakeryAndGarden().first
            ..typed.addAll([
              TypedModel(id: 'rye-large-2', api: 'messages'),
              TypedModel(
                id: 'oat-fine',
                window: Int64(200000),
                output: Int64(32000),
              ),
            ]),
        ]);
        fake.answer = c.over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'providers_${state}_${sizeName}_${b.name}',
        );
        await look('two');
        await pickMore(tester, 'bakery', 'Change…');
        await tester.ensureVisible(find.byType(ConnectionForm));
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await look('models');
        await tapInSight(tester, find.byType(ApiField).at(0));
        await look('api_menu');
        await tester.tap(find.textContaining('Finds the one that works'));
        await tester.pumpAndSettle();
        await tapInSight(tester, buttonLabeled('Choose a model'));
        await look('model_picker');
        await tester.sendKeyEvent(LogicalKeyboardKey.escape);
        await tester.pumpAndSettle();
        await tapInSight(tester, buttonLabeled('Add an id'));
        await tester.enterText(fieldHinted('Window').last, '64000');
        await _save(tester);
        expectTextInside(tester, size.width);
        await look('no_id');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
