import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/from_chat_label.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Chats messaging each other (ADR 0170), invented: a "bakery-site"
// project whose "Fix the menu page" chat got a message from "Checkout
// rework", which sent it and started "Price labels"; "Price labels"
// finished and failed once, and the old "Oven timer" chat is gone.

/// The bakery's folder.
const bakery = '/Users/me/bakery-site';

/// The chats: the receiver `c`, the sender `a`, the chat it started `p`.
List<Chat> fromChatChats({ChatStatus? receiving}) => [
  chat('c', 'claude', 'Fix the menu page', folder: bakery, status: receiving),
  chat('a', 'claude', 'Checkout rework', folder: bakery, age: 30),
  chat('p', 'codex', 'Price labels', folder: bakery, age: 5)..startedBy = 'a',
];

/// The app on chat [open] of [fromChatChats], its items [items] (the
/// receiver's by default) and its queue [queue].
Future<(FakeDaemon, Daemon)> openFromChats(
  WidgetTester tester, {
  String open = 'c',
  List<Item>? items,
  List<QueuedMessage>? queue,
  ChatStatus? receiving,
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  final fake = FakeDaemon(fromChatChats(receiving: receiving));
  fake.chatItems[open] = items ?? receivedItems();
  if (queue != null) fake.chatQueues[open] = queue;
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  if (open != 'c') {
    d.select(open);
    await tester.pumpAndSettle();
  }
  return (fake, d);
}

/// A turn running in the receiver, for its queue.
ChatStatus get receiverBusy =>
    ChatStatus(busy: true, started: msAgo(const Duration(seconds: 40)));

/// The receiver's queue: `a`'s message behind the running turn, then the
/// user's own.
List<QueuedMessage> get fromChatQueue => [
  QueuedMessage(
    id: 'q1',
    text: 'Then check the seed list matches the menu.',
    fromChat: FromChat(id: 'a', title: 'Checkout rework'),
  ),
  QueuedMessage(id: 'q2', text: 'And the opening hours.'),
];

/// The words [words] in a [FromChatPill].
Finder fromPill(String words) =>
    find.descendant(of: find.byType(FromChatPill), matching: find.text(words));

/// A message `a` sent, as the receiver's item [id].
Item fromCheckout(String id, String text, {String chatId = 'a'}) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_USER_MESSAGE,
  text: text,
  rewindable: true,
  fromChat: FromChat(id: chatId, title: 'Checkout rework'),
  sent: msAgo(const Duration(minutes: 20)),
);

/// The label of `p`'s turn ending, [ended] "done" or "failed", at 11:42.
Item priceLabelsEnded(String id, {String ended = 'done'}) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_USER_MESSAGE,
  fromChat: FromChat(id: 'p', title: 'Price labels', ended: ended),
  sent: msAgo(const Duration(minutes: 18)),
);

/// The receiver's transcript: the user's own message and its answer, then
/// `a`'s message and the answer to it.
List<Item> receivedItems() => [
  userSays('u1', 'The menu page lists the rye loaf twice.'),
  agentSays('m1', 'Fixed: the rye loaf shows once now.'),
  fromCheckout(
    'f1',
    'Run the tests and fix what fails. The price labels moved to their '
        'own chat.',
  ),
  agentSays('m2', 'Running the tests now.'),
];

/// The receiver's transcript, then a message from a chat since deleted
/// and the answer to it.
List<Item> receivedWithDeleted() => [
  ...receivedItems(),
  fromCheckout('f2', 'Check the oven timer too.', chatId: 'gone'),
  agentSays('m3', 'The oven timer reads right.'),
];

/// A call of Nushi's chat tool [tool] with [args], answered [result]
/// (JSON, or a refusal's words when [status] is failed).
Item chatCall(
  String id,
  String tool,
  Map<String, Object> args, {
  Object? result,
  String status = 'completed',
}) => mcpCall(
  id,
  'nushi',
  tool,
  args,
  status: status,
  text: switch (result) {
    null => '',
    final String s => s,
    _ => jsonEncode(result),
  },
);

/// The sender's transcript: it messaged `c`, started `p`, a send that was
/// refused, one on its way, then the ended labels of `p`.
List<Item> sendingItems() => [
  userSays('u1', 'Split off the price labels and have the menu chat test.'),
  chatCall(
    't1',
    'chat_send',
    {'id': 'c', 'text': 'Run the tests and fix what fails.'},
    result: {'status': 'sent', 'title': 'Fix the menu page'},
  ),
  agentSays('m1', 'Sent. Now the price labels.'),
  chatCall(
    't2',
    'chat_new',
    {'text': 'Make the price labels.', 'agent': 'Codex', 'notify': true},
    result: {
      'id': 'p',
      'project': bakery,
      'agent': 'Codex',
      'state': 'working',
    },
  ),
  agentSays('m2', 'Started. And the oven timer chat?'),
  chatCall(
    't3',
    'chat_send',
    {'id': 'gone', 'text': 'Check the oven timer.'},
    status: 'failed',
    result: 'No open chat has this id. chats_list lists them.',
  ),
  agentSays('m3', 'That chat is gone. I will wait for the labels.'),
  priceLabelsEnded('e1'),
  agentSays('m4', 'Price labels finished. Reading it now.'),
  priceLabelsEnded('e2', ended: 'failed'),
  chatCall('t4', 'chat_send', {
    'id': 'p',
    'text': 'Try the labels again.',
  }, status: 'in_progress'),
];

/// A permission prompt for a call of Nushi's chat tool [tool] with [args].
Item chatAsk(String id, String tool, Map<String, Object> args) =>
    chatCall(id, tool, args, status: 'pending')
      ..kind = ItemKind.ITEM_KIND_PERMISSION
      ..options.addAll([
        Option(id: 'y', name: 'Allow once'),
        Option(id: 'n', name: 'Reject'),
      ]);

/// The sender's transcript once it splits a job over chats it titles and
/// picks a model for: one started, one on its way, one refused for a model
/// Codex doesn't offer, and one that asks first.
List<Item> splittingItems() => [
  userSays('u1', 'Split the labels up: one chat for each shelf.'),
  chatCall(
    't1',
    'chat_new',
    {
      'text': 'Make the price labels.',
      'title': 'Price labels',
      'model': 'opus',
      'effort': 'high',
    },
    result: {
      'id': 'p',
      'project': bakery,
      'agent': 'Codex',
      'model': 'opus',
      'effort': 'high',
      'state': 'working',
    },
  ),
  agentSays('m1', 'Started. Next the rye shelf.'),
  chatCall('t2', 'chat_new', {
    'text': 'Make the rye labels.',
    'title': 'Rye shelf labels',
    'model': 'opencode/big-pickle',
  }, status: 'in_progress'),
  agentSays('m2', 'And the buns, with Codex.'),
  chatCall(
    't3',
    'chat_new',
    {
      'text': 'Make the bun labels.',
      'title': 'Bun shelf labels',
      'agent': 'Codex',
      'model': 'opus',
    },
    status: 'failed',
    result:
        "No chat was started: Codex doesn't offer that model. It offers: "
        'gpt-6-codex; gpt-6-codex-mini (GPT-6 Codex Mini).',
  ),
  agentSays('m3', 'Codex has no opus. I will start that one on its own model.'),
  chatAsk('p1', 'chat_new', {
    'text': 'Make the bun labels.',
    'title': 'Bun shelf labels',
    'project': bakery,
    'agent': 'Codex',
    'model': 'gpt-6-codex-mini',
    'effort': 'low',
  }),
];

/// The sender's transcript once it was asked to rename chats: one renamed,
/// its own, one refused, one on its way, and one that asks first.
List<Item> renamingItems() => [
  userSays('u1', 'Name the label chats for their shelves.'),
  chatCall(
    't1',
    'chat_rename',
    {'id': 'p', 'title': 'Rye shelf labels'},
    result: {'id': 'p', 'title': 'Rye shelf labels', 'old': 'Price labels'},
  ),
  agentSays('m1', 'Done. This chat too.'),
  chatCall(
    't2',
    'chat_rename',
    {'title': 'Checkout rework'},
    result: {'id': 'a', 'title': 'Checkout rework', 'old': 'Basket page'},
  ),
  agentSays('m2', 'And the old oven chat.'),
  chatCall(
    't3',
    'chat_rename',
    {'id': 'gone', 'title': 'Oven timer, 2025'},
    status: 'failed',
    result:
        'That chat is archived. Bring it back first with chats_archive, '
        'archived false.',
  ),
  agentSays('m3', 'That one is archived. Last, the menu.'),
  chatCall('t4', 'chat_rename', {
    'id': 'c',
    'title': 'Rye loaf listed twice on the menu page',
  }, status: 'in_progress'),
  chatAsk('p1', 'chat_rename', {
    'id': 'c',
    'title': 'Rye loaf listed twice on the menu page',
  }),
];
