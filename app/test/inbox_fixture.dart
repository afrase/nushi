import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/phone.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// Invented chats for the phone's inbox tests and renders: some that need
// the user, one pinned that does and one that doesn't, two projects of one
// name, one asleep, one with no folder.

const seeds = '/Users/me/work/seeds';
const shop = '/Users/me/play/seeds';
const shed = '/Users/me/shed';

/// A status that waits on the user, as the daemon sends it: that it does,
/// not what for.
ChatStatus waits() => ChatStatus(
  busy: true,
  waiting: true,
  started: msAgo(const Duration(minutes: 2)),
);

/// [c] last touched [ago].
Chat touched(Chat c, Duration ago) => c..updatedUnixMs = msAgo(ago);

/// The chats on an ordinary day: [inboxChats] with nothing waiting.
List<Chat> dailyChats() => [
  for (final c in inboxChats())
    if (c.status.waiting) c..status = ChatStatus() else c,
];

List<Chat> inboxChats() => [
  touched(
    chat(
      'ask',
      'claude',
      'Plan the spring beds',
      folder: seeds,
      age: 300,
      status: waits(),
    ),
    const Duration(minutes: 4),
  ),
  touched(
    chat(
      'allow',
      'codex',
      'Check the soil readings before planting',
      folder: shed,
      age: 200,
      status: waits(),
    )..pin = 2,
    const Duration(minutes: 9),
  ),
  touched(
    chat(
      'run',
      'claude',
      'Water the ferns on a timer',
      folder: shed,
      age: 100,
      status: ChatStatus(
        busy: true,
        started: msAgo(const Duration(minutes: 1)),
      ),
    ),
    const Duration(minutes: 1),
  ),
  touched(
    chat('done', 'opencode', 'Sort the seed catalogue', folder: seeds, age: 400)
      ..done = true
      ..pin = 3
      ..color = 'green',
    const Duration(minutes: 20),
  ),
  touched(
    chat('idle', 'pig', 'Label the seed packets', folder: shop, age: 90)
      ..pin = 1,
    const Duration(hours: 2),
  ),
  touched(
    chat(
      'asleep',
      'claude',
      'Measure the shelves for the new pots',
      folder: shed,
      age: 900,
      status: ChatStatus(asleep: true),
    ),
    const Duration(hours: 6),
  ),
  touched(
    chat('loose', 'codex', 'Name the scarecrow', age: 950)..scratch = true,
    const Duration(hours: 9),
  ),
];

/// The chats shown as needing you, top to bottom.
List<String> needsShown(WidgetTester tester) => [
  for (final r in tester.widgetList<NeedsRow>(find.byType(NeedsRow))) r.chat.id,
];

/// The other chats shown, top to bottom.
List<String> restShown(WidgetTester tester) => [
  for (final r in tester.widgetList<ChatRow>(find.byType(ChatRow)))
    if (r.assistant) 'assistant' else r.chat.id,
];

/// Sends [c] to the app as the daemon does when it changes.
Future<void> sendChat(WidgetTester tester, FakeDaemon fake, Chat c) async {
  fake.emit(EventsResponse(chatId: c.id, chat: c));
  await tester.pump();
  await tester.pumpAndSettle();
}

/// Opens the search and types [query].
Future<void> searchFor(WidgetTester tester, String query) async {
  if (find.byType(TextField).evaluate().isEmpty) {
    await tester.tap(find.bySemanticsLabel('Search chats'));
    await tester.pumpAndSettle();
  }
  await tester.enterText(find.byType(TextField), query);
  await tester.pumpAndSettle();
}

/// The phone on [fake], its chats listed, with Reduce Motion.
Future<Phone> startInbox(WidgetTester tester, FakeDaemon fake) async {
  final phone = await startPhone(tester, fake, still: true);
  await tester.pumpAndSettle();
  return phone;
}

/// Picks Recent or Pinned.
Future<void> pickTab(WidgetTester tester, String name) async {
  await tester.tap(find.text(name));
  await tester.pumpAndSettle();
}

/// The scroll the chats are in.
ScrollableState inboxScroll(WidgetTester tester) => tester.state(
  find
      .descendant(
        of: find.byType(CustomScrollView),
        matching: find.byType(Scrollable),
      )
      .first,
);
