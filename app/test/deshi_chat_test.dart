// A chat with Deshi, whose models come from the user's connections: nothing
// goes out before a model is picked, the models beside their connection's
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
import 'package:nushi/motion/motion.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/settings/settings.dart' show recentModels;
import 'package:nushi/window/place.dart';

import 'connections_fixture.dart' show fieldHinted;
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

/// Efforts that nobody confirmed for the picked model.
ConfigOption _effort() => ConfigOption(
  id: 'effort',
  category: 'thought_level',
  name: 'Effort',
  current: 'high',
  note: 'Not confirmed for this model.',
  noteMore: 'Deshi tries lower levels before using the server’s default.',
  values: [
    for (final (v, n) in [
      ('default', 'Server’s default'),
      ('low', 'Low'),
      ('medium', 'Medium'),
      ('high', 'High'),
    ])
      ConfigValue(value: v, name: n),
  ],
);

/// [_model] with a Rye Large of the garden's too.
ConfigOption _twice(String current) => _model(current)
  ..values.add(
    ConfigValue(value: 'garden/rye', name: 'Rye Large', group: 'garden'),
  );

/// The pill of the model and the effort, as it reads.
String _pill(WidgetTester tester) => tester
    .widget<Text>(
      find
          .descendant(of: find.byType(MenuField), matching: find.byType(Text))
          .first,
    )
    .textSpan!
    .toPlainText();

final Chat _chat = chat('c', 'deshi', 'Loaf timers');

/// A daemon with Deshi's chat 'c', its [model] and [items]; a pick of a
/// model holds, as in the daemon.
FakeDaemon _fake(
  ConfigOption model, {
  List<Item> items = const [],
  ConfigOption? effort,
}) {
  final fake = FakeDaemon([_chat]);
  var seq = 0;
  fake.answer = (input) {
    if (input case SetConfigOptionRequest(:final value)) {
      model.current = value;
      fake.send(
        EventsResponse(
          chatId: 'c',
          seq: Int64(++seq),
          config: ChatConfig(options: [model.deepCopy(), ?effort]),
        ),
      );
    }
    return input is GetChatRequest
        ? GetChatResponse(
            chat: _chat,
            items: items,
            config: [model.deepCopy(), ?effort],
          )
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

/// A model that moved to another API, and one that no API is left for.
final List<Item> _overOtherApis = [
  userSays('u', 'Wrap the events'),
  agentSays('a', 'Wrapped.'),
  Item(
    id: 'm',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'agent_notice',
    text:
        "The server doesn't take rye-large over Responses. The model is asked "
        'over Chat Completions from now on.',
  ),
  userSays('u2', 'Now the timers'),
  Item(
    id: 'n',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'turn_failed',
    text:
        'The turn failed: the server has no such model or address: no route. '
        'Tried Responses, Messages and Chat Completions. If you know which API '
        'the server has for this model, choose it under Model providers.',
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

  testWidgets('quick picks keep recency and align the providers, and digits '
      'pick in that order', (tester) async {
    recentModels.value = ['garden/tomato-large', 'bakery/rye-small'];
    addTearDown(() => recentModels.value = []);
    final fake = _fake(_model('bakery/rye-small'));
    final d = await openApp(tester, fake);
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    Offset first(String s) => tester.getTopLeft(
      find.descendant(of: find.byType(ListView), matching: find.text(s)).first,
    );
    expect(first('garden').dx, first('bakery').dx);
    expect(first('tomato-large').dy, lessThan(first('Rye Small').dy));
    expect(first('garden').dy, lessThan(first('bakery').dy));
    expect(find.text('Browse by provider'), findsOne);
    expect(find.text('More models'), findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.digit1, character: '1');
    await tester.pumpAndSettle();
    expect(
      fake.calls.whereType<SetConfigOptionRequest>().single.value,
      'garden/tomato-large',
    );
    await tester.pump(Waits.handover);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets(
    'the pill keeps the provider visible for unique and shared names',
    (tester) async {
      final fake = _fake(_twice('bakery/rye-large'), effort: _effort());
      final d = await openApp(tester, fake);
      expect(_pill(tester), 'Rye Large, bakery  High');
      await tester.tap(find.byType(MenuField).first);
      await tester.pumpAndSettle();
      await tester.tap(find.text('tomato-large'));
      await tester.pumpAndSettle();
      expect(_pill(tester), 'tomato-large, garden  High');
      await tester.pump(const Duration(seconds: 1)); // the pick's pill
      await closeView(tester, d);
    },
    variant: onMac,
  );

  testWidgets('model IDs wait for a full second of hover', (tester) async {
    final d = await openApp(tester, _fake(_model('bakery/rye-small')));
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('bakery').last);
    await tester.pumpAndSettle();

    final mouse = await addMouse(tester);
    await mouse.moveTo(tester.getCenter(find.text('Rye Large')));
    final id = find.text('bakery/rye-large', findRichText: true);
    await tester.pump(const Duration(milliseconds: 900));
    expect(id, findsNothing);
    await tester.pump(const Duration(milliseconds: 100));
    await tester.pumpAndSettle();
    expect(id, findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('browse and back stay in the menu without making a pick', (
    tester,
  ) async {
    final fake = _fake(_twice('bakery/rye-small'));
    final d = await openApp(tester, fake);
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('garden').last);
    await tester.pumpAndSettle();
    expect(find.byTooltip('bakery/rye-small'), findsNothing);
    expect(find.text('Rye Large'), findsOne);
    expect(fake.calls.whereType<SetConfigOptionRequest>(), isEmpty);
    await tester.tap(find.byTooltip('Back to quick picks'));
    await tester.pumpAndSettle();
    expect(find.text('Rye Large'), findsNWidgets(2));
    await tester.tap(find.text('garden').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Rye Large'));
    await tester.pumpAndSettle();
    expect(_pill(tester), 'Rye Large, garden');
    expect(recentModels.value.first, 'garden/rye');
    await tester.pump(Waits.handover);
    await closeView(tester, d);
  }, variant: onMac);

  for (final hover in [false, true]) {
    testWidgets('quick pick shortcuts return after '
        '${hover ? 'hovering Effort' : 'clearing a clicked search'}', (
      tester,
    ) async {
      final fake = _fake(_twice('bakery/rye-large'), effort: _effort());
      final d = await openApp(tester, fake);
      await tester.tap(find.byType(MenuField).first);
      await tester.pumpAndSettle();
      if (hover) {
        final mouse = await addMouse(tester);
        await mouse.moveTo(tester.getCenter(find.text('Effort')));
        await tester.pumpAndSettle();
        expect(find.text('Low'), findsOne);
      } else {
        final field = fieldHinted('Search models or providers');
        await tester.tap(field);
        await tester.pumpAndSettle();
        await tester.sendKeyEvent(LogicalKeyboardKey.digit2, character: '2');
        expect(fake.calls.whereType<SetConfigOptionRequest>(), isEmpty);
        await tester.enterText(field, '2');
        await tester.pumpAndSettle();
        await tester.tap(find.byTooltip('Clear search'));
        await tester.pumpAndSettle();
      }
      await tester.sendKeyEvent(LogicalKeyboardKey.digit2, character: '2');
      await tester.pumpAndSettle();
      expect(
        fake.calls.whereType<SetConfigOptionRequest>().single.value,
        'bakery/rye-small',
      );
      await tester.pump(Waits.handover);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('the same filter searches providers, names and full IDs, '
      'and Enter picks the exact value', (tester) async {
    final many = _model('bakery/rye-large')
      ..values.addAll([
        for (var i = 0; i < 42; i++)
          ConfigValue(value: 'mill/code-$i', name: 'Oat $i', group: 'mill'),
      ]);
    final fake = _fake(many);
    final d = await openApp(tester, fake);
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    final field = fieldHinted('Search models or providers');
    final y = tester.getTopLeft(field).dy;
    await tester.enterText(field, 'mill oat 41');
    await tester.pumpAndSettle();
    expect(find.text('Oat 41'), findsOne);
    expect(find.text('mill'), findsOne);
    expect(tester.getTopLeft(field).dy, y);
    await tester.enterText(field, 'missing');
    await tester.pumpAndSettle();
    expect(find.text('No match'), findsOne);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Quick picks'), findsOne);
    // The next keys can arrive before the new results have been drawn.
    tester.testTextInput.enterText('mill/code-3');
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(
      fake.calls.whereType<SetConfigOptionRequest>().single.value,
      'mill/code-30',
    );
    await tester.pump(Waits.handover);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('efforts that nobody confirmed say so under them, and take no '
      'press', (tester) async {
    final d = await openApp(
      tester,
      _fake(_model('bakery/rye-large'), effort: _effort()),
    );
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    expect(find.text('Not confirmed for this model.'), findsNothing);
    await tester.tap(find.text('Effort'));
    await tester.pumpAndSettle();
    final note = find.text('Not confirmed for this model.');
    final last = find.widgetWithText(MenuItemButton, 'High');
    expect(
      tester.getTopLeft(note).dy,
      greaterThanOrEqualTo(tester.getBottomLeft(last).dy),
    );
    expect(find.textContaining('tries lower levels'), findsOne);
    expect(
      find.ancestor(of: note, matching: find.byType(MenuItemButton)),
      findsNothing,
    );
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
    await tester.tap(find.text('Add a model provider…'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.connections);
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
  for (final b in Brightness.values) {
    renderTest('looks, the effort menu on the phone, ${b.name}', (
      tester,
    ) async {
      final fake = _fake(
        _twice('bakery/rye-large'),
        items: [userSays('u', 'Wrap the events'), agentSays('a', 'Wrapped.')],
        effort: _effort(),
      );
      final phone = await startPhone(tester, fake, still: true, brightness: b);
      await tester.tap(find.text('Loaf timers'));
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'model_phone_${b.name}');
      await tester.tap(find.byType(MenuField).first);
      await frames(tester, 12);
      await render(
        tester,
        find.byType(PhoneApp),
        'quick_picks_phone_${b.name}',
      );
      await tester.tap(find.text('Effort'));
      await frames(tester, 12);
      expectTextInside(tester, 390);
      await render(tester, find.byType(PhoneApp), 'effort_phone_${b.name}');
      await endPhone(tester, phone);
    });
  }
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
      renderTest('looks, the model and its efforts, $sizeName, ${b.name}', (
        tester,
      ) async {
        for (final (name, model) in [
          ('named_once', _model('bakery/rye-large')),
          ('named_twice', _twice('bakery/rye-large')),
        ]) {
          final fake = _fake(model, effort: _effort());
          final d = await openApp(tester, fake, size: size, brightness: b);
          await render(
            tester,
            find.byType(NushiApp),
            'model_${name}_${sizeName}_${b.name}',
          );
          await tester.tap(find.byType(MenuField).first);
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'quick_picks_${name}_${sizeName}_${b.name}',
          );
          await tester.tap(find.text('Effort'));
          await tester.pumpAndSettle();
          expectTextInside(tester, size.width);
          await render(
            tester,
            find.byType(NushiApp),
            'effort_${name}_${sizeName}_${b.name}',
          );
          await closeView(tester, d);
        }
      }, variant: onMac);
      renderTest('looks, over other APIs, $sizeName, ${b.name}', (
        tester,
      ) async {
        final fake = _fake(_model('bakery/rye-large'), items: _overOtherApis);
        final d = await openApp(tester, fake, size: size, brightness: b);
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(NushiApp),
          'deshi_apis_${sizeName}_${b.name}',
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
