import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/theme/tokens.dart';
import 'package:nushi/transcript/offers.dart';
import 'package:nushi/transcript/transcript.dart';

import 'assistant/u4_fakes.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's offers (ADR 0168, spec 9.1 and 9.2): the trailing
// `<offer>` lines of its reply leave the text and are drawn as pills under
// it; a press sends the offer's words as the user's message, and a later
// message of those words shows it pressed.

/// Chat c, the user's own, holding the morning reply too, and the
/// assistant on, its chat ending with that reply.
FakeDaemon _fake() {
  final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')])
    ..morningWithOffers();
  fake.chatItems['c'] = [morningReply()];
  return fake;
}

/// The window on the assistant's Today ([assistant]) or on chat c.
Future<Daemon> _window(
  WidgetTester tester,
  FakeDaemon fake, {
  bool assistant = true,
  Size size = const Size(1700, 1000),
  Brightness? brightness,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d.select('c');
  if (assistant) d.go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// What [splitOffers] answers: [text] shown, [offers] drawn.
Matcher _is(String text, [List<String> offers = const []]) => isA<SplitReply>()
    .having((r) => r.text, 'text', text)
    .having((r) => r.offers, 'offers', offers);

/// The offer pill of [words].
Finder _pill(String words) => find.widgetWithText(PillButton, words);

/// Whether the offer pill of [words] shows pressed.
bool _pressed(WidgetTester tester, String words) =>
    tester.widget<PillButton>(_pill(words)).done ?? false;

void main() {
  setUpAll(loadFonts);

  group('splitOffers', () {
    const words = 'Three meetings today.';
    test('none: the text as it is', () {
      expect(splitOffers(words), _is(words));
      expect(splitOffers(''), _is(''));
    });

    test('one, and trailing blank lines', () {
      expect(
        splitOffers('$words\n\n<offer>Prep notes</offer>\n\n'),
        _is(words, ['Prep notes']),
      );
    });

    test('three, spaced and indented, in order', () {
      expect(
        splitOffers(
          '$words\n<offer>One</offer>\n\n  <offer> Two </offer>\n'
          '<offer>Three</offer>',
        ),
        _is(words, ['One', 'Two', 'Three']),
      );
    });

    test('four: all leave the text, the first three are drawn', () {
      expect(
        splitOffers(
          '$words\n<offer>One</offer>\n<offer>Two</offer>\n'
          '<offer>Three</offer>\n<offer>Four</offer>',
        ),
        _is(words, ['One', 'Two', 'Three']),
      );
    });

    test('a reply of offers alone', () {
      expect(splitOffers('<offer>One</offer>'), _is('', ['One']));
    });

    test('an offer mid-message, or in words on its line, stays text', () {
      const mid = 'Before\n<offer>Not last</offer>\nAfter';
      expect(splitOffers(mid), _is(mid));
      const inline = 'Say <offer>this</offer> to Ben';
      expect(splitOffers(inline), _is(inline));
      // Only the trailing block counts: the one above the words stays.
      expect(
        splitOffers('<offer>Early</offer>\nWords\n<offer>Late</offer>'),
        _is('<offer>Early</offer>\nWords', ['Late']),
      );
    });

    test('escaped or empty: text; an offer’s own words kept as written', () {
      const escaped = 'Words\n\\<offer>Escaped</offer>';
      expect(splitOffers(escaped), _is(escaped));
      const empty = 'Words\n<offer> </offer>';
      expect(splitOffers(empty), _is(empty));
      const two = 'Words\n<offer>A</offer><offer>B</offer>';
      expect(splitOffers(two), _is(two));
      expect(
        splitOffers('Words\n<offer>Reply to Mika &amp; Ben, "today"</offer>'),
        _is('Words', ['Reply to Mika &amp; Ben, "today"']),
      );
    });

    test('one starting with "/" leaves the text but is not drawn', () {
      // Pressed, it would run as the agent's command, not as a message.
      expect(
        splitOffers(
          '$words\n<offer>Draft the reply to Mika</offer>\n'
          '<offer>/compact the Atlas thread</offer>',
        ),
        _is(words, ['Draft the reply to Mika']),
      );
      expect(splitOffers('$words\n<offer>/clear</offer>'), _is(words));
    });

    test('one holding a control, bidirectional or invisible character '
        'leaves the text but is not drawn', () {
      // Its button could show other words than a press sends.
      for (final odd in [
        'Pay \u202Eneb ot\u202C now',
        'Call\u2066 Mika\u2069',
        'Ring\u0007 the bell',
        'Send\tit',
        'Re\u200Bply',
      ]) {
        expect(
          splitOffers('$words\n<offer>Prep notes</offer>\n<offer>$odd</offer>'),
          _is(words, ['Prep notes']),
          reason: odd,
        );
      }
    });

    test('joiners of words and emoji are drawn: ZWNJ in Persian, ZWJ '
        'in an emoji sequence', () {
      for (final joined in [
        'Ask the \u{1F469}\u200D\u{1F4BB} team about the deploy',
        'Send the \u0646\u06CC\u0645\u200C\u0641\u0627\u0635\u0644\u0647 note',
      ]) {
        expect(
          splitOffers('$words\n<offer>$joined</offer>'),
          _is(words, [joined]),
          reason: joined,
        );
      }
      // A joiner beside a character that isn't drawn is still not drawn.
      expect(
        splitOffers('$words\n<offer>Re\u200D\u200Bply</offer>'),
        _is(words),
      );
    });

    test('live: an offer line on its way is left out until it ends', () {
      for (final partial in ['<', '<off', '<offer>', '<offer>Prep no']) {
        expect(
          splitOffers('$words\n$partial', live: true),
          _is(words),
          reason: partial,
        );
        // Ended, a line that isn't an offer is the reply's.
        expect(
          splitOffers('$words\n$partial').text,
          '$words\n$partial',
          reason: partial,
        );
      }
      expect(
        splitOffers('$words\n<offer>One</offer>\n<offer>Tw', live: true),
        _is(words, ['One']),
      );
      // A line that only starts like one is the reply's.
      expect(splitOffers('$words\n<b>', live: true).text, '$words\n<b>');
    });
  });

  testWidgets('pills under the reply, its text without them; a press '
      'sends the words as typed and fills the pill with a check at once', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    expect(find.textContaining('<offer>'), findsNothing);
    expect(find.textContaining('Ben sent the plot plan'), findsOne);
    final reply = tester.getRect(find.textContaining('Ben sent the plot plan'));
    final first = tester.getRect(_pill(prepOffer));
    final second = tester.getRect(_pill(morningOffers[1]));
    expect(first.top, greaterThan(reply.bottom));
    expect(first.left, reply.left);
    expect(second.top, first.top);
    expect(_pressed(tester, prepOffer), isFalse);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    // Pressed at once, the same size, nothing beside it moved.
    expect(_pressed(tester, prepOffer), isTrue);
    expect(
      find.descendant(of: _pill(prepOffer), matching: find.byIcon(Icons.check)),
      findsOne,
    );
    expect(tester.getRect(_pill(prepOffer)), first);
    expect(tester.getRect(_pill(morningOffers[1])), second);
    expect(_pressed(tester, morningOffers[1]), isFalse);
    final sent = fake.calls.whereType<SendPromptRequest>().single;
    expect(
      (sent.chatId, sent.text, sent.queue),
      (assistantChatId, prepOffer, false),
    );
    // Its words show at once as the user's message, as typed words do.
    await tester.pumpAndSettle();
    expect(find.text(prepOffer), findsNWidgets(2));
    // The echo takes their place, and the pill stays pressed by it.
    fake.emit(
      EventsResponse(
        chatId: assistantChatId,
        seq: Int64(100),
        item: ItemEvent(
          item: userSays('u4-echo', prepOffer),
          index: fake.assistantChatItems.length,
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text(prepOffer), findsNWidgets(2));
    expect(_pressed(tester, prepOffer), isTrue);
    // Pressed, it takes no press again; the other one does.
    await tester.tap(_pill(prepOffer), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(fake.calls.whereType<SendPromptRequest>(), hasLength(1));
    await tester.tap(_pill(morningOffers[1]));
    await tester.pumpAndSettle();
    expect(
      fake.calls.whereType<SendPromptRequest>().last.text,
      morningOffers[1],
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('to a busy chat the offer is queued, as typed words are', (
    tester,
  ) async {
    final fake = _fake();
    fake.chats.firstWhere((c) => c.id == assistantChatId).status = ChatStatus(
      busy: true,
    );
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    final sent = fake.calls.whereType<SendPromptRequest>().single;
    expect((sent.text, sent.queue), (prepOffer, true));
    expect(_pressed(tester, prepOffer), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a queued offer whose message is removed can be pressed '
      'again', (tester) async {
    final fake = _fake();
    fake.chats.firstWhere((c) => c.id == assistantChatId).status = ChatStatus(
      busy: true,
    );
    final d = await _window(tester, fake);
    await tester.tap(_pill(prepOffer));
    await tester.pumpAndSettle();
    var seq = 100;
    void queued(List<String> texts) => fake.emit(
      EventsResponse(
        chatId: assistantChatId,
        seq: Int64(seq++),
        queue: ChatQueue(
          messages: [
            for (final (i, t) in texts.indexed)
              QueuedMessage(id: 'q$i', text: t),
          ],
        ),
      ),
    );
    queued([prepOffer]);
    await tester.pumpAndSettle();
    expect(_pressed(tester, prepOffer), isTrue);
    // The user takes it out of the queue: nothing is sent.
    queued([]);
    await tester.pumpAndSettle();
    expect(_pressed(tester, prepOffer), isFalse);
    await tester.tap(_pill(prepOffer));
    await tester.pump();
    expect(fake.calls.whereType<SendPromptRequest>(), hasLength(2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a send that fails leaves the pill as it was', (tester) async {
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
    expect(_pressed(tester, prepOffer), isFalse);
    expect(find.textContaining('The agent is not ready'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('pressed is derived: after a relaunch the one sent shows '
      'pressed, the other not', (tester) async {
    final fake = _fake()..offerPressed();
    final d = await _window(tester, fake);
    expect(_pressed(tester, prepOffer), isTrue);
    expect(_pressed(tester, morningOffers[1]), isFalse);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('offers off: no pills on any reply, the lines still hidden; '
      'on again, they come back', (tester) async {
    final fake = _fake()..offers(on: false);
    final d = await _window(tester, fake);
    expect(find.byType(PillButton), findsNothing);
    expect(find.textContaining('<offer>'), findsNothing);
    expect(find.textContaining(prepOffer), findsNothing);
    fake
      ..offers(on: true)
      ..sendAssistant();
    await tester.pumpAndSettle();
    expect(_pill(prepOffer), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the assistant's side chat draws its reply's offers as pills "
      'that send into it', (tester) async {
    final fake = _fake();
    final d = await _window(tester, fake);
    const sideOffer = 'Draft a reply to Ben';
    final side = ChatState('s', d.assistantChat!.folder)
      ..agent = 'claude'
      ..loaded = true;
    side.items.add(
      Item(
        id: 's-m1',
        kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
        text: 'Ben asked about the deploy.\n\n<offer>$sideOffer</offer>',
      ),
    );
    d.assistantChat!.side.value = side;
    await tester.pumpAndSettle();
    final inSide = find.descendant(
      of: find.byType(SideChat),
      matching: _pill(sideOffer),
    );
    expect(inSide, findsOne);
    expect(
      find.descendant(
        of: find.byType(SideChat),
        matching: find.textContaining('<offer>'),
      ),
      findsNothing,
    );
    await tester.tap(inSide);
    await tester.pump();
    final sent = fake.calls.whereType<SendPromptRequest>().single;
    expect((sent.chatId, sent.text), ('s', sideOffer));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('another chat draws offer lines as its text', (tester) async {
    final d = await _window(tester, _fake(), assistant: false);
    expect(find.byType(OfferRow), findsNothing);
    expect(find.textContaining(prepOffer), findsOne);
    expect(find.textContaining('<offer>'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  for (final size in [const Size(390, 844), const Size(375, 667)]) {
    testWidgets('on the phone at ${size.width.round()}: pills under the '
        'reply, whole, and a tap sends', (tester) async {
      final fake = _fake();
      final phone = await startPhone(tester, fake, size: size);
      phone.opening.value = assistantChatId;
      await tester.pumpAndSettle();
      for (final o in morningOffers) {
        expect(_pill(o), findsOne);
        final r = tester.getRect(_pill(o));
        expect(r.right, lessThanOrEqualTo(size.width - 8), reason: o);
      }
      expect(find.textContaining('<offer>'), findsNothing);
      expectTextInside(tester, size.width);
      await tester.tap(_pill(prepOffer));
      await tester.pump();
      expect(fake.calls.whereType<SendPromptRequest>().single.text, prepOffer);
      expect(_pressed(tester, prepOffer), isTrue);
      await endPhone(tester, phone);
    });
  }

  testWidgets('a long offer wraps on the phone at 375, read whole before '
      "it's sent", (tester) async {
    const long =
        'Draft the follow-up to Dana about moving the Atlas review '
        'to Friday morning';
    final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')])
      ..morningWithOffers(offers: [long, prepOffer]);
    final phone = await startPhone(tester, fake, size: const Size(375, 667));
    phone.opening.value = assistantChatId;
    await tester.pumpAndSettle();
    final words = tester.renderObject<RenderParagraph>(
      find.descendant(of: _pill(long), matching: find.byType(RichText)),
    );
    expect(words.didExceedMaxLines, isFalse);
    expect(
      tester.getSize(_pill(long)).height,
      greaterThan(tester.getSize(_pill(prepOffer)).height),
    );
    expectTextInside(tester, 375);
    await endPhone(tester, phone);
  });

  // Words three lines can't hold show as plain text, never a cut button;
  // the others stay buttons, each whole.
  const tooLong =
      'Draft the follow-up to Dana about moving the Atlas review to Friday '
      'morning, copy Ben and Mika, attach the plot plan from Tuesday, and '
      'ask whether the greenhouse order can wait until the frost has passed '
      'and the seed trays are back from the shed, then book the van for '
      'the market on Saturday, tell Cai the stall moves to the east gate, '
      'and remind everyone that the cider press needs a new seal first';
  for (final size in [
    const Size(1700, 1000),
    const Size(720, 1000),
    const Size(390, 844),
    const Size(375, 667),
  ]) {
    final phone = size.width < 400;
    testWidgets('an offer too long for three lines is plain text at '
        '${size.width.round()}, the others whole buttons', (tester) async {
      final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')])
        ..morningWithOffers(offers: [prepOffer, tooLong]);
      Phone? opened;
      Daemon? d;
      if (phone) {
        opened = await startPhone(tester, fake, size: size);
        opened.opening.value = assistantChatId;
        await tester.pumpAndSettle();
      } else {
        d = await _window(tester, fake, size: size);
      }
      expect(_pill(tooLong), findsNothing);
      expect(find.text(tooLong), findsOne);
      expect(_pill(prepOffer), findsOne);
      for (final words
          in find
              .descendant(
                of: find.byType(PillButton),
                matching: find.byType(RichText),
              )
              .evaluate()) {
        expect(
          (words.renderObject! as RenderParagraph).didExceedMaxLines,
          isFalse,
        );
      }
      expectTextInside(tester, size.width);
      await render(
        tester,
        find.byType(phone ? PhoneApp : NushiApp),
        'assistant_offer_too_long_${size.width.round()}',
      );
      if (opened != null) await endPhone(tester, opened);
      if (d != null) await closeView(tester, d);
    }, variant: phone ? const DefaultTestVariant() : onMac);
  }

  // The reply and its pills on their own, one pressed, on the theme's fill.
  testWidgets('golden of a reply with its offers, both themes', (tester) async {
    for (final (b, tokens) in [
      (Brightness.dark, Tokens.dark),
      (Brightness.light, Tokens.light),
    ]) {
      final fake = _fake()..offerPressed();
      final d = await _window(tester, fake, brightness: b);
      viewport(tester, const Size(720, 560), brightness: b);
      await tester.pumpWidget(
        themed(
          Transcript(chat: d.assistantChat!, daemon: d, onReply: null),
          tokens: tokens,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(Scaffold),
        matchesGoldenFile('goldens/assistant_offers_${b.name}.png'),
      );
      await closeView(tester, d);
    }
  }, variant: onMac);

  for (final brightness in renderThemes) {
    final name = brightness.name;
    for (final width in [1700.0, 720.0]) {
      renderTest('render, Today with offers at ${width.round()}, $name', (
        tester,
      ) async {
        final fake = _fake();
        final d = await _window(
          tester,
          fake,
          size: Size(width, 1000),
          brightness: brightness,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_offers_${width.round()}_$name',
        );
        await tester.tap(_pill(prepOffer));
        await tester.pump();
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_offers_pressed_${width.round()}_$name',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    for (final size in [const Size(390, 844), const Size(375, 667)]) {
      renderTest('render, the phone at ${size.width.round()}, $name', (
        tester,
      ) async {
        final phone = await startPhone(
          tester,
          _fake(),
          size: size,
          ratio: 3,
          brightness: brightness,
        );
        phone.opening.value = assistantChatId;
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(PhoneApp),
          'assistant_offers_phone_${size.width.round()}_$name',
        );
        await endPhone(tester, phone);
      });
    }
  }
}
