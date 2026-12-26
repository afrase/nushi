import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/chat_tools.dart';
import 'package:nushi/transcript/chats_call.dart';
import 'package:nushi/transcript/chats_words.dart';

import 'fake_daemon.dart';
import 'from_chat_fixture.dart' show chatAsk, chatCall;
import 'harness.dart';
import 'several_chats_fixture.dart';

// The rows and prompts of the tools that change several chats at once (ADR
// 0174): what they did, the titles as links, and what was left alone.

/// Names the shop's chats, called from Shop tidy.
final _names = ChatNames((id) => shopChats[id], self: 'tidy', own: 'tidy');

/// A row's line, then what stands under it.
List<String> _row(Item it) => [
  chatToolLine(it),
  ...chatsNotes(ChatsCall.of(it)!, _names),
];

String _ask(String tool, Map<String, Object> args) =>
    chatsAsk(ChatsCall.of(chatAsk('p', tool, args))!, _names);

void main() {
  setUpAll(loadFonts);

  test('a row says what was done, and what it can’t say under it', () {
    expect(_row(archivedOne()), [
      'Archived Price labels',
      'Its last answer is not read yet',
    ]);
    expect(_row(archivedTwelve()), [
      'Archived 12 chats',
      '2 not read yet: Menu photos, Sunday shifts',
      'Left alone: Oven timer (it is working)',
    ]);
    expect(_row(broughtBack()), ['Brought back Rye test']);
    expect(_row(archivedItself()), ['Archives this chat when the turn ends']);
    expect(_row(deletedThree()), [
      'Deleted 3 chats',
      '1 not read: Rye proofing',
      '3 files of a scratch folder went with them',
      'Worktree rye-proofing stays, on branch nushi/rye-proofing, used by Rye test',
    ]);
    expect(_row(putOnOpus()), ['Put Bun shelf labels on opus at high effort']);
    expect(_row(changedThree()), [
      'Changed 3 chats',
      'Pinned, put on opus',
      'Model or effort changes when the turn ends: Rye test',
      "Only in part: Oven timer (its agent couldn't start)",
    ]);
    expect(_row(failedArchive()), ['Archive a chat']);
  });

  test('a row for each change, on its way and done', () {
    String line(Map<String, Object> args, {bool done = true, int n = 1}) =>
        chatToolLine(
          chatCall(
            't',
            'chats_update',
            {'ids': shopChats.keys.take(n).toList(), ...args},
            status: done ? 'completed' : 'in_progress',
            result: done
                ? {
                    'changed': [
                      for (final id in shopChats.keys.take(n)) said(id),
                    ],
                  }
                : null,
          ),
        );
    expect(line({'pinned': true}), 'Pinned Price labels');
    expect(line({'pinned': false}, n: 2), 'Unpinned 2 chats');
    expect(line({'color': 'amber'}, n: 2), 'Colored 2 chats amber');
    expect(line({'color': 'none'}), 'Took the color off Price labels');
    expect(line({'effort': 'low'}), 'Put Price labels at low effort');
    expect(line({'stop': true}), 'Stopped Price labels');
    expect(line({'stop': true}, done: false, n: 2), 'Stopping 2 chats');
    expect(line({'pinned': true}, done: false), 'Pinning a chat');
  });

  test('of a chat changed only in part, what of it did', () {
    final it = chatCall(
      't',
      'chats_update',
      {
        'ids': ['oven'],
        'stop': true,
        'color': 'amber',
      },
      result: {
        'changed': [said('oven')],
        'left': [
          said('oven', {'why': "Nushi couldn't color it"}),
        ],
      },
    );
    expect(_row(it), [
      'Stopped Oven timer',
      "Only in part: Oven timer (Nushi couldn't color it)",
    ]);
  });

  test('a model that waits for the turn to end says so', () {
    final it = chatCall(
      't',
      'chats_update',
      {'model': 'opus'},
      result: {
        'changed': [
          said('tidy', {
            'was': {'model': 'sonnet'},
            'later': true,
          }),
        ],
      },
    );
    expect(_row(it), [
      'Put Shop tidy on opus',
      'The model or effort changes when its turn ends',
    ]);
  });

  test('an answer cut short leaves the chats the call names', () {
    final it = chatCall('t', 'chats_archive', {
      'ids': ['price', 'rye', 'rye'],
    }, result: '{"changed":[{"id":"price","tit');
    expect(_row(it), ['Archived 2 chats']);
    expect(chatToolNoted(it), isFalse);
  });

  test('a prompt names the chats, and all it does to them', () {
    expect(
      _ask('chats_archive', {
        'ids': ['price', 'photos', 'rye'],
      }),
      'Archive Price labels, Menu photos and Rye test',
    );
    expect(_ask('chats_archive', {}), 'Archive this chat when the turn ends');
    expect(
      _ask('chats_archive', {
        'ids': ['rye'],
        'archived': false,
      }),
      'Bring back Rye test',
    );
    expect(
      _ask('chats_delete', {
        'ids': [...shopChats.keys.take(4), 'who'],
        'stop': true,
      }),
      'Delete 5 chats and end what runs there\n'
      'Price labels\nMenu photos\nRye test\nOpening hours page\n'
      '1 unknown chat',
    );
    expect(
      _ask('chats_delete', {
        'ids': ['price', 'who', 'where'],
      }),
      'Delete Price labels and 2 unknown chats',
    );
    expect(
      _ask('chats_delete', {
        'ids': ['who'],
      }),
      'Delete a chat',
    );
    // What isn't known is never taken for the chat that asks.
    const which = "The agent didn't say which chats.";
    expect(_ask('chats_delete', {}), 'Delete chats\n$which');
    for (final (tool, verb) in [
      ('chats_delete', 'Delete'),
      ('chats_archive', 'Archive'),
    ]) {
      for (final input in ['', '{"ids":["pri']) {
        final it = chatAsk('p', tool, {})..input = input;
        expect(chatsAsk(ChatsCall.of(it)!, _names), '$verb chats\n$which');
        expect(
          chatToolLine(it..status = 'in_progress'),
          isNot(contains('this')),
        );
      }
    }
    expect(_ask('chats_archive', {}), 'Archive this chat when the turn ends');
    expect(
      _ask('chats_update', {
        'ids': ['price', 'rye'],
        'stop': true,
        'color': 'amber',
        'model': 'opus',
      }),
      'Change Price labels and Rye test: stop, color amber, put on opus',
    );
    expect(_ask('chats_update', {'pinned': true}), 'Pin this chat');
  });

  testWidgets('the titles are links, a deleted chat’s plain text', (
    tester,
  ) async {
    final (_, d) = await openTidy(
      tester,
      tidyRows(),
      size: const Size(1700, 1400),
    );
    expect(find.text('Archived 12 chats'), findsOne);
    // The unread ones first, then as many as three lines hold.
    expect(find.widgetWithText(LinkText, 'Sunday shifts'), findsOne);
    expect(find.widgetWithText(LinkText, 'Till receipt wording'), findsOne);
    expect(find.text('Menu draft'), findsOne);
    expect(find.widgetWithText(LinkText, 'Menu draft'), findsNothing);
    // One chat is a link in its row.
    expect(find.text('Brought back'), findsOne);
    expect(find.text('on opus at high effort'), findsOne);
    expect(
      find.text('Nothing was archived. “Oven timer”: it is working.'),
      findsOne,
    );
    // Renamed since, it goes by its name now.
    d.chatOf('sundays')!.title = 'Sunday rota';
    await tester.tap(find.widgetWithText(LinkText, 'Till receipt wording'));
    await tester.pumpAndSettle();
    expect(d.selectedId, 'till');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on the phone the titles end after three lines, and nothing '
      'runs past the edge', (tester) async {
    final phone = await startPhone(tester, tidyDaemon([archivedTwelve()]));
    phone.opening.value = 'tidy';
    await tester.pumpAndSettle();
    final more = find.textContaining(RegExp(r'^and \d+ more$'));
    expect(more, findsOne);
    final first = tester.getRect(find.widgetWithText(LinkText, 'Menu photos'));
    final last = tester.getRect(more);
    expect(last.bottom, lessThanOrEqualTo(first.top + first.height * 3));
    final shown = find.byType(LinkText).evaluate().length;
    expect(tester.widget<Text>(more).data, 'and ${12 - shown} more');
    expect(last.right, lessThan(390));
    await endPhone(tester, phone);
  });

  testWidgets('a narrow row keeps what follows the chat’s title', (
    tester,
  ) async {
    final phone = await startPhone(tester, tidyDaemon([putOnOpus()]));
    phone.opening.value = 'tidy';
    await tester.pumpAndSettle();
    final tail = tester.renderObject<RenderParagraph>(
      find.descendant(
        of: find.text('on opus at high effort'),
        matching: find.byType(RichText),
      ),
    );
    expect(tail.didExceedMaxLines, isFalse);
    await endPhone(tester, phone);
  });

  testWidgets('an answered prompt for many chats is one line', (tester) async {
    final (_, d) = await openTidy(tester, [
      tidyAsks()[2]
        ..status = 'completed'
        ..answer = 'y',
    ]);
    expect(find.text('Delete 13 chats and end what runs there'), findsOne);
    expect(find.text('Answered: Allow once'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a side chat's prompt names the chat it's beside", (
    tester,
  ) async {
    final (_, d) = await openTidy(tester, tidyAsks());
    expect(
      find.text('Archive Price labels, Menu photos and Rye test'),
      findsOne,
    );
    d.chatOf('tidy')!.side.value = ChatState('s', '/Users/me/bakery-site')
      ..agent = 'claude'
      ..loaded = true
      ..items.add(chatAsk('p1', 'chats_update', {'pinned': true}));
    await tester.pumpAndSettle();
    expect(find.text('Pin Shop tidy'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  group('renders', () {
    for (final brightness in renderThemes) {
      final name = brightness.name;
      for (final (what, items) in [
        ('several-chats-rows', tidyRows),
        ('several-chats-asks', tidyAsks),
      ]) {
        for (final width in [1700.0, 720.0]) {
          renderTest('$what at ${width.round()}, $name', (tester) async {
            final (_, d) = await openTidy(
              tester,
              items(),
              size: Size(width, 1300),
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
          final phone = await startPhone(
            tester,
            tidyDaemon(items()),
            size: const Size(390, 1500),
            ratio: 3,
            brightness: brightness,
          );
          phone.opening.value = 'tidy';
          await tester.pumpAndSettle();
          expectTextInside(tester, 390);
          await render(tester, find.byType(PhoneApp), '$what-phone-$name');
          await endPhone(tester, phone);
        });
      }
    }
  });
}
