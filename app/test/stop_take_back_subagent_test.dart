import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/text/clock.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// A message just sent is taken back by Stop while a subagent of the agent
// works in the background, as in a chat with nothing running: its steps
// after the message aren't the agent's answer.

/// A chat whose first turn left a subagent running in the background, and
/// whose second message the agent hasn't answered: the subagent's step
/// comes after it.
final _items = <Item>[
  Item(
    id: 'u1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Have a helper sort the seed catalogue.',
    rewindable: true,
  ),
  Item(
    id: 'a',
    kind: ItemKind.ITEM_KIND_TOOL_CALL,
    tool: 'Agent',
    agent: 'general-purpose',
    title: 'Sort the seed catalogue',
    status: 'completed',
    subagent: Subagent(state: 'running', session: 'a3333333333333333'),
  ),
  Item(
    id: 'm',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: 'A helper is sorting it in the background.',
  ),
  Item(
    id: 'u2',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Also list the tomatoes.',
    rewindable: true,
  ),
  Item(
    id: 's1',
    kind: ItemKind.ITEM_KIND_TOOL_CALL,
    parent: 'a',
    title: 'Read seeds/catalogue.csv',
    status: 'in_progress',
  ),
];

final _running = ChatStatus(
  busy: true,
  started: Int64(clock().millisecondsSinceEpoch),
  background: 1,
);

/// The app on that chat at [width], its turn running; CancelTurn waits
/// for [held], each asked going in [asked] at once (the fake's calls has
/// it only once answered).
Future<(Daemon, FakeDaemon)> _app(
  WidgetTester tester,
  Completer<CancelTurnResponse> held, {
  double width = 1400,
  List<CancelTurnRequest>? asked,
}) async {
  viewport(tester, Size(width, 800));
  final c = chat('c', 'claude', 'Seed catalogue', status: _running);
  final fake = FakeDaemon([c])
    ..answer = (input) {
      if (input is CancelTurnRequest) {
        asked?.add(input);
        return held.future;
      }
      return input is GetChatRequest
          ? GetChatResponse(chat: c, items: _items, status: _running)
          : null;
    };
  final d = await fake.connect(tester);
  d.select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await frames(tester, 5, const Duration(milliseconds: 100));
  return (d, fake);
}

Finder get _stop => find.byTooltip(withKey('Stop', 'Esc'));
Finder get _stoppingNow => find.byTooltip('Stopping…');

TextField _field(WidgetTester tester) =>
    tester.widget<TextField>(find.byType(TextField).first);

const _notice =
    'Your message is back in the box to edit; the agent still has it in '
    'its history, since a rewind would stop its background work.';

/// The daemon's answer: the message back, the notice after it, the turn
/// over while the subagent runs on.
Future<void> _answered(
  WidgetTester tester,
  FakeDaemon fake,
  Completer<CancelTurnResponse> held,
) async {
  held.complete(
    CancelTurnResponse(message: QueuedMessage(text: 'Also list the tomatoes.')),
  );
  await tester.pump();
  fake
    ..emit(
      EventsResponse(
        chatId: 'c',
        seq: Int64(10),
        item: ItemEvent(
          append: true,
          item: Item(
            id: 'n',
            kind: ItemKind.ITEM_KIND_NOTICE,
            status: 'taken_back',
            text: _notice,
          ),
        ),
      ),
    )
    ..emit(
      EventsResponse(
        chatId: 'c',
        seq: Int64(11),
        status: ChatStatus(background: 1),
      ),
    );
  await frames(tester, 5, const Duration(milliseconds: 100));
}

void main() {
  setUpAll(loadFonts);

  testWidgets("Stop takes the message back past a subagent's steps: one "
      'press, the box locked until it is back, Stopping… in its place', (
    tester,
  ) async {
    final held = Completer<CancelTurnResponse>();
    final asked = <CancelTurnRequest>[];
    final (d, fake) = await _app(tester, held, asked: asked);
    expect(_stop, findsOne);
    final at = tester.getRect(_stop);
    expect(
      tester
          .widget<Tap>(find.ancestor(of: _stop, matching: find.byType(Tap)))
          .onTap,
      isNotNull,
    );

    await tester.tap(_stop);
    await tester.pump();
    // Its effect at once (ADR 0153), in the same place.
    expect(_stoppingNow, findsOne);
    expect(tester.getRect(_stoppingNow), at);
    expect(_field(tester).readOnly, isTrue);
    expect(find.text('Taking your message back…'), findsOne);
    // A second press while it's asked sends nothing more.
    await tester.tap(_stoppingNow);
    await tester.pump();
    expect(asked, hasLength(1));
    expect(asked.single.takeBack, isTrue);

    await _answered(tester, fake, held);
    expect(d.chats['c']!.draft.text.text, 'Also list the tomatoes.');
    expect(_field(tester).readOnly, isFalse);
    expect(find.text(_notice), findsOne);
    // The subagent runs on: nothing asked to stop it.
    expect(fake.calls.whereType<StopTaskRequest>(), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  for (final width in [1700.0, 720.0]) {
    // To look at only (`make renders`): the test above checks it.
    renderTest('render: the message back at ${width.round()}', (tester) async {
      final held = Completer<CancelTurnResponse>();
      final (d, fake) = await _app(tester, held, width: width);
      await tester.tap(_stop);
      await tester.pump();
      await render(
        tester,
        find.byType(NushiApp),
        'stop_take_back_subagent_${width.round()}_taking',
      );
      await _answered(tester, fake, held);
      await render(
        tester,
        find.byType(NushiApp),
        'stop_take_back_subagent_${width.round()}_back',
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}
