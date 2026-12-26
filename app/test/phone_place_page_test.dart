// The older page a chat's kept place may take on the phone (ADR 0154): one
// request, whatever comes of it, and the chat at its latest without it.

import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'phone_place_fixture.dart';
import 'transcript_scroll_fixture.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('let go for other chats meanwhile, it takes one page for its '
      'place when more came in than it had', (tester) async {
    final r = await readChat(tester);
    final (id, at) = await r.letGo();
    r.paged.items.addAll(longChat('n', turns: 12));
    await r.open();
    expect(r.down(id), moreOrLessEquals(at, epsilon: 1));
    expect(r.pages.single.through, isNotEmpty);
    await endPhone(tester, r.phone);
  });

  // One page is all a place may ask for, whatever comes of it: the chat
  // shows at its latest, holding what it opened with, and pages by hand.
  final short = <String, void Function(Reading)>{
    'is further up than the page reaches': (r) => r.paged.items.addAll([
      for (var i = 0; i < 4001; i++) agentSays('n$i', 'Bed $i is watered.'),
    ]),
    'is further up than an older daemon’s page': (r) {
      r.paged
        ..reach = 24
        ..items.addAll(longChat('n', turns: 12));
    },
    'needs a page that fails': (r) {
      r.paged
        ..fail = true
        ..items.addAll(longChat('n', turns: 12));
    },
  };
  for (final MapEntry(key: why, value: change) in short.entries) {
    testWidgets('a place that $why is asked for once, then the chat shows '
        'its latest', (tester) async {
      final r = await readChat(tester);
      await r.letGo();
      change(r);
      await tester.tap(find.text(chatTitle));
      await r.showsLatest();
      expect(r.pages.single.through, isNotEmpty);
      final chat = r.phone.daemon!.chats['c']!;
      expect(chat.items.length, lessThan(100), reason: 'no page put in');
      expect(chat.older, r.paged.items.length - chat.items.length);
      await tester.pump(const Duration(seconds: 40));
      expect(r.pages, hasLength(1), reason: 'nor tried again');

      r.paged.fail = false;
      final had = chat.items.length;
      transcriptScroll(tester).jumpTo(300);
      await r.up(1);
      expect(r.pages.last.through, isEmpty);
      expect(chat.items.length, greaterThan(had));
      await endPhone(tester, r.phone);
    });
  }

  testWidgets('scrolled up unseen as its page is on its way, it asks for no '
      'other', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    r.paged.reach = 24;
    final page = await r.opensHeld();
    expect(r.seen, isFalse);
    // Flung to its top, and still going as the page comes.
    transcriptScroll(tester).jumpTo(500);
    await tester.flingFrom(const Offset(200, 300), const Offset(0, 200), 600);
    page.complete();
    await r.showsLatest();
    expect(r.pages.single.through, isNotEmpty);
    await endPhone(tester, r.phone);
  });

  testWidgets('the link lost as the page is on its way, the chat shows its '
      'latest once it is back, and asks for no other', (tester) async {
    final r = await readChat(tester);
    await r.letGo();
    final page = await r.opensHeld();
    expect(r.pages, hasLength(1));
    expect(r.seen, isFalse);
    await r.link(up: false);
    await r.link(up: true);
    await tester.pumpAndSettle();
    r.atLatest();
    expect(r.pages, hasLength(1));

    // The page of the lost link comes after all: nothing moves.
    final had = r.phone.daemon!.chats['c']!.items.length;
    page.complete();
    await tester.pumpAndSettle();
    r.atLatest();
    expect(r.phone.daemon!.chats['c']!.items, hasLength(had));
    expect(r.pages, hasLength(1));
    await endPhone(tester, r.phone);
  });
}
