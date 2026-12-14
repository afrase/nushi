import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/transcript/offers.dart';

import 'assistant/u4_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's offers go once a message is sent after their reply
// (ADR 0168, spec 9.2): typed or pressed, queued or not, at once, and they
// stay gone after a reload or a relaunch; only the latest reply has them.

/// Chat c, the user's own, and the assistant on, its chat ending with the
/// morning reply and its offers.
FakeDaemon _fake() =>
    FakeDaemon([chat('c', 'claude', 'Prune the roses')])..morningWithOffers();

/// The window on the assistant's Today.
Future<Daemon> _window(WidgetTester tester, FakeDaemon fake) async {
  viewport(tester, const Size(1700, 1000));
  final d = await fake.connect(tester);
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// The offer pill of [words].
Finder _pill(String words) => find.widgetWithText(PillButton, words);

/// The morning reply's pills, all of them.
Finder get _offers => find.descendant(
  of: find.byType(OfferRow),
  matching: find.byType(PillButton),
);

/// The assistant's chat busy with a turn.
void _busy(FakeDaemon fake) =>
    fake.chats.firstWhere((c) => c.id == assistantChatId).status = ChatStatus(
      busy: true,
    );

/// The daemon shows [item] last in the assistant's chat, kept for a reload.
void _shows(FakeDaemon fake, Item item, int seq) {
  fake
    ..assistantChatItems = [...fake.assistantChatItems, item]
    ..emit(
      EventsResponse(
        chatId: assistantChatId,
        seq: Int64(seq),
        item: ItemEvent(item: item, index: fake.assistantChatItems.length - 1),
      ),
    );
}

/// The daemon changes [item], one it shows, in place, kept for a reload.
void _changes(FakeDaemon fake, Item item, int seq) {
  final at = fake.assistantChatItems.indexWhere((it) => it.id == item.id);
  fake
    ..assistantChatItems = [
      ...fake.assistantChatItems.take(at),
      item,
      ...fake.assistantChatItems.skip(at + 1),
    ]
    ..emit(
      EventsResponse(
        chatId: assistantChatId,
        seq: Int64(seq),
        item: ItemEvent(item: item, index: at),
      ),
    );
}

/// The daemon cuts the assistant's chat back to before [id], kept for a
/// reload: Stop took its message back.
void _cut(FakeDaemon fake, String id, int seq) {
  final at = fake.assistantChatItems.indexWhere((it) => it.id == id);
  fake
    ..assistantChatItems = fake.assistantChatItems.take(at).toList()
    ..emit(EventsResponse(chatId: assistantChatId, seq: Int64(seq), cut: id));
}

/// The assistant's chat's queue as the daemon says it.
void _queued(FakeDaemon fake, List<String> texts, int seq) => fake.emit(
  EventsResponse(
    chatId: assistantChatId,
    seq: Int64(seq),
    queue: ChatQueue(
      messages: [
        for (final (i, t) in texts.indexed) QueuedMessage(id: 'q$i', text: t),
      ],
    ),
  ),
);

/// Types [text] in the assistant's prompt box and sends it with Enter.
Future<void> _type(WidgetTester tester, String text) async {
  await tester.enterText(
    find.descendant(
      of: find.byType(Composer),
      matching: find.byType(EditableText),
    ),
    text,
  );
  await tester.pump();
  await tester.sendKeyEvent(LogicalKeyboardKey.enter);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a pressed offer sends its words and the offers go at once; '
      'the reply and its actions stay where they were', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    final words = find.textContaining('Ben sent the plot plan');
    final reply = tester.getRect(words);
    final row = tester.getRect(find.byType(OfferRow));
    expect(_offers, findsNWidgets(morningOffers.length));
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    expect(_offers, findsNothing);
    expect(tester.getSize(find.byType(OfferRow)).height, 0);
    // Nothing above them moved; what was under them moves up by their room.
    expect(tester.getRect(words), reply);
    expect(tester.getRect(find.byType(OfferRow)).top, row.top);
    final sent = fake.calls.whereType<SendPromptRequest>().single;
    expect((sent.text, sent.queue), (prepOffer, false));
    // Its echo takes the place of the message on its way: still gone.
    _shows(fake, userSays('u4-echo', prepOffer), 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    expect(find.text(prepOffer), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a typed message takes the offers away as it is sent', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    expect(_offers, findsNWidgets(2));
    await _type(tester, 'Only the seed order, please');
    await tester.pump();
    expect(_offers, findsNothing);
    expect(
      fake.calls.whereType<SendPromptRequest>().single.text,
      'Only the seed order, please',
    );
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('to a busy chat a queued message takes them away before the '
      'queue shows it, and one queued elsewhere does too', (tester) async {
    final fake = _fake();
    _busy(fake);
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    expect(fake.calls.whereType<SendPromptRequest>().single.queue, isTrue);
    expect(_offers, findsNothing);
    _queued(fake, [prepOffer], 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    await closeView(tester, d);

    // Queued from the phone: this window sent nothing.
    final other = _fake();
    _busy(other);
    final d2 = await _window(tester, other);
    expect(_offers, findsNWidgets(2));
    _queued(other, ['Move the 1:1 to Thursday'], 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    await closeView(tester, d2);
  }, variant: onMac);

  testWidgets('a send that fails brings the offers back', (tester) async {
    final fake = _fake()
      ..on(
        (input) => input is SendPromptRequest
            ? throw ConnectException(
                Code.failedPrecondition,
                'The agent is not ready',
              )
            : null,
      );
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pumpAndSettle();
    expect(_offers, findsNWidgets(2));
    expect(find.textContaining('The agent is not ready'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('after a reload the offers stay gone under an answered '
      'reply, and stay under the last one', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    // The last reply keeps them across a reload.
    await fake.restart(tester);
    expect(_offers, findsNWidgets(2));
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    _shows(fake, userSays('u4-echo', prepOffer), 100);
    await tester.pumpAndSettle();
    await fake.restart(tester);
    expect(find.text(prepOffer), findsOne);
    expect(_offers, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('after a relaunch only the latest reply has offers: none '
      'under one answered, its own under the newest', (tester) async {
    final answered = _fake()..offerPressed();
    final d = await _window(tester, answered);
    expect(find.byType(OfferRow), findsOne);
    expect(_offers, findsNothing);
    await closeView(tester, d);

    const later = 'Book the van for Saturday';
    final newer = _fake()..offerPressed();
    newer.assistantChatItems = [
      ...newer.assistantChatItems,
      userSays('u4-u2', 'And the market?'),
      agentSays('u4-m3', 'The stall is booked.\n\n<offer>$later</offer>'),
    ];
    final d2 = await _window(tester, newer);
    expect(find.byType(OfferRow), findsNWidgets(2));
    expect(_offers, findsOne);
    expect(_pill(later), findsOne);
    await closeView(tester, d2);
  }, variant: onMac);

  testWidgets("a schedule's run after the reply takes its offers away "
      'while it runs; one that stays quiet gives them back, one that says '
      'something has its own', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    final run = Item(
      id: 'u4-s9',
      kind: ItemKind.ITEM_KIND_USER_MESSAGE,
      text: 'Look over the afternoon.',
      scheduled: 'Afternoon check',
    );
    final quiet = Item(
      id: 'u4-q9',
      kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
      text: '<nushi-quiet/>',
    );
    _shows(fake, run, 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    _shows(fake, quiet, 101);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    // Its end marks it quiet: drawn as nothing, it leaves the chat as it
    // was, and the reply its offers, after a reload too.
    _changes(fake, run.deepCopy()..quiet = true, 102);
    _changes(fake, quiet.deepCopy()..quiet = true, 103);
    await tester.pumpAndSettle();
    expect(_offers, findsNWidgets(2));
    await fake.restart(tester);
    expect(_offers, findsNWidgets(2));
    const after = 'Move the seed order to Monday';
    _shows(
      fake,
      Item(
        id: 'u4-s10',
        kind: ItemKind.ITEM_KIND_USER_MESSAGE,
        text: 'Look over the evening.',
        scheduled: 'Evening check',
      ),
      104,
    );
    _shows(
      fake,
      agentSays('u4-m9', 'Cai moved the order.\n\n<offer>$after</offer>'),
      105,
    );
    await tester.pumpAndSettle();
    expect(_offers, findsOne);
    expect(_pill(after), findsOne);
    expect(_pill(prepOffer), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a message Stop takes back gives the offers back, here and '
      'after a reload', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    _shows(fake, userSays('u4-echo', prepOffer), 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    _cut(fake, 'u4-echo', 101);
    await tester.pumpAndSettle();
    // Its words are the pill's alone again, not a message of the chat's.
    expect(find.text(prepOffer), findsOne);
    expect(_offers, findsNWidgets(2));
    await fake.restart(tester);
    expect(_offers, findsNWidgets(2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a turn stopped before any reply, its message kept, leaves '
      'them gone, after a reload too', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    await _type(tester, 'Only the seed order, please');
    await tester.pump();
    _shows(fake, userSays('u4-echo', 'Only the seed order, please'), 100);
    _shows(
      fake,
      Item(
        id: 'u4-stop',
        kind: ItemKind.ITEM_KIND_NOTICE,
        text: 'Stopped before a reply',
      ),
      101,
    );
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    await fake.restart(tester);
    expect(_offers, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a queued message taken back to edit gives them back', (
    tester,
  ) async {
    final fake = _fake()
      ..on(
        (input) => input is UnqueueRequest
            ? UnqueueResponse(
                message: QueuedMessage(id: 'q0', text: prepOffer),
              )
            : null,
      );
    _busy(fake);
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    _queued(fake, [prepOffer], 100);
    await tester.pumpAndSettle();
    expect(_offers, findsNothing);
    await tester.tap(find.byTooltip('Edit'));
    _queued(fake, [], 101);
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<UnqueueRequest>().single.id, 'q0');
    expect(_offers, findsNWidgets(2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('words the daemon ran as a command leave the offers', (
    tester,
  ) async {
    final fake = _fake()
      ..on(
        (input) => input is SendPromptRequest
            ? SendPromptResponse(ranCommand: true)
            : null,
      );
    final d = await _window(tester, fake);
    await _type(tester, 'plan mode');
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<SendPromptRequest>().single.text, 'plan mode');
    expect(_offers, findsNWidgets(2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a missed run's notice after the reply leaves its offers", (
    tester,
  ) async {
    final fake = _fake()..missedOffered();
    final d = await _window(tester, fake);
    expect(_offers, findsNWidgets(2));
    await closeView(tester, d);
  }, variant: onMac);
}
