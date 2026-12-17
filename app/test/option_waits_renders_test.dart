import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show MenuField;
import 'package:nushi/daemon/daemon.dart' show Daemon;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/text/clock.dart';

import 'composer_fixture.dart' show composerBox;
import 'fake_daemon.dart';
import 'harness.dart';

// Pictures of an option's change that waits for the agent (ADR 0060):
// the effort waiting in its pill, Ultracode waiting after ⋯, the menu
// open on the waiting value, and the notice of one that failed once set.
// Only drawn (make renders).

final _running = ChatStatus(
  busy: true,
  started: Int64(clock().millisecondsSinceEpoch),
);

List<ConfigOption> _options({
  String effort = 'low',
  String effortNext = '',
  String ultracode = 'false',
  String ultracodeNext = '',
}) => [
  ConfigOption(
    id: 'mode',
    category: 'mode',
    name: 'Mode',
    current: 'auto',
    values: [
      ConfigValue(value: 'default', name: 'Ask before edits'),
      ConfigValue(value: 'auto', name: 'Edit automatically'),
    ],
  ),
  ConfigOption(
    id: 'model',
    category: 'model',
    name: 'Model',
    current: 'opus',
    values: [
      ConfigValue(value: 'opus', name: 'Opus 5.5'),
      ConfigValue(value: 'sonnet', name: 'Sonnet 5'),
    ],
  ),
  ConfigOption(
    id: 'effort',
    category: 'thought_level',
    name: 'Effort',
    current: effort,
    pending: effortNext,
    values: [
      for (final (v, n) in [
        ('low', 'Low'),
        ('medium', 'Medium'),
        ('high', 'High'),
      ])
        ConfigValue(value: v, name: n),
    ],
  ),
  ConfigOption(
    id: 'nushi:ultracode',
    name: 'Ultracode',
    category: 'ultracode',
    type: 'boolean',
    current: ultracode,
    pending: ultracodeNext,
    description: 'Standing multi-agent workflows on every task',
  ),
];

/// The Mac's window on chat c, its agent at work or not, with [config]
/// and [items].
Future<Daemon> _mac(
  WidgetTester tester,
  Brightness b,
  double width,
  List<ConfigOption> config, {
  ChatStatus? status,
  List<Item> items = const [],
}) async {
  final st = status ?? _running;
  final c = chat('c', 'claude', 'Bake the sourdough', status: st);
  final fake = FakeDaemon([c])
    ..chatItems['c'] = items
    ..answer = (input) => switch (input) {
      GetChatRequest(chatId: 'c') => GetChatResponse(
        chat: c,
        status: st,
        config: config,
        items: items,
      ),
      _ => null,
    };
  final d = await openApp(tester, fake, size: Size(width, 900), brightness: b);
  fake.emit(EventsResponse(chatId: 'c', seq: Int64(9), status: st));
  await tester.pumpAndSettle();
  return d;
}

final List<Item> _talk = [
  userSays('u1', 'Shape the loaves and score them before the bake.'),
  agentSays('a1', 'Shaping the two loaves now; scoring comes next.'),
];

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final b in Brightness.values) {
    for (final w in [1700.0, 720.0]) {
      final at = '${b.name}_${w.toInt()}';

      renderTest('the effort waits for the turn, $at', (tester) async {
        final d = await _mac(
          tester,
          b,
          w,
          _options(effortNext: 'high'),
          items: _talk,
        );
        await render(tester, find.byType(NushiApp), 'effort_waits_$at');
        await render(
          tester,
          find.byType(NushiApp),
          'effort_waits_box_$at',
          crop: tester.getRect(composerBox.first).inflate(16),
        );
        await tester.pumpAndSettle(const Duration(seconds: 10));
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('the menu open on the waiting effort, $at', (tester) async {
        final d = await _mac(
          tester,
          b,
          w,
          _options(effortNext: 'high'),
          items: _talk,
        );
        await tester.tap(find.byType(MenuField).at(1));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Effort'));
        await tester.pumpAndSettle();
        await render(tester, find.byType(NushiApp), 'effort_menu_$at');
        await tester.pumpAndSettle(const Duration(seconds: 10));
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('Ultracode waits to turn on, $at', (tester) async {
        final d = await _mac(
          tester,
          b,
          w,
          _options(ultracodeNext: 'true'),
          items: _talk,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'ultracode_on_box_$at',
          crop: tester.getRect(composerBox.first).inflate(16),
        );
        await tester.pumpAndSettle(const Duration(seconds: 10));
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('Ultracode waits to turn off, $at', (tester) async {
        final d = await _mac(
          tester,
          b,
          w,
          _options(ultracode: 'true', ultracodeNext: 'false'),
          items: _talk,
        );
        await render(tester, find.byType(NushiApp), 'ultracode_off_$at');
        await render(
          tester,
          find.byType(NushiApp),
          'ultracode_off_box_$at',
          crop: tester.getRect(composerBox.first).inflate(16),
        );
        await tester.pumpAndSettle(const Duration(seconds: 10));
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('a waiting change that failed, $at', (tester) async {
        final d = await _mac(
          tester,
          b,
          w,
          _options(),
          status: ChatStatus(),
          items: [
            ..._talk,
            Item(
              id: 'n1',
              kind: ItemKind.ITEM_KIND_NOTICE,
              status: 'error',
              text: "Effort didn't change to High: the agent refused it",
            ),
          ],
        );
        await render(tester, find.byType(NushiApp), 'failed_$at');
        await tester.pumpAndSettle(const Duration(seconds: 10));
        await closeView(tester, d);
      }, variant: onMac);
    }

    renderTest("the phone's box, the effort waiting, ${b.name}", (
      tester,
    ) async {
      final c = chat('c', 'claude', 'Bake the sourdough', status: _running);
      final fake = FakeDaemon([c])
        ..chatItems['c'] = _talk
        ..answer = (input) => switch (input) {
          GetChatRequest() => GetChatResponse(
            chat: c,
            status: _running,
            config: _options(effortNext: 'high'),
            items: _talk,
          ),
          _ => null,
        };
      final phone = await startPhone(tester, fake, brightness: b);
      await tester.tap(find.text('Bake the sourdough'));
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'phone_effort_${b.name}');
      await endPhone(tester, phone);
    });
  }
}
