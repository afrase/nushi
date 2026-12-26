import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/queue.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/transcript/from_chat_label.dart';

import 'fake_daemon.dart';
import 'from_chat_fixture.dart';
import 'harness.dart';

// A message another chat's agent sent (ADR 0170), as the app draws it:
// under that chat's "From" pill, which opens it, on the Mac, in the queue
// and on the phone; and the label of a turn another chat was told ended.

void main() {
  setUpAll(loadFonts);

  testWidgets("another chat's message is headed by its pill, with the "
      "chat's live title; a press opens that chat", (tester) async {
    final (fake, d) = await openFromChats(tester);
    // The sender was renamed since it sent: its title now.
    d.chats['a']!.title = 'Checkout and receipts';
    d.chats['a']!.notifyListeners();
    await tester.pumpAndSettle();
    expect(fromPill('From Checkout and receipts'), findsOne);
    expect(find.textContaining('Run the tests and fix'), findsOne);
    // The pill heads the message.
    expect(
      tester.getRect(find.byType(FromChatPill)).bottom,
      lessThan(tester.getRect(find.textContaining('Run the tests')).top),
    );
    await tester.tap(find.byType(FromChatPill));
    await tester.pumpAndSettle();
    expect(d.selectedId, 'a');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a deleted sender's pill says so and opens nothing; it "
      "stays solid, never the user's", (tester) async {
    final (_, d) = await openFromChats(
      tester,
      items: [fromCheckout('f1', 'Check the oven timer.', chatId: 'gone')],
    );
    expect(fromPill('From Checkout rework, deleted'), findsOne);
    final pill = tester.widget<NotePill>(
      find.descendant(
        of: find.byType(FromChatPill),
        matching: find.byType(NotePill),
      ),
    );
    expect(pill.tone, NoteTone.solid);
    expect(
      find.descendant(
        of: find.byType(FromChatPill),
        matching: find.byType(Pressable),
      ),
      findsNothing,
    );
    await tester.tap(find.byType(FromChatPill), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(d.selectedId, 'c');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an ended turn is a label in the column: the chat a link, '
      'how and when it ended', (tester) async {
    final (_, d) = await openFromChats(
      tester,
      open: 'a',
      items: sendingItems(),
    );
    final labels = find.byType(ChatEndedLabel);
    expect(labels, findsNWidgets(2));
    final at = msTime(msAgo(const Duration(minutes: 18)).toInt())!;
    final time = '${two(at.hour)}:${two(at.minute)}';
    expect(
      find.descendant(of: labels.first, matching: find.text('finished, $time')),
      findsOne,
    );
    expect(
      find.descendant(of: labels.last, matching: find.text('failed, $time')),
      findsOne,
    );
    await tester.tap(
      find.descendant(of: labels.first, matching: find.byType(LinkText)),
    );
    await tester.pumpAndSettle();
    expect(d.selectedId, 'p');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the queue shows a chat's message with its pill; it has "
      'Send now and Remove, and no edit', (tester) async {
    final (_, d) = await openFromChats(
      tester,
      receiving: receiverBusy,
      queue: fromChatQueue,
    );
    // The title alone beside the icon, the tooltip saying who sent it.
    final queued = find.descendant(
      of: find.byType(QueuePills),
      matching: fromPill('Checkout rework'),
    );
    expect(queued, findsOne);
    expect(find.byTooltip('From Checkout rework: open that chat'), findsOne);
    expect(find.text('Then check the seed list matches the menu.'), findsOne);
    // The text's tooltip is the message whole, to read before sending it.
    expect(
      find.byTooltip('Then check the seed list matches the menu.'),
      findsOne,
    );
    expect(find.byTooltip('Edit'), findsOne); // the user's own only
    expect(
      find.byTooltip('Send now: stop the turn and send it'),
      findsNWidgets(2),
    );
    expect(find.byTooltip('Remove'), findsNWidgets(2));
    await tester.tap(queued);
    await tester.pumpAndSettle();
    expect(d.selectedId, 'a');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on the phone: the pill heads the bubble, a tap opens the '
      'sender over it, and Back comes back; the label keeps to the column', (
    tester,
  ) async {
    final fake = FakeDaemon(fromChatChats());
    fake.chatItems['c'] = receivedItems();
    fake.chatItems['a'] = sendingItems();
    final phone = await startPhone(tester, fake);
    phone.opening.value = 'c';
    await tester.pumpAndSettle();
    expect(fromPill('From Checkout rework'), findsOne);
    await tester.tap(find.byType(FromChatPill));
    await tester.pumpAndSettle();
    expect(phone.onScreen, ['c', 'a']);
    final label = tester.getRect(find.byType(ChatEndedLabel).first);
    final reply = tester.getRect(find.textContaining('Reading it now'));
    expect(label.left, reply.left);
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pumpAndSettle();
    expect(phone.onScreen, ['c']);
    expect(fromPill('From Checkout rework'), findsOne);
    await endPhone(tester, phone);
  });
}
