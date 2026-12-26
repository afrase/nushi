// The phone's chat list: "Needs you" comes and goes with motion (the
// fluidity review's idea 9): it grows in with the first chat that needs
// you, and folds once none does; with Reduce Motion, at once. The long
// list under it builds only the rows on screen, which come and go at once.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/list_motion.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/slide_list.dart';

import 'fake_daemon.dart';
import 'harness.dart';

List<Chat> _chats() => [
  chat('a', 'claude', 'Fix the flaky relay test'),
  chat('b', 'codex', 'Review the Noise channel', age: 5),
];

/// The height [text]'s section or row takes, as laid out.
double _height(WidgetTester tester, String text) => tester
    .getSize(
      find.ancestor(of: find.text(text), matching: find.byType(Presence)).first,
    )
    .height;

/// Chat b, needing you or not.
Future<void> _needs(WidgetTester tester, FakeDaemon fake, bool on) async {
  final b = fake.chats.firstWhere((c) => c.id == 'b')
    ..status = ChatStatus(busy: on, waiting: on);
  fake.emit(EventsResponse(chatId: 'b', chat: b));
  await tester.pump();
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('“Needs you” grows in with the chat that needs you, which '
      'leaves Recent; it folds once none does', (tester) async {
    final fake = FakeDaemon(_chats());
    final phone = await startPhone(tester, fake, size: const Size(390, 760));
    expect(find.text('Needs you'), findsNothing);

    await _needs(tester, fake, true);
    await tester.pump(Motion.standard ~/ 2);
    expect(find.text('Needs you'), findsOneWidget);
    final full = tester.getSize(find.text('Needs you')).height;
    final mid = _height(tester, 'Needs you');
    expect(mid, greaterThan(0));
    expect(find.text('Review the Noise channel'), findsOneWidget);
    await tester.pump(Motion.standard);
    await tester.pump(Motion.standard);
    expect(find.text('Review the Noise channel'), findsOneWidget);
    expect(_height(tester, 'Needs you'), greaterThan(mid));
    expect(_height(tester, 'Needs you'), greaterThan(full));

    await _needs(tester, fake, false);
    await tester.pump(Motion.exit ~/ 2);
    expect(find.text('Needs you'), findsOneWidget); // folding
    // Back in Recent already, as its row on the card fades.
    expect(find.text('Review the Noise channel'), findsNWidgets(2));
    await tester.pump(Motion.exit);
    await tester.pump(Motion.standard);
    expect(find.text('Needs you'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('with Reduce Motion the section and its row come and go at '
      'once', (tester) async {
    final fake = FakeDaemon(_chats());
    final phone = await startPhone(
      tester,
      fake,
      size: const Size(390, 760),
      still: true,
    );
    await _needs(tester, fake, true);
    expect(find.text('Needs you'), findsOneWidget);
    expect(find.text('Review the Noise channel'), findsOneWidget);
    await _needs(tester, fake, false);
    expect(find.text('Needs you'), findsNothing);
    await endPhone(tester, phone);
  });

  // The chats that change while another's screen is over the list: none of
  // it seen, so none of it is left to play as the user comes back.
  for (final still in [false, true]) {
    for (final others in [false, true]) {
      testWidgets(
        'what needed you under an open chat and no longer does is once in '
        'the list on Back${others ? ', beside one that does' : ''}'
        '${still ? ', with no motion' : ''}',
        (tester) async {
          final chats = _chats();
          if (others) {
            chats.add(
              chat(
                'c',
                'claude',
                'Prune the moss',
                status: ChatStatus(busy: true, waiting: true),
              ),
            );
          }
          final fake = FakeDaemon(chats);
          final phone = await startPhone(
            tester,
            fake,
            size: const Size(390, 760),
            still: still,
          );
          for (final shown in [false, true]) {
            if (shown) await _needs(tester, fake, true);
            await tester.pumpAndSettle();
            phone.opening.value = 'a';
            await tester.pumpAndSettle();
            for (final on in [if (!shown) true, false, true, false]) {
              await _needs(tester, fake, on);
            }
            await tester.pumpAndSettle();
            await tester.tap(find.bySemanticsLabel('Back').first);
            for (var i = 0; i < 4; i++) {
              await tester.pump(const Duration(milliseconds: 40));
              expect(find.text('Review the Noise channel'), findsOne);
              expect(find.text('Needs you'), others ? findsOne : findsNothing);
            }
            await tester.pumpAndSettle();
            expect(find.text('Review the Noise channel'), findsOne);
            expect(find.byType(Presence), findsNWidgets(others ? 2 : 0));
          }
          await endPhone(tester, phone);
        },
      );
    }
  }

  testWidgets('one that starts needing you under an open chat is on the card, '
      'whole, on Back', (tester) async {
    final fake = FakeDaemon(_chats());
    final phone = await startPhone(tester, fake, size: const Size(390, 760));
    phone.opening.value = 'a';
    await tester.pumpAndSettle();
    await _needs(tester, fake, true);
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pump(const Duration(milliseconds: 40));
    await tester.pump(const Duration(milliseconds: 40));
    final first = _height(tester, 'Needs you');
    await tester.pumpAndSettle();
    expect(_height(tester, 'Needs you'), first);
    expect(find.text('Review the Noise channel'), findsOne);
    // Seen again, it moves as ever.
    await _needs(tester, fake, false);
    await tester.pump(Motion.exit ~/ 2);
    expect(find.text('Needs you'), findsOne);
    await tester.pumpAndSettle();
    expect(find.text('Needs you'), findsNothing);
    await endPhone(tester, phone);
  });

  // Gone before the first frame of its coming: it goes from nothing, which
  // the animation says at once, in the build that takes it away.
  testWidgets('one that comes and goes between two frames is gone, and one '
      'that comes again stays', (tester) async {
    final fake = FakeDaemon(_chats());
    final phone = await startPhone(tester, fake, size: const Size(390, 760));
    void says({required bool on}) {
      final b = fake.chats.firstWhere((c) => c.id == 'b')
        ..status = ChatStatus(busy: on, waiting: on);
      fake.emit(EventsResponse(chatId: 'b', chat: b));
    }

    for (final end in [false, true]) {
      for (final on in [true, false, if (end) true]) {
        says(on: on);
        await tester.pump();
        await tester.pump();
      }
      await tester.pumpAndSettle();
      expect(find.text('Needs you'), end ? findsOne : findsNothing);
      expect(find.text('Review the Noise channel'), findsOne);
    }
    await endPhone(tester, phone);
  });

  testWidgets('a list in a list: a row taken before it was drawn, in either, '
      'goes with no error, once, and one put back stays', (tester) async {
    var groups = <String, List<String>>{
      'g': ['one'],
    };
    late StateSetter set;
    await tester.pumpWidget(
      MaterialApp(
        home: StatefulBuilder(
          builder: (context, setState) {
            set = setState;
            final keys = [...groups.keys];
            return SingleChildScrollView(
              child: SlideList<Object>(
                count: keys.length,
                item: (i, _) => Column(
                  key: ValueKey(keys[i]),
                  children: [
                    Text(keys[i]),
                    SlideList<Object>(
                      count: groups[keys[i]]!.length,
                      item: (j, _) => Text(
                        groups[keys[i]]![j],
                        key: ValueKey(groups[keys[i]]![j]),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      ),
    );
    Future<void> be(Map<String, List<String>> to) async {
      set(() => groups = to);
      await tester.pump(); // no time passes: nothing has moved yet
    }

    const was = {
      'g': ['one'],
    };
    const row = {
      'g': ['one', 'two'],
    };
    const group = {
      'g': ['one', 'two'],
      'h': ['three'],
    };
    for (final to in [row, group]) {
      await be(to);
      await be(was);
      await tester.pumpAndSettle();
      expect(find.byType(Presence), findsNWidgets(2));
      expect(find.text('two'), findsNothing);
      // Put back in the frame its going would be told: it stays.
      await be(to);
      await be(was);
      await be(to);
      await tester.pumpAndSettle();
      expect(find.text('two'), findsOne);
      expect(find.byType(Presence), findsNWidgets(to == row ? 3 : 5));
      await be(was);
      await tester.pumpAndSettle();
    }
  });
}
