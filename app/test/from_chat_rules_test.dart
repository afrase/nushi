import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/rewind.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/offers.dart';
import 'package:nushi/transcript/turn_retry.dart';

import 'fake_daemon.dart';
import 'from_chat_fixture.dart';

// A message another chat's agent sent (ADR 0170) isn't the user's: no
// rewind to it, no Stop taking it back, no Try again sending it as the
// user's, no echo of the box's message, and no answer to the assistant's
// offers.

void main() {
  test("another chat's message isn't the user's: no rewind, no Stop "
      'taking it back, no Try again, no echo of the box', () {
    final chat = ChatState('c', bakery)
      ..canRewind = true
      ..items.addAll([
        agentSays('m1', 'Done.'),
        fromCheckout('f1', 'Run the tests.'),
      ]);
    final item = chat.items.last;
    expect(canRewindTo(chat, item), isFalse);
    expect(canRewindTo(chat, item.deepCopy()..clearFromChat()), isTrue);
    expect(unanswered(chat), isFalse);
    // Its turn failed with nothing done: nothing to try again as the
    // user's.
    chat.items.add(
      Item(id: 'n1', kind: ItemKind.ITEM_KIND_NOTICE, status: 'turn_failed'),
    );
    expect(failedTurnRetry(chat, chat.items.last), isNull);
    // The box's message on its way isn't taken for it.
    final sent = chat.outbox.send('Run the tests.', const []);
    chat.outbox.adopt(fromCheckout('f2', 'Run the tests.'));
    expect(chat.outbox.sending.map((s) => s.id), [sent.id]);
  });

  test("the assistant's offers stay through another chat's message, "
      "and go with the user's", () {
    final reply = agentSays('m1', 'Done.\n\n<offer>Water the ferns</offer>');
    final chat = ChatState('as', '/Users/me/.nushi')
      ..items.addAll([reply, fromCheckout('f1', 'The seed list is in.')]);
    expect(offersShown(chat, reply), isTrue);
    chat.queue = [fromChatQueue.first];
    expect(offersShown(chat, reply), isTrue);
    chat.queue = fromChatQueue;
    expect(offersShown(chat, reply), isFalse);
    chat
      ..queue = []
      ..items.add(userSays('u2', 'Thanks.'));
    expect(offersShown(chat, reply), isFalse);
  });
}
