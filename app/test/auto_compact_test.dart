import 'dart:async';

import 'package:connectrpc/connect.dart' show Code, ConnectException;
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/auto_compact.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/context_cache.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart' show Button;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/clock.dart';

import 'details_rail_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

/// Claude's own pick for a 1M model, as its answer says it after a turn.
AutoCompact get _auto => AutoCompact(
  enabled: true,
  window: Int64(400000),
  auto: true,
  autoWindow: Int64(400000),
);

/// A size the user chose.
AutoCompact _chosen(int n) =>
    AutoCompact(enabled: true, window: Int64(n), autoWindow: Int64(400000));

GetContextUsageResponse _answer(AutoCompact? a) => GetContextUsageResponse(
  categories: [
    ContextCategory(
      name: 'Messages',
      tokens: Int64(12000),
      percent: 3,
      part: 'messages',
    ),
  ],
  autoCompact: a,
);

/// The model option, at [model].
ConfigOption _models(String model) => ConfigOption(
  id: 'model',
  name: 'Model',
  category: 'model',
  type: 'select',
  current: model,
  values: [
    ConfigValue(value: 'default', name: 'Default'),
    ConfigValue(value: 'haiku', name: 'Haiku'),
  ],
);

/// The Context card of chat c, an idle Claude chat whose context the
/// daemon answers with [answers] in turn (the last again), alone in a
/// window; [api] the daemon's, [commands] the agent's.
Future<(Daemon, FakeDaemon, ChatState)> _card(
  WidgetTester tester, {
  required List<GetContextUsageResponse?> answers,
  int api = apiVersion,
  List<String> commands = const ['compact', 'autocompact'],
  bool busy = false,
  bool asleep = false,
  bool canAsk = true,
  Object? Function(Object input)? also,
}) async {
  forgetContext('c');
  _seq = 0;
  collapsedWidgets.value = {};
  widgetOrder.value = [];
  var asked = 0;
  final fake = FakeDaemon([Chat(id: 'c', agent: 'claude', folder: '/x')])
    ..api = api
    ..on(
      (input) =>
          also?.call(input) ??
          (input is GetContextUsageRequest
              ? answers[(asked++).clamp(0, answers.length - 1)]
              : null),
    );
  final d = await fake.connect(tester);
  final chat = ChatState('c', '/x')
    ..load(
      GetChatResponse(
        chat: Chat(id: 'c', agent: 'claude', folder: '/x'),
        commands: [for (final c in commands) Command(name: c)],
        config: [_models('default')],
        status: ChatStatus(canAskContext: canAsk, busy: busy, asleep: asleep),
        usage: Usage(contextUsed: Int64(12000), contextSize: Int64(400000)),
      ),
    );
  await _show(tester, chat, d);
  await tester.pump(const Duration(seconds: 2)); // the panel asks
  await tester.pump();
  return (d, fake, chat);
}

/// [chat]'s details panel, alone in the window.
Future<void> _show(WidgetTester tester, ChatState chat, Daemon d) =>
    tester.pumpWidget(
      themed(
        SizedBox(
          width: DetailsPanel.width,
          child: DetailsPanel(chat: chat, daemon: d, onChanges: () {}),
        ),
      ),
    );

/// Picks [label] in the open menu of the button reading [reads].
Future<void> _pick(WidgetTester tester, String reads, String label) async {
  await tester.tap(_reads(reads));
  await tester.pumpAndSettle();
  await tester.tap(find.text(label).last);
  await tester.pump(); // the menu picks a frame after the tap
  await tester.pump();
}

/// The chat's next event, in order after the snapshot's.
var _seq = 0;
EventsResponse _event({
  ChatStatus? status,
  ItemEvent? item,
  ChatConfig? config,
}) => EventsResponse(
  seq: Int64(++_seq),
  status: status,
  item: item,
  config: config,
);

int _asks(FakeDaemon fake) =>
    fake.calls.whereType<GetContextUsageRequest>().length;

List<String> _sent(FakeDaemon fake) => [
  for (final p in fake.calls.whereType<SendPromptRequest>()) p.text,
];

/// The row's button, by what it reads.
Finder _reads(String label) => find.widgetWithText(Button, label);

void main() {
  setUpAll(loadFonts);

  group('words', () {
    test("the button reads Claude's pick, a chosen size or Off, in the "
        "header's style", () {
      expect(autoCompactLabel(_auto), 'Auto (400k)');
      expect(autoCompactLabel(_chosen(300000)), '300k');
      expect(autoCompactLabel(_chosen(1000000)), '1M');
      expect(autoCompactLabel(_chosen(250000)), '250k');
      expect(autoCompactLabel(AutoCompact(window: Int64(1000000))), 'Off');
      expect(
        autoCompactLabel(AutoCompact(enabled: true, auto: true)),
        'Auto',
        reason: 'no pick said',
      );
      expect(autoCompactArg(1000000), '1m');
      expect(autoCompactArg(500000), '500k');
    });

    test('the menu: Auto first, then 1M, 500k, 400k and 300k, the window '
        'checked', () {
      final rows = autoCompactChoices(_auto);
      expect(
        [for (final r in rows) r.label],
        ['Auto (400k)', '1M', '500k', '400k', '300k'],
      );
      expect(
        [for (final r in rows) r.arg],
        ['auto', '1m', '500k', '400k', '300k'],
      );
      expect(
        [for (final r in rows) r.checked],
        [true, false, false, false, false],
      );
      expect(
        [for (final r in rows) r.auto],
        [true, false, false, false, false],
      );
      // 400k chosen is not Auto, though it's the same size.
      expect(
        [for (final r in autoCompactChoices(_chosen(400000))) r.checked],
        [false, false, false, true, false],
      );
    });

    test('a size set elsewhere is its own checked row, in size order', () {
      final rows = autoCompactChoices(_chosen(250000));
      expect(
        [for (final r in rows) r.label],
        ['Auto (400k)', '1M', '500k', '400k', '300k', '250k'],
      );
      expect(rows.last.checked, isTrue);
      expect(rows.where((r) => r.checked), hasLength(1));
    });

    test('a model of 200k is offered no size above it', () {
      final small = AutoCompact(
        enabled: true,
        window: Int64(200000),
        auto: true,
        autoWindow: Int64(200000),
        limit: Int64(200000),
      );
      expect(
        [for (final r in autoCompactChoices(small)) r.label],
        ['Auto (200k)'],
      );
      final mid = AutoCompact(
        enabled: true,
        window: Int64(500000),
        auto: true,
        autoWindow: Int64(500000),
        limit: Int64(500000),
      );
      expect(
        [for (final r in autoCompactChoices(mid)) r.label],
        ['Auto (500k)', '500k', '400k', '300k'],
      );
    });

    test('the gates: off before the environment, a 200k model has no other '
        'size, busy last', () {
      final offAndEnv = AutoCompact(window: Int64(250000), fixedBy: 'env');
      expect(autoCompactGate(offAndEnv, busy: false), contains('/config'));
      final small = AutoCompact(
        enabled: true,
        window: Int64(200000),
        auto: true,
        autoWindow: Int64(200000),
        limit: Int64(200000),
      );
      expect(
        autoCompactGate(small, busy: true),
        "No other size to pick: this model's whole window is 200k",
      );
      expect(
        autoCompactGate(_auto, busy: true),
        'Works while the chat is '
        'idle',
      );
      expect(autoCompactGate(_auto, busy: false), isNull);
      expect(autoCompactHeld(_auto), isNull, reason: 'busy is no hold');
    });

    test('a pick is kept when Claude reports it, and its reply is found', () {
      expect(pickKept('auto', _auto), isTrue);
      expect(pickKept('300k', _chosen(300000)), isTrue);
      expect(pickKept('1m', _chosen(1000000)), isTrue);
      expect(pickKept('500k', _chosen(250000)), isFalse);
      expect(pickKept('400k', _auto), isFalse);
      expect(pickKept('auto', _chosen(250000)), isFalse);
      const reply =
          'Auto-compact window for Opus 5.5 set to 500k tokens, but a '
          'higher-priority override is active (250k tokens)';
      Item user(String t) =>
          Item(kind: ItemKind.ITEM_KIND_USER_MESSAGE, text: t);
      Item agent(String t) =>
          Item(kind: ItemKind.ITEM_KIND_AGENT_MESSAGE, text: t);
      expect(
        pickReply([
          user('/autocompact 500k'),
          agent('an older reply'),
          user('/autocompact 500k'),
          agent(reply),
        ], '500k'),
        reply,
      );
      expect(pickReply([user('/autocompact 300k')], '300k'), isNull);
      expect(pickReply([agent(reply)], '500k'), isNull);
    });

    test('a typed /compact or /autocompact marks the chat to be asked '
        "soon; another prompt doesn't", () {
      forgetContext('t');
      askSoonAfter('t', 'plant the tulips');
      expect(askingSoon('t'), isNull);
      askSoonAfter('t', '/compactor');
      expect(askingSoon('t'), isNull);
      askSoonAfter('t', '/autocompact 300k');
      expect(askingSoon('t'), isNotNull);
      expect(askingSoon('t')!.pick, '', reason: 'typed: no spinner');
      forgetContext('t');
      askSoonAfter('t', '  /compact keep the plan');
      expect(askingSoon('t'), isNotNull);
      forgetContext('t');
    });
  });

  testWidgets('under the bar, above what fills it: "Auto-compact at", the '
      'window on its button and the trade under it', (tester) async {
    final (d, _, _) = await _card(tester, answers: [_answer(_auto)]);
    expect(_reads('Auto (400k)'), findsOne);
    expect(find.text('Auto-compact at'), findsOne);
    expect(find.text(autoCompactHelp), findsOne);
    double y(Finder f) => tester.getTopLeft(f).dy;
    expect(
      y(find.text('Auto-compact at')),
      greaterThan(y(find.text('3% used'))),
    );
    expect(
      y(find.text('Messages')),
      greaterThan(y(find.text(autoCompactHelp))),
    );
    // Its right edge is the header's.
    expect(
      tester.getRect(_reads('Auto (400k)')).right,
      closeTo(tester.getRect(find.text('12k / 400k')).right, 0.5),
    );
    await closeView(tester, d);
  });

  testWidgets('its button keeps one width whatever it reads, while a pick '
      'runs and as its skeleton', (tester) async {
    final widths = <double>[];
    for (final (a, label) in [
      (_auto, 'Auto (400k)'),
      (_chosen(300000), '300k'),
      (_chosen(1000000), '1M'),
      (AutoCompact(window: Int64(1000000)), 'Off'),
    ]) {
      final (d, _, _) = await _card(tester, answers: [_answer(a)]);
      widths.add(tester.getSize(_reads(label)).width);
      await closeView(tester, d);
    }
    // A pick running: its spinner beside its words, in the same width.
    final (d, _, chat) = await _card(tester, answers: [_answer(_auto)]);
    final rest = tester.getRect(_reads('Auto (400k)'));
    await _pick(tester, 'Auto (400k)', '300k');
    chat.apply(_event(status: ChatStatus(busy: true, canAskContext: true)));
    await tester.pump();
    expect(
      find.descendant(
        of: _reads('Auto (400k)'),
        matching: find.byType(Spinner),
      ),
      findsOne,
    );
    expect(tester.getRect(_reads('Auto (400k)')), rest);
    widths.add(tester.getSize(_reads('Auto (400k)')).width);
    await closeView(tester, d);
    // Its skeleton while the window is asked.
    final held = Completer<GetContextUsageResponse>();
    final (d2, _, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) => input is GetContextUsageRequest ? held.future : null,
    );
    widths.add(tester.getSize(find.byType(Skeleton)).width);
    held.complete(_answer(_auto));
    await tester.pump();
    await closeView(tester, d2);
    expect(widths.toSet(), hasLength(1), reason: '$widths');
  });

  testWidgets('the menu: Auto with its Recommended pill, the sizes, the '
      'window checked and lit', (tester) async {
    final (d, _, _) = await _card(tester, answers: [_answer(_chosen(500000))]);
    await tester.tap(_reads('500k'));
    await tester.pumpAndSettle();
    final menu = find.byType(MenuItemButton);
    expect(menu, findsNWidgets(5));
    expect(
      find.descendant(of: menu.first, matching: find.text('Recommended')),
      findsOne,
    );
    expect(find.text('Recommended'), findsOne);
    final checked = find.ancestor(
      of: find.byIcon(Icons.check),
      matching: find.byType(MenuItemButton),
    );
    expect(find.descendant(of: checked, matching: find.text('500k')), findsOne);
    await closeView(tester, d);
  });

  testWidgets('a pick sends /autocompact as typed, the button spins until '
      'the card has asked again, at once and past the minute', (tester) async {
    final (d, fake, chat) = await _card(
      tester,
      answers: [_answer(_auto), _answer(_chosen(300000))],
    );
    expect(_asks(fake), 1);
    await tester.tap(_reads('Auto (400k)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('300k').last);
    await tester.pump(); // the menu picks a frame after the tap
    await tester.pump();
    expect(_sent(fake), ['/autocompact 300k']);
    expect(askingSoon('c')?.pick, '300k');
    // Its spinner beside its words, the button in place.
    expect(
      find.descendant(
        of: _reads('Auto (400k)'),
        matching: find.byType(Spinner),
      ),
      findsOne,
    );
    // The turn runs and ends: asked at once, well within the minute.
    chat.apply(_event(status: ChatStatus(busy: true, canAskContext: true)));
    await tester.pump();
    expect(_asks(fake), 1, reason: 'not while busy');
    chat.apply(_event(status: ChatStatus(canAskContext: true)));
    await tester.pump(const Duration(milliseconds: 10));
    await tester.pump();
    expect(_asks(fake), 2);
    expect(_reads('300k'), findsOne);
    expect(find.byType(Spinner), findsNothing);
    expect(askingSoon('c'), isNull);
    await closeView(tester, d);
  });

  testWidgets("Claude keeping another window: a toast in its reply's "
      'words, the button reading what Claude reports', (tester) async {
    const reply =
        'Auto-compact window for Opus 5.5 set to 500k tokens, but a '
        'higher-priority override is active (250k tokens)';
    final (d, fake, chat) = await _card(
      tester,
      answers: [_answer(_chosen(250000))],
    );
    await tester.tap(_reads('250k'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('500k').last);
    await tester.pump();
    expect(_sent(fake), ['/autocompact 500k']);
    chat
      ..apply(_event(status: ChatStatus(busy: true, canAskContext: true)))
      ..apply(
        _event(
          item: ItemEvent(
            item: Item(
              id: 'u1',
              kind: ItemKind.ITEM_KIND_USER_MESSAGE,
              text: '/autocompact 500k',
            ),
          ),
        ),
      )
      ..apply(
        _event(
          item: ItemEvent(
            index: 1,
            item: Item(
              id: 'a1',
              kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
              text: reply,
            ),
          ),
        ),
      )
      ..apply(_event(status: ChatStatus(canAskContext: true)));
    await tester.pump(const Duration(milliseconds: 10));
    await tester.pump(const Duration(milliseconds: 300)); // the toast comes
    expect(find.text(reply, findRichText: true), findsOne);
    expect(_reads('250k'), findsOne);
    expect(_reads('500k'), findsNothing);
    await tester.pump(const Duration(seconds: 10)); // the toast goes
    await closeView(tester, d);
  });

  testWidgets('an ask already out when a pick is sent is no answer to it: '
      'the card asks again as the turn ends, and checks the pick', (
    tester,
  ) async {
    const reply =
        'Auto-compact window for Opus 5.5 set to 300k tokens, but a '
        'higher-priority override is active (250k tokens)';
    final held = Completer<GetContextUsageResponse>();
    var n = 0;
    final (d, fake, chat) = await _card(
      tester,
      answers: [_answer(_chosen(250000))],
      also: (input) =>
          input is GetContextUsageRequest && ++n == 2 ? held.future : null,
    );
    // A turn ends; past the minute, the card asks, and the answer waits.
    chat
      ..apply(_event(status: ChatStatus(busy: true, canAskContext: true)))
      ..apply(_event(status: ChatStatus(canAskContext: true)));
    await tester.pump(const Duration(minutes: 1, seconds: 1));
    expect(n, 2);
    await _pick(tester, '250k', '300k');
    expect(_sent(fake), ['/autocompact 300k']);
    chat.apply(_event(status: ChatStatus(busy: true, canAskContext: true)));
    await tester.pump();
    held.complete(_answer(_chosen(250000))); // asked before the pick
    await tester.pump();
    await tester.pump();
    expect(askingSoon('c')?.pick, '300k', reason: 'the mark stays');
    expect(find.byType(Spinner), findsOne);
    chat
      ..apply(
        _event(
          item: ItemEvent(
            item: Item(
              id: 'u1',
              kind: ItemKind.ITEM_KIND_USER_MESSAGE,
              text: '/autocompact 300k',
            ),
          ),
        ),
      )
      ..apply(
        _event(
          item: ItemEvent(
            index: 1,
            item: Item(
              id: 'a1',
              kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
              text: reply,
            ),
          ),
        ),
      )
      ..apply(_event(status: ChatStatus(canAskContext: true)));
    await tester.pump(const Duration(milliseconds: 10));
    await tester.pump(const Duration(milliseconds: 300)); // the toast comes
    expect(n, 3, reason: 'at once, within the minute');
    expect(askingSoon('c'), isNull);
    expect(find.byType(Spinner), findsNothing);
    expect(find.text(reply, findRichText: true), findsOne);
    await tester.pump(const Duration(seconds: 10)); // the toast goes
    await closeView(tester, d);
  });

  testWidgets('a turn over before the send answered: the card asks a moment '
      'after the send', (tester) async {
    final (d, fake, _) = await _card(
      tester,
      answers: [_answer(_auto), _answer(_chosen(300000))],
    );
    // The chat never says it was busy: its turn came and went unseen.
    await _pick(tester, 'Auto (400k)', '300k');
    expect(_sent(fake), ['/autocompact 300k']);
    expect(_asks(fake), 1);
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pump();
    expect(_asks(fake), 2);
    expect(_reads('300k'), findsOne);
    expect(find.byType(Spinner), findsNothing);
    expect(askingSoon('c'), isNull);
    await closeView(tester, d);
  });

  testWidgets('a model switched while no card showed: the card asks again '
      'as it opens, its skeleton meanwhile', (tester) async {
    final held = Completer<GetContextUsageResponse>();
    var n = 0;
    final (d, _, chat) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) =>
          input is GetContextUsageRequest && ++n == 2 ? held.future : null,
    );
    expect(n, 1);
    await tester.pumpWidget(const SizedBox()); // the rail is hidden
    chat.apply(_event(config: ChatConfig(options: [_models('haiku')])));
    await tester.pump();
    await _show(tester, chat, d);
    await tester.pump(const Duration(milliseconds: 10));
    await tester.pump();
    expect(n, 2, reason: 'at once, within the minute');
    expect(find.byType(Skeleton), findsOne);
    expect(_reads('Auto (400k)'), findsNothing);
    held.complete(_answer(_chosen(300000)));
    await tester.pump();
    await tester.pump();
    expect(find.byType(Skeleton), findsNothing);
    expect(_reads('300k'), findsOne);
    await closeView(tester, d);
  });

  testWidgets('a card opened while a pick waits ends its spinner when the '
      'mark lapses', (tester) async {
    final was = clock;
    var now = was();
    clock = () => now;
    addTearDown(() => clock = was);
    Future<void> wait(Duration d) {
      now = now.add(d);
      return tester.pump(d);
    }

    final (d, _, chat) = await _card(tester, answers: [_answer(_auto)]);
    await _pick(tester, 'Auto (400k)', '300k');
    chat.apply(_event(status: ChatStatus(busy: true, canAskContext: true)));
    await tester.pump();
    await tester.pumpWidget(const SizedBox()); // another chat shows
    await wait(const Duration(seconds: 5));
    await _show(tester, chat, d);
    await tester.pump();
    expect(find.byType(Spinner), findsOne);
    await wait(const Duration(seconds: 26));
    expect(find.byType(Spinner), findsNothing);
    expect(_reads('Auto (400k)'), findsOne);
    await closeView(tester, d);
  });

  testWidgets('a pick whose send fails: no spinner, the old value, the '
      'error said', (tester) async {
    final sent = <String>[];
    final (d, _, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) {
        if (input is! SendPromptRequest) return null;
        sent.add(input.text);
        return Future<SendPromptResponse>.error(
          ConnectException(Code.failedPrecondition, 'the chat is archived'),
        );
      },
    );
    await tester.tap(_reads('Auto (400k)'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('1M').last);
    await tester.pumpAndSettle();
    expect(sent, ['/autocompact 1m']);
    expect(askingSoon('c'), isNull);
    expect(find.byType(Spinner), findsNothing);
    expect(_reads('Auto (400k)'), findsOne);
    expect(find.textContaining('the chat is archived'), findsOne);
    await tester.pump(const Duration(seconds: 10));
    await closeView(tester, d);
  });

  testWidgets('a model switch asks again at once, its skeleton meanwhile', (
    tester,
  ) async {
    final held = Completer<GetContextUsageResponse>();
    var n = 0;
    final (d, _, chat) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) =>
          input is GetContextUsageRequest && ++n == 2 ? held.future : null,
    );
    expect(n, 1);
    chat.apply(_event(config: ChatConfig(options: [_models('haiku')])));
    await tester.pump(const Duration(milliseconds: 10));
    await tester.pump();
    expect(n, 2, reason: 'at once, within the minute');
    expect(find.byType(Skeleton), findsOne);
    expect(_reads('Auto (400k)'), findsNothing);
    held.complete(_answer(_chosen(300000)));
    await tester.pump();
    await tester.pump();
    expect(find.byType(Skeleton), findsNothing);
    expect(_reads('300k'), findsOne);
    await closeView(tester, d);
  });

  testWidgets('held by the environment: disabled, its tooltip says why', (
    tester,
  ) async {
    final (d, fake, _) = await _card(
      tester,
      answers: [
        _answer(
          AutoCompact(enabled: true, window: Int64(250000), fixedBy: 'env'),
        ),
      ],
    );
    final button = tester.widget<Button>(_reads('250k'));
    expect(button.onPressed, isNull);
    expect(button.tooltip, contains('CLAUDE_CODE_AUTO_COMPACT_WINDOW'));
    expect(find.text(autoCompactHelp), findsNothing, reason: 'no trade here');
    await tester.tap(_reads('250k'));
    await tester.pumpAndSettle();
    expect(find.byType(MenuItemButton), findsNothing);
    expect(_sent(fake), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('off: Off, disabled, saying where it is turned on', (
    tester,
  ) async {
    final (d, _, _) = await _card(
      tester,
      answers: [_answer(AutoCompact(window: Int64(1000000)))],
    );
    final button = tester.widget<Button>(_reads('Off'));
    expect(button.onPressed, isNull);
    expect(button.tooltip, contains('/config'));
    expect(find.text(autoCompactHelp), findsNothing);
    await closeView(tester, d);
  });

  testWidgets('a model of 200k: Auto, disabled, saying there is no other '
      'size', (tester) async {
    final (d, fake, _) = await _card(
      tester,
      answers: [
        _answer(
          AutoCompact(
            enabled: true,
            window: Int64(200000),
            auto: true,
            autoWindow: Int64(200000),
            limit: Int64(200000),
          ),
        ),
      ],
    );
    final button = tester.widget<Button>(_reads('Auto (200k)'));
    expect(button.onPressed, isNull);
    expect(button.tooltip, contains("this model's whole window is 200k"));
    expect(find.text(autoCompactHelp), findsNothing);
    await tester.tap(_reads('Auto (200k)'));
    await tester.pumpAndSettle();
    expect(find.byType(MenuItemButton), findsNothing);
    expect(_sent(fake), isEmpty);
    await closeView(tester, d);
  });

  testWidgets('busy: the value stays, disabled until the turn ends', (
    tester,
  ) async {
    final (d, _, chat) = await _card(tester, answers: [_answer(_auto)]);
    final rect = tester.getRect(_reads('Auto (400k)'));
    chat.apply(_event(status: ChatStatus(busy: true, canAskContext: true)));
    await tester.pump();
    final button = tester.widget<Button>(_reads('Auto (400k)'));
    expect(button.onPressed, isNull);
    expect(button.tooltip, 'Works while the chat is idle');
    expect(tester.getRect(_reads('Auto (400k)')), rect);
    await closeView(tester, d);
  });

  testWidgets("not asked yet in this run: a skeleton in the button's "
      'place, busy too; asleep, "Once the chat is awake"', (tester) async {
    final held = Completer<GetContextUsageResponse>();
    final (d, _, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) => input is GetContextUsageRequest ? held.future : null,
    );
    expect(find.text('Auto-compact at'), findsOne);
    expect(find.byType(Skeleton), findsOne);
    held.complete(_answer(_auto));
    await tester.pump();
    expect(find.byType(Skeleton), findsNothing);
    await closeView(tester, d);

    final (d2, _, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      busy: true,
    );
    // The card says "after this turn" for what fills it: the row waits.
    expect(find.text('After this turn'), findsNothing);
    expect(find.text('What fills it, after this turn'), findsOne);
    expect(find.byType(Skeleton), findsOne);
    await closeView(tester, d2);

    // As the daemon says a sleeping chat: no agent to ask until a message
    // wakes it. The row stays and says so.
    final (d3, fake3, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      asleep: true,
      canAsk: false,
    );
    expect(_asks(fake3), 0);
    expect(find.text('Auto-compact at'), findsOne);
    expect(find.text('Once the chat is awake'), findsOne);
    expect(find.byType(Skeleton), findsNothing);
    await closeView(tester, d3);
  });

  testWidgets('a chat that falls asleep keeps its row and its value', (
    tester,
  ) async {
    final (d, _, chat) = await _card(
      tester,
      answers: [_answer(_chosen(500000))],
    );
    final rect = tester.getRect(_reads('500k'));
    chat.apply(_event(status: ChatStatus(asleep: true)));
    await tester.pump();
    expect(tester.getRect(_reads('500k')), rect);
    await closeView(tester, d);
  });

  testWidgets('no row for an agent without /autocompact, an older daemon or '
      'an older Claude', (tester) async {
    for (final (name, commands, api, answer) in [
      ('codex', const ['compact'], apiVersion, _answer(null)),
      (
        'old daemon',
        const ['compact', 'autocompact'],
        autoCompactApi - 1,
        _answer(null),
      ),
      (
        'old claude',
        const ['compact', 'autocompact'],
        apiVersion,
        _answer(null),
      ),
    ]) {
      final (d, _, _) = await _card(
        tester,
        answers: [answer],
        commands: commands,
        api: api,
      );
      expect(find.text('Auto-compact at'), findsNothing, reason: name);
      expect(find.byType(Skeleton), findsNothing, reason: name);
      await closeView(tester, d);
    }
  });

  testWidgets('an ask that fails takes the skeleton away', (tester) async {
    final (d, _, _) = await _card(
      tester,
      answers: [_answer(_auto)],
      also: (input) => input is GetContextUsageRequest
          ? Future<GetContextUsageResponse>.error(
              ConnectException(Code.unavailable, 'the agent quit'),
            )
          : null,
    );
    expect(find.text('Auto-compact at'), findsNothing);
    expect(find.byType(Skeleton), findsNothing);
    await closeView(tester, d);
  });

  for (final (name, brightness) in [
    ('dark', Brightness.dark),
    ('light', Brightness.light),
  ]) {
    testWidgets('golden: Context with its auto-compact row, $name', (
      tester,
    ) async {
      final (d, _) = await railApp(
        tester,
        size: const Size(1400, 1000),
        brightness: brightness,
        context: GetContextUsageResponse(
          categories: reportCategories,
          lists: reportLists,
          autoCompact: _chosen(500000),
        ),
        usage: Usage(contextUsed: Int64(143300), contextSize: Int64(500000)),
        commands: const ['compact', 'autocompact'],
      );
      await expectLater(
        find
            .ancestor(
              of: inRail(find.text('29% used')),
              matching: find.byType(PanelWidget),
            )
            .first,
        matchesGoldenFile('goldens/context_autocompact_$name.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
