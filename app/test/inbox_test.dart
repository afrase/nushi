// The phone's inbox: what is in Needs you, Recent and Pinned and in what
// order, what a waiting chat says it asks, the search, and what is kept
// while a chat opens and closes over it or the link goes.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart' show ChatPhase;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/inbox.dart';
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

ScrollableState _list(WidgetTester tester) => tester.state(
  find
      .descendant(
        of: find.byType(CustomScrollView),
        matching: find.byType(Scrollable),
      )
      .first,
);

/// Sends the chat `ask` [status] alone, as the daemon does as it changes.
Future<void> _status(
  WidgetTester tester,
  FakeDaemon fake,
  ChatStatus status,
) async {
  fake.emit(EventsResponse(chatId: 'ask', status: status));
  await tester.pumpAndSettle();
}

final _pull = GitHubLink(repo: 'example/seeds', number: 12, pull: true);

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

  testWidgets('a waiting chat says that it waits, no more, and leaves the '
      'card for Recent once answered', (tester) async {
    final fake = FakeDaemon(inboxChats());
    final phone = await _start(tester, fake);
    expect(find.text('Waiting for your answer'), findsNWidgets(2));

    await sendChat(
      tester,
      fake,
      fake.chats.first
        ..status = ChatStatus()
        ..updatedUnixMs = msAgo(Duration.zero),
    );
    expect(find.text('Waiting for your answer'), findsOne);
    expect(needsShown(tester), ['allow']);
    expect(restShown(tester).first, 'ask');
    expect(
      find.descendant(of: find.byType(NeedsCard), matching: find.text('1')),
      findsOne,
    );
    await endPhone(tester, phone);
  });

  testWidgets('why a chat needs you follows it from a prompt to failed '
      'checks and back, though it needs you throughout', (tester) async {
    // Nothing but the flag changes, as with a prompt no turn of the user's
    // runs for.
    final prompt = ChatStatus(waiting: true);
    final fake = FakeDaemon([inboxChats().first..status = prompt]);
    final phone = await _start(tester, fake);
    final chat = phone.daemon!.chats['ask']!..failChecks([_pull]);
    await tester.pumpAndSettle();
    // The prompt first: it's what holds the agent.
    expect(find.text('Waiting for your answer'), findsOne);

    await _status(tester, fake, ChatStatus());
    expect(chat.phase, ChatPhase.waiting);
    expect(find.text('Pull request checks failed'), findsOne);
    expect(find.byIcon(Icons.error_outline), findsOne);
    await _status(tester, fake, prompt);
    expect(find.text('Waiting for your answer'), findsOne);
    expect(find.byIcon(Icons.error_outline), findsNothing);
    expect(needsShown(tester), ['ask']);
    await endPhone(tester, phone);
  });

  testWidgets('status events alone move a chat never opened in and out of '
      'the card, and as it goes it says what it said', (tester) async {
    final fake = FakeDaemon(inboxChats());
    final phone = await startPhone(tester, fake);
    await frames(tester, 30);
    for (final id in ['ask', 'allow']) {
      fake.emit(EventsResponse(chatId: id, status: ChatStatus()));
      // Every frame of its leaving, the card's own with the last one.
      for (var i = 0; i < 30; i++) {
        await tester.pump(const Duration(milliseconds: 16));
        expect(find.text('Pull request checks failed'), findsNothing);
        expect(find.byIcon(Icons.error_outline), findsNothing);
        expect(
          find.text('Waiting for your answer').evaluate().length,
          find.byType(NeedsRow).evaluate().length,
        );
      }
    }
    expect(find.byType(NeedsCard), findsNothing);

    // Several in a row, the last one standing: one row, not one each.
    for (final s in [waits(), ChatStatus(busy: true), waits(), waits()]) {
      fake.emit(EventsResponse(chatId: 'run', status: s));
      await tester.pump(const Duration(milliseconds: 16));
    }
    for (var i = 0; i < 30; i++) {
      await tester.pump(const Duration(milliseconds: 16));
    }
    expect(needsShown(tester), ['run']);
    expect(restShown(tester), isNot(contains('run')));
    expect(fake.calls.whereType<GetChatRequest>(), isEmpty);
    await endPhone(tester, phone);
  });

  testWidgets('the assistant that waits stays first, says so and is not '
      'in the card', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await _start(tester, fake);
    fake.emit(EventsResponse(chatId: assistantChatId, status: waits()));
    await tester.pumpAndSettle();
    expect(
      find.descendant(of: _row('Assistant'), matching: find.text('needs you')),
      findsOne,
    );
    expect(
      find.descendant(
        of: _row('Assistant'),
        matching: find.text('Waiting for your answer'),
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
    await tester.tap(find.text('Plan the spring beds'));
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
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -900));
    await tester.pumpAndSettle();
    final list = _list(tester);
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

  testWidgets('of a thousand chats only the rows by the screen are built, '
      'as they scroll, are searched and change', (tester) async {
    final fake = FakeDaemon([
      for (var i = 0; i < 1000; i++)
        // Some titles take two lines, so rows differ in height.
        chat(
          'c$i',
          'claude',
          'Row $i${i % 3 == 0 ? ' of the beds' * 4 : ''}',
          age: i,
        ),
    ]);
    final phone = await _start(tester, fake);
    final rows = find.byType(ChatRow, skipOffstage: false);
    void few(String when) =>
        expect(rows.evaluate().length, inInclusiveRange(1, 30), reason: when);
    few('at first');
    final list = _list(tester);
    for (var i = 0; i < 6; i++) {
      await tester.drag(find.byType(CustomScrollView), const Offset(0, -700));
      await tester.pump();
      few('scrolled');
    }
    await tester.pumpAndSettle();
    final read = list.position.pixels;
    final top = restShown(tester).first;
    expect(read, greaterThan(3000));

    // One far above changes: what's read stays where it is.
    await sendChat(tester, fake, fake.chats[2]..title = 'Another title');
    expect(list.position.pixels, read);
    few('changed');

    await searchFor(tester, 'row 9');
    expect(list.position.pixels, 0);
    few('searched');
    await tester.tap(find.bySemanticsLabel('Close search'));
    await tester.pumpAndSettle();
    expect(list.position.pixels, read);
    expect(restShown(tester).first, top);
    few('back');
    await endPhone(tester, phone);
  });

  testWidgets('the lists are made again for what moves or finds a chat, not '
      'for the rest of its look', (tester) async {
    final phone = await _start(tester, FakeDaemon(inboxChats()));
    final daemon = phone.daemon!;
    final made = <Inbox>[];
    await tester.pumpWidget(
      InboxBuilder(
        daemon: daemon,
        query: '',
        builder: (context, inbox) {
          made.add(inbox);
          return const SizedBox.shrink();
        },
      ),
    );
    final chat = daemon.chats['run']!;
    expect(made, hasLength(1));
    chat.status(ChatStatus(busy: true, canFork: true, background: 2));
    chat.look.notifyListeners();
    await tester.pump();
    expect(made, hasLength(1));
    // The link's word comes through, with the same lists.
    daemon.listChanged();
    await tester.pump();
    expect(made, hasLength(2));
    expect(made.last, same(made.first));
    chat
      ..title = 'Water the moss'
      ..look.notifyListeners();
    await tester.pump();
    expect(made, hasLength(3));
    expect(made.last, isNot(same(made.first)));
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

    // One was answered on the computer while it was away.
    fake.chats.first.status = ChatStatus();
    fake.down = false;
    await phone.link!.check(user: true);
    await tester.pumpAndSettle();
    expect(find.text('Connected'), findsOne);
    expect(needsShown(tester), ['allow']);
    expect(restShown(tester), contains('ask'));
    expect(fake.calls.whereType<GetChatRequest>(), isEmpty);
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
