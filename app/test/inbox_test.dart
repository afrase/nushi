// The phone's inbox: what is in Needs you, Recent and Pinned and in what
// order, what a waiting chat says it asks, the search, and what is kept
// while a chat opens and closes over it or the link goes.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/settings_screen.dart';
import 'package:nushi/theme/contrast.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

Future<Phone> _start(WidgetTester tester, FakeDaemon fake) async {
  final phone = await startPhone(tester, fake, still: true);
  await tester.pumpAndSettle();
  return phone;
}

Future<void> _tab(WidgetTester tester, String name) async {
  await tester.tap(find.text(name));
  await tester.pumpAndSettle();
}

/// The whole row [text] is on.
Finder _row(String text) => find.ancestor(
  of: find.text(text),
  matching: find.byWidgetPredicate((w) => w is ChatRow || w is NeedsRow),
);

void main() {
  setUpAll(loadFonts);

  testWidgets('each chat is in one place: those that need you, then the '
      'rest, the last touched first; Pinned keeps the pins’ order', (
    tester,
  ) async {
    final fake = FakeDaemon([
      ...inboxChats(),
      chat('gone', 'claude', 'An archived chat')..archived = true,
    ])..assistantOn();
    final phone = await _start(tester, fake);
    expect(needsShown(tester), ['ask', 'allow']);
    expect(restShown(tester), [
      'assistant',
      'run',
      'done',
      'idle',
      'asleep',
      'loose',
    ]);
    // Pinned or not is said where both are.
    expect(find.byIcon(Icons.push_pin), findsNWidgets(2));

    await _tab(tester, 'Pinned');
    expect(needsShown(tester), ['ask', 'allow']);
    expect(restShown(tester), ['assistant', 'idle', 'done']);
    expect(find.byIcon(Icons.push_pin), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('chats touched at the same moment keep one order', (
    tester,
  ) async {
    Chat same(String id) => chat(id, 'claude', 'Chat $id')
      ..createdUnixMs = msAgo(const Duration(hours: 1))
      ..updatedUnixMs = msAgo(const Duration(minutes: 1));
    final at = same('a');
    final fake = FakeDaemon([
      for (final id in ['c', 'a', 'b'])
        same(id)
          ..createdUnixMs = at.createdUnixMs
          ..updatedUnixMs = at.updatedUnixMs,
    ]);
    final phone = await _start(tester, fake);
    expect(restShown(tester), ['a', 'b', 'c']);
    await endPhone(tester, phone);
  });

  testWidgets('a waiting chat says what it asks, and the next prompt when '
      'that one is answered, though it goes on waiting', (tester) async {
    final chats = inboxChats();
    final fake = FakeDaemon(chats);
    final phone = await _start(tester, fake);
    expect(find.text('Which bed gets the beans first?'), findsOne);
    expect(find.text('Run the soil tests'), findsOne);
    expect(find.bySemanticsLabel(RegExp('Permission')), findsOne);

    final ask = chats.first;
    await sendChat(tester, fake, ask..status = asksPermission('Edit beds.md'));
    expect(find.text('Which bed gets the beans first?'), findsNothing);
    expect(find.text('Edit beds.md'), findsOne);

    // Answered: it leaves the card for Recent, first as last touched.
    await sendChat(
      tester,
      fake,
      ask
        ..status = ChatStatus()
        ..updatedUnixMs = msAgo(Duration.zero),
    );
    expect(find.text('Edit beds.md'), findsNothing);
    expect(needsShown(tester), ['allow']);
    expect(restShown(tester).first, 'ask');
    expect(
      find.descendant(of: find.byType(NeedsCard), matching: find.text('1')),
      findsOne,
    );
    await endPhone(tester, phone);
  });

  testWidgets('without the words, it says the kind; from an older daemon, '
      'only that it waits', (tester) async {
    final fake = FakeDaemon([
      chat('q', 'claude', 'One', status: asksQuestion('')),
      chat('p', 'claude', 'Two', status: asksPermission('')),
      chat('o', 'claude', 'Three', status: ChatStatus(waiting: true)),
    ]);
    final phone = await _start(tester, fake);
    for (final (title, words) in [
      ('One', 'Has a question'),
      ('Two', 'Asks for permission'),
      ('Three', 'Waiting for your answer'),
    ]) {
      expect(
        find.descendant(of: _row(title), matching: find.text(words)),
        findsOne,
      );
    }
    await endPhone(tester, phone);
  });

  testWidgets('the assistant that waits stays first, says what it asks and '
      'is not in the card', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await _start(tester, fake);
    phone.daemon!.assistantChat!.status(asksQuestion('Water today?'));
    phone.daemon!.assistantChat!.look.notifyListeners();
    await tester.pumpAndSettle();
    expect(
      find.descendant(of: _row('Assistant'), matching: find.text('needs you')),
      findsOne,
    );
    expect(
      find.descendant(
        of: _row('Assistant'),
        matching: find.text('Water today?'),
      ),
      findsOne,
    );
    expect(needsShown(tester), ['ask', 'allow']);
    await endPhone(tester, phone);
  });

  testWidgets('listing asks the daemon for no transcript; only opening a '
      'chat says it shows', (tester) async {
    final fake = FakeDaemon(inboxChats());
    final phone = await _start(tester, fake);
    expect(fake.calls.whereType<GetChatRequest>(), isEmpty);
    expect(
      fake.calls.whereType<SetDeviceViewRequest>().where(
        (r) => r.chatId.isNotEmpty,
      ),
      isEmpty,
    );
    await tester.tap(find.text('Which bed gets the beans first?'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatScreen), findsOne);
    expect(fake.calls.whereType<SetDeviceViewRequest>().last.chatId, 'ask');
    await endPhone(tester, phone);
  });

  testWidgets('the search matches titles, projects and agents, each word of '
      'it, and says when nothing does', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await _start(tester, fake);
    for (final (query, needs, rest) in [
      ('FERNS', <String>[], ['run']),
      ('play', <String>[], ['idle']),
      ('shed claude', <String>[], ['run', 'asleep']),
      ('no folder', <String>[], ['loose']),
      ('spring', ['ask'], <String>[]),
      ('assist', <String>[], ['assistant']),
    ]) {
      await searchFor(tester, query);
      expect(needsShown(tester), needs, reason: query);
      expect(restShown(tester), rest, reason: query);
    }
    await searchFor(tester, 'spring');
    expect(find.text('No other matches'), findsOne);
    await searchFor(tester, 'zebra');
    expect(find.text('No matching chats'), findsOne);

    await tester.tap(find.bySemanticsLabel('Close search'));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsNothing);
    expect(needsShown(tester), ['ask', 'allow']);
    await endPhone(tester, phone);
  });

  testWidgets('the search, the tab and the place read to are there on Back, '
      'with no field focused', (tester) async {
    final fake = FakeDaemon([
      for (var i = 0; i < 40; i++)
        chat('c$i', 'claude', 'Row $i', age: i)..pin = i + 1,
    ]);
    final phone = await _start(tester, fake);
    await _tab(tester, 'Pinned');
    await tester.drag(find.byType(ListView), const Offset(0, -900));
    await tester.pumpAndSettle();
    final list = tester.state<ScrollableState>(
      find
          .descendant(
            of: find.byType(ListView),
            matching: find.byType(Scrollable),
          )
          .first,
    );
    final read = list.position.pixels;
    expect(read, greaterThan(500));

    await searchFor(tester, 'row 3');
    expect(list.position.pixels, 0);
    await tester.tap(find.text('Row 3'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatScreen), findsOne);
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pumpAndSettle();
    final field = tester.widget<TextField>(find.byType(TextField));
    expect(field.controller!.text, 'row 3');
    expect(field.focusNode!.hasFocus, isFalse);

    await tester.tap(find.bySemanticsLabel('Close search'));
    await tester.pumpAndSettle();
    expect(list.position.pixels, read);
    // The Pinned tab still: no row says it's pinned.
    expect(find.byIcon(Icons.push_pin), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a tab with nothing says so', (tester) async {
    final chats = inboxChats();
    final fake = FakeDaemon([chats[1]]);
    final phone = await _start(tester, fake);
    expect(find.text('No other chats'), findsOne);
    await _tab(tester, 'Pinned');
    expect(find.text('No other pinned chats'), findsOne);
    await sendChat(tester, fake, chats[1]..pin = 0);
    expect(find.text('No pinned chats'), findsOne);
    await endPhone(tester, phone);
  });

  testWidgets('the link down: the chats stay, New chat is off and the bar '
      'says it isn’t connected; back up, what changed meanwhile shows', (
    tester,
  ) async {
    final fake = FakeDaemon(inboxChats());
    final phone = await _start(tester, fake);
    expect(find.text('Your Mac'), findsOne);
    expect(find.text('Connected'), findsOne);
    fake.down = true;
    await phone.link!.check();
    await tester.pumpAndSettle();
    expect(find.text('Not connected'), findsOne);
    expect(needsShown(tester), ['ask', 'allow']);
    await tester.tap(find.text('New chat'), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(find.byType(NewChatScreen), findsNothing);

    // Another prompt took the first one's place while it was away.
    fake.chats.first.status = asksQuestion('Peas or beans?');
    fake.down = false;
    await phone.link!.check(user: true);
    await tester.pumpAndSettle();
    expect(find.text('Connected'), findsOne);
    expect(find.text('Peas or beans?'), findsOne);
    expect(find.text('Which bed gets the beans first?'), findsNothing);
    await endPhone(tester, phone, wait: const Duration(seconds: 40));
  });

  testWidgets('the computer in the bar opens Settings', (tester) async {
    final phone = await _start(tester, FakeDaemon(inboxChats()));
    await tester.tap(find.text('Your Mac'));
    await tester.pumpAndSettle();
    expect(find.byType(SettingsScreen), findsOne);
    await endPhone(tester, phone);
  });

  test('the Needs you card’s words read on its wash in every theme', () {
    for (final c in builtInThemes) {
      for (final t in [c.light, c.dark]) {
        for (final ink in [t.needs, t.text, t.textSecondary]) {
          expect(
            contrast(ink, t.needsWash),
            greaterThanOrEqualTo(4.5),
            reason: '${c.id} ${t.brightness.name}',
          );
        }
      }
    }
  });
}
