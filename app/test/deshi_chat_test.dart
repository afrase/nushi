// A chat with Deshi, whose models come from the user's connections: nothing
// goes out before a model is picked, the models under their connection's
// name, and the way to Settings › Model providers from where it is missed.
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/composer/pickers.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart' show recentModels;
import 'package:nushi/window/place.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const _models = [
  ('bakery', 'rye-large', 'Rye Large'),
  ('bakery', 'rye-small', 'Rye Small'),
  ('garden', 'tomato-large', 'tomato-large'),
];

ConfigOption _model(String current, {bool none = false}) => ConfigOption(
  id: 'model',
  category: 'model',
  name: 'Model',
  current: current,
  values: [
    if (!none)
      for (final (group, id, name) in _models)
        ConfigValue(value: '$group/$id', name: name, group: group),
  ],
);

final Chat _chat = chat('c', 'deshi', 'Loaf timers');

/// A daemon with Deshi's chat 'c', its [model] and [items]; a pick of a
/// model holds, as in the daemon.
FakeDaemon _fake(ConfigOption model, {List<Item> items = const []}) {
  final fake = FakeDaemon([_chat]);
  var seq = 0;
  fake.answer = (input) {
    if (input case SetConfigOptionRequest(:final value)) {
      model.current = value;
      fake.send(
        EventsResponse(
          chatId: 'c',
          seq: Int64(++seq),
          config: ChatConfig(options: [model.deepCopy()]),
        ),
      );
    }
    return input is GetChatRequest
        ? GetChatResponse(chat: _chat, items: items, config: [model.deepCopy()])
        : null;
  };
  return fake;
}

final Finder _box = find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

List<SendPromptRequest> _sent(FakeDaemon fake) =>
    fake.calls.whereType<SendPromptRequest>().toList();

/// What a turn that failed over its key ends with (docs/facts/deshi.md).
final List<Item> _refused = [
  userSays('u', 'Wrap the events'),
  Item(
    id: 'n',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'turn_failed',
    text: 'The turn failed: bakery refused the key: no such key',
    options: [Option(id: 'connections', name: 'Model providers')],
  ),
];

/// What a /compact ends with whose summary failed over the key.
final List<Item> _notSummedUp = [
  userSays('u', 'Wrap the events'),
  agentSays('a', 'Wrapped.'),
  Item(
    id: 'n',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'turn_failed',
    text: 'The turn failed: the server refused the key: no such key',
    tooLong: true,
    options: [Option(id: 'connections', name: 'Model providers')],
  ),
];

void main() {
  setUpAll(loadFonts);

  testWidgets('without a model the box and the pill say to pick one, and Enter '
      'opens the models and keeps the message', (tester) async {
    final fake = _fake(_model(''));
    final d = await openApp(tester, fake);
    expect(find.text(pickAModel), findsNWidgets(2)); // the hint, the pill
    await tester.enterText(_box, 'Bake a loaf');
    await tester.pump();
    expect(find.byTooltip('Pick a model first'), findsOne);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(_sent(fake), isEmpty);
    expect(find.text('Rye Large'), findsOne);
    await tester.tap(find.text('Rye Large'));
    await tester.pumpAndSettle();
    expect(find.text(pickAModel), findsNothing);
    expect(find.text('Bake a loaf'), findsOne);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(_sent(fake).single.text, 'Bake a loaf');
    await tester.pump(const Duration(seconds: 1)); // the pick's pill
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the models stand under their connection, each named once, and '
      'the way to the connections last', (tester) async {
    recentModels.value = ['garden/tomato-large', 'bakery/rye-small'];
    addTearDown(() => recentModels.value = []);
    final d = await openApp(tester, _fake(_model('bakery/rye-small')));
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    double y(String s) => tester.getTopLeft(find.text(s).last).dy;
    expect(find.text('bakery'), findsOne);
    expect(find.text('garden'), findsOne);
    final rows = [
      'bakery',
      'Rye Small',
      'garden',
      'tomato-large',
      'Model providers…',
    ].map(y).toList();
    expect(rows, [...rows]..sort());
    await tester.tap(find.text('Model providers…'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.connections);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with no models at all, the menu says so and leads there', (
    tester,
  ) async {
    final fake = _fake(_model('', none: true));
    final d = await openApp(tester, fake);
    await tester.enterText(_box, 'Bake a loaf');
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(find.text('No models yet'), findsOne);
    expect(find.text('Model providers…'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a turn that failed over its key leads to the connections, '
      'beside Try again', (tester) async {
    final d = await openApp(
      tester,
      _fake(_model('bakery/rye-large'), items: _refused),
    );
    expect(buttonLabeled('Try again'), findsOne);
    await tester.tap(buttonLabeled('Model providers…'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.connections);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a /compact that did not begin leads there too', (tester) async {
    final d = await openApp(
      tester,
      _fake(
        _model('bakery/rye-large'),
        items: [
          Item(
            id: 'n',
            kind: ItemKind.ITEM_KIND_NOTICE,
            status: 'error',
            text: 'Couldn’t compact the chat: the connection "bakery" is gone',
            options: [Option(id: 'connections', name: 'Model providers')],
          ),
        ],
      ),
    );
    expect(buttonLabeled('Try again'), findsNothing);
    expect(find.text('Deshi has none'), findsOne); // the panel's MCP servers
    await tester.tap(buttonLabeled('Model providers…'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.connections);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a summary that failed over the key can also go without the '
      'model', (tester) async {
    final fake = _fake(_model('bakery/rye-large'), items: _notSummedUp);
    final d = await openApp(tester, fake);
    expect(buttonLabeled('Model providers…'), findsOne);
    expect(buttonLabeled('Continue'), findsOne);
    await tester.tap(buttonLabeled('Compact without the model'));
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<CompactWithoutModelRequest>(), hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the phone, which cannot change them, has no way there, and '
      'sends nothing without a model either', (tester) async {
    final fake = _fake(_model(''), items: _refused);
    final phone = await startPhone(tester, fake, still: true);
    await tester.tap(find.text('Loaf timers'));
    await tester.pumpAndSettle();
    expect(find.text('Model providers…'), findsNothing);
    await tester.enterText(_box, 'Bake a loaf');
    await frames(tester, 4);
    await tester.tap(find.byTooltip('Pick a model first'));
    await frames(tester, 12);
    expect(_sent(fake), isEmpty);
    expect(find.text('Rye Large'), findsOne);
    expect(find.text('Model providers…'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a chat that could not start leads to Settings on the Mac, and '
      'on the phone says why alone', (tester) async {
    const why = 'No model provider yet. Add one in Settings › Model providers';
    FakeDaemon fake() => _fake(
      _model('bakery/rye-large'),
      items: [
        Item(
          id: 'n',
          kind: ItemKind.ITEM_KIND_NOTICE,
          status: 'not_ready',
          text: why,
        ),
      ],
    );
    final d = await openApp(tester, fake());
    await tester.tap(buttonLabeled('Model providers…'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.connections);
    await closeView(tester, d);

    final phone = await startPhone(tester, fake(), still: true);
    await tester.tap(find.text('Loaf timers'));
    await tester.pumpAndSettle();
    expect(find.text(why), findsOne);
    expect(find.text('Model providers…'), findsNothing);
    await endPhone(tester, phone);
  }, variant: onMac);

  // To look at (make renders).
  for (final (sizeName, size) in const [
    ('wide', Size(1700, 900)),
    ('narrow', Size(720, 900)),
  ]) {
    for (final b in Brightness.values) {
      renderTest('looks, $sizeName, ${b.name}', (tester) async {
        final fake = _fake(_model(''), items: _refused);
        final d = await openApp(tester, fake, size: size, brightness: b);
        await tester.enterText(_box, 'Bake a loaf');
        await tester.sendKeyEvent(LogicalKeyboardKey.enter);
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(NushiApp),
          'deshi_chat_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
      renderTest('looks, not summed up, $sizeName, ${b.name}', (tester) async {
        final fake = _fake(_model('bakery/rye-large'), items: _notSummedUp);
        final d = await openApp(tester, fake, size: size, brightness: b);
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(NushiApp),
          'deshi_not_summed_up_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}
