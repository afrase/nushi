import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/chat_tools.dart';

import 'fake_daemon.dart';
import 'from_chat_fixture.dart';
import 'harness.dart';

// The rows of Nushi's chat tools in the chat that called them (ADR 0170):
// "Messaged" and "Started a chat in" a project, the chat a link to it, a
// refusal under its row; and the renders of both chats, Mac and phone.

void main() {
  setUpAll(loadFonts);

  testWidgets("the sending chat's rows are named, the chat a link", (
    tester,
  ) async {
    final (_, d) = await openFromChats(
      tester,
      open: 'a',
      items: sendingItems(),
    );
    expect(find.text('Messaged'), findsOne);
    expect(find.widgetWithText(LinkText, 'Fix the menu page'), findsOne);
    expect(find.text('Started a chat in bakery-site:'), findsOne);
    expect(find.widgetWithText(LinkText, 'Price labels'), findsWidgets);
    // A refused send says why under its row, and names what it tried.
    expect(find.text('Message a chat'), findsOne);
    expect(
      find.text('No open chat has this id. chats_list lists them.'),
      findsOne,
    );
    // One on its way says so.
    expect(find.text('Messaging'), findsOne);
    await tester.tap(find.widgetWithText(LinkText, 'Fix the menu page'));
    await tester.pumpAndSettle();
    expect(d.selectedId, 'c');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("on the phone a started chat's row gives the project all "
      "the room the chat's name leaves", (tester) async {
    RenderParagraph words(Finder of) => tester.renderObject(
      find
          .descendant(of: of, matching: find.byType(RichText), matchRoot: true)
          .first,
    );
    final head = find.text('Started a chat in bakery-site:');
    final link = find.widgetWithText(LinkText, 'Price labels').first;
    // 430 wide, the whole line fits: nothing is cut. 390, it doesn't: the
    // short name stays whole and the project gives way only by what's
    // missing, with no gap between them.
    for (final (width, fits) in [(430.0, true), (390.0, false)]) {
      final fake = FakeDaemon(fromChatChats());
      fake.chatItems['a'] = sendingItems();
      final phone = await startPhone(tester, fake, size: Size(width, 844));
      phone.opening.value = 'a';
      await tester.pumpAndSettle();
      expect(words(head).didExceedMaxLines, !fits, reason: '$width');
      expect(words(link).didExceedMaxLines, isFalse, reason: '$width');
      final gap = tester.getRect(link).left - tester.getRect(head).right;
      expect(gap, lessThan(8), reason: '$width');
      await endPhone(tester, phone);
    }
  });

  test("a chat tool's words, without the app's chats", () {
    final send = sendingItems()[1];
    expect(chatToolWords(send), ('Messaged', 'Fix the menu page'));
    // A prompt names its chat from the app's chats alone, never from the
    // item's text: nothing has answered yet.
    expect(chatToolLine(send, ask: true), 'Message a chat');
    final asked = chatCall('t8', 'chat_new', {
      'text': 'Proof the rye.',
      'project': '/Users/me/bakery-site',
    }, status: 'pending');
    expect(chatToolLine(asked, ask: true), contains('/Users/me/bakery-site'));
    final start = sendingItems()[3];
    expect(chatToolProject(start), 'bakery-site');
    // Its title comes from the app, which names it once it's titled.
    expect(chatToolWords(start), ('Started a chat in bakery-site:', 'a chat'));
    final running = chatCall('t9', 'chat_new', {
      'text': 'Make the labels.',
    }, status: 'in_progress');
    expect(chatToolLine(running), 'Starting a chat');
  });

  test(
    'a started chat is named with the title, model and effort asked for',
    () {
      final items = splittingItems();
      // The app has no such chat here: its title is the call's.
      expect(chatToolWords(items[1]), (
        'Started a chat in bakery-site:',
        'Price labels',
      ));
      expect(
        chatToolLine(items[1]),
        'Started a chat in bakery-site on opus at high effort: Price labels',
      );
      expect(
        chatToolLine(items[3]),
        'Starting a chat on opencode/big-pickle: Rye shelf labels',
      );
      expect(chatToolLine(items[5]), 'Start a chat on opus: Bun shelf labels');
      expect(
        chatToolLine(items.last, ask: true),
        'Start a chat in $bakery on gpt-6-codex-mini at low effort: '
        'Bun shelf labels',
      );
      final effort = chatAsk('p2', 'chat_new', {
        'text': 'Go.',
        'effort': 'low',
      });
      expect(chatToolLine(effort, ask: true), 'Start a chat at low effort');
    },
  );

  test("a rename's words name both titles", () {
    final items = renamingItems();
    // Without the app's chats, only the answer knows the old title.
    expect(chatToolWords(items[1]), (
      'Renamed Price labels to',
      'Rye shelf labels',
    ));
    expect(chatToolLine(items[5]), 'Rename a chat to Oven timer, 2025');
    final own = chatAsk('p2', 'chat_rename', {'title': 'Menu'});
    expect(chatToolLine(own, ask: true), 'Rename this chat to Menu');
  });

  testWidgets('a rename links the chat, and its prompt says its title now', (
    tester,
  ) async {
    final (_, d) = await openFromChats(
      tester,
      open: 'a',
      items: renamingItems(),
    );
    expect(find.text('Renamed Price labels to'), findsOne);
    expect(
      find.text(
        'Rename Fix the menu page to Rye loaf listed twice on the menu page',
      ),
      findsOne,
    );
    final links = ChatToolLinks(d, chatId: 'a');
    final own = chatAsk('p2', 'chat_rename', {'title': 'Menu'});
    expect(
      chatToolLine(own, links: links, ask: true),
      'Rename Checkout rework to Menu',
    );
    // A chat the call already renamed doesn't read as renamed to itself.
    final late = chatCall('t9', 'chat_rename', {
      'id': 'c',
      'title': 'Fix the menu page',
    }, status: 'in_progress');
    expect(
      chatToolLine(late, links: links),
      'Renaming a chat to Fix the menu page',
    );
    await tester.tap(find.widgetWithText(LinkText, 'Rye shelf labels'));
    await tester.pumpAndSettle();
    expect(d.selectedId, 'p');
    await closeView(tester, d);
  }, variant: onMac);

  // A side session's calls are its chat's: the prompt names the chat whose
  // title it would replace, not the side chat it shows in.
  testWidgets("a side chat's rename names the chat it's beside", (
    tester,
  ) async {
    final (_, d) = await openFromChats(tester);
    d.chatOf('c')!.side.value = ChatState('s', bakery)
      ..agent = 'claude'
      ..loaded = true
      ..items.add(chatAsk('p1', 'chat_rename', {'title': 'Rye labels'}));
    await tester.pumpAndSettle();
    expect(find.text('Rename Fix the menu page to Rye labels'), findsOne);
    expect(find.text('Rename this chat to Rye labels'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a narrow row keeps a started chat's model and effort whole", (
    tester,
  ) async {
    final fake = FakeDaemon(fromChatChats());
    fake.chatItems['a'] = splittingItems();
    final phone = await startPhone(tester, fake);
    phone.opening.value = 'a';
    await tester.pumpAndSettle();
    for (final words in [
      'On opus at high effort',
      'On opencode/big-pickle',
      'On opus',
    ]) {
      final note = tester.renderObject<RenderParagraph>(
        find.descendant(of: find.text(words), matching: find.byType(RichText)),
      );
      expect(note.didExceedMaxLines, isFalse, reason: words);
    }
    await endPhone(tester, phone);
  });

  group('renders', () {
    for (final brightness in renderThemes) {
      final name = brightness.name;
      for (final width in [1700.0, 720.0]) {
        renderTest('the receiving chat at ${width.round()}, $name', (
          tester,
        ) async {
          final (_, d) = await openFromChats(
            tester,
            receiving: receiverBusy,
            queue: fromChatQueue,
            size: Size(width, 900),
            brightness: brightness,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'from-chat-received-${width.round()}-$name',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('the sending chat at ${width.round()}, $name', (
          tester,
        ) async {
          final (_, d) = await openFromChats(
            tester,
            open: 'a',
            items: sendingItems(),
            size: Size(width, 1100),
            brightness: brightness,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'from-chat-sending-${width.round()}-$name',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
      for (final width in [1700.0, 720.0]) {
        renderTest(
          'the receiving chat, a sender deleted, at ${width.round()}, $name',
          (tester) async {
            final (_, d) = await openFromChats(
              tester,
              items: receivedWithDeleted(),
              size: Size(width, 900),
              brightness: brightness,
            );
            await render(
              tester,
              find.byType(NushiApp),
              'from-chat-received-deleted-${width.round()}-$name',
            );
            await closeView(tester, d);
          },
          variant: onMac,
        );
      }
      for (final (what, items) in [
        ('chat-new-model', splittingItems),
        ('chat-rename', renamingItems),
      ]) {
        for (final width in [1700.0, 720.0]) {
          renderTest('$what at ${width.round()}, $name', (tester) async {
            final (_, d) = await openFromChats(
              tester,
              open: 'a',
              items: items(),
              size: Size(width, 900),
              brightness: brightness,
            );
            await render(
              tester,
              find.byType(NushiApp),
              '$what-${width.round()}-$name',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
        renderTest('the phone, $what, $name', (tester) async {
          final fake = FakeDaemon(fromChatChats());
          fake.chatItems['a'] = items();
          final phone = await startPhone(
            tester,
            fake,
            ratio: 3,
            brightness: brightness,
          );
          phone.opening.value = 'a';
          await tester.pumpAndSettle();
          expectTextInside(tester, 390);
          await render(tester, find.byType(PhoneApp), '$what-phone-$name');
          await endPhone(tester, phone);
        });
      }
      renderTest('the phone, a sender deleted, $name', (tester) async {
        final fake = FakeDaemon(fromChatChats());
        fake.chatItems['c'] = receivedWithDeleted();
        final phone = await startPhone(
          tester,
          fake,
          ratio: 3,
          brightness: brightness,
        );
        phone.opening.value = 'c';
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(PhoneApp),
          'from-chat-phone-received-deleted-$name',
        );
        await endPhone(tester, phone);
      });
      for (final open in ['c', 'a']) {
        renderTest('the phone, chat $open, $name', (tester) async {
          final fake = FakeDaemon(
            fromChatChats(receiving: open == 'c' ? receiverBusy : null),
          );
          fake.chatItems['c'] = receivedItems();
          fake.chatQueues['c'] = fromChatQueue;
          fake.chatItems['a'] = sendingItems();
          final phone = await startPhone(
            tester,
            fake,
            ratio: 3,
            brightness: brightness,
          );
          phone.opening.value = open;
          await tester.pumpAndSettle();
          expectTextInside(tester, 390);
          await render(
            tester,
            find.byType(PhoneApp),
            'from-chat-phone-${open == 'c' ? 'received' : 'sending'}-$name',
          );
          await endPhone(tester, phone);
        });
      }
    }
  });
}
