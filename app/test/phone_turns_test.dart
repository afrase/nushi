import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart' show agentList;
import 'package:nushi/daemon/daemon.dart' show Daemon;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/clock.dart' show clock;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/speaker_line.dart';
import 'package:nushi/transcript/transcript.dart' show Transcript;
import 'package:nushi/transcript/transcript_entries.dart';
import 'package:nushi/transcript/transcript_pages.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'paged_chat.dart';
import 'phone_chat_fixture.dart';

// Who says what in the phone's transcript: the user's messages in bubbles
// at the right, the agent's words across the column under its name, once
// a turn.

Item _notice(String id, String status) =>
    Item(id: id, kind: ItemKind.ITEM_KIND_NOTICE, status: status, text: status);

/// The ids of the entries [items] has the agent's name above.
List<String> _named(List<Item> items, {bool whole = true}) => [
  for (final e in speakerLines(transcriptEntries(items), whole: whole).keys)
    entryItems(e).first.id,
];

/// The bubble round the message that says [words].
Finder _bubble(String words) => find
    .ancestor(
      of: find.textContaining(words, findRichText: true),
      matching: find.byWidgetPredicate(
        (w) =>
            w is Container &&
            w.decoration is BoxDecoration &&
            (w.decoration! as BoxDecoration).borderRadius ==
                const BorderRadius.only(
                  topLeft: Radius.circular(NushiTheme.panel),
                  topRight: Radius.circular(NushiTheme.panel),
                  bottomLeft: Radius.circular(NushiTheme.panel),
                  bottomRight: Radius.circular(NushiTheme.tag),
                ),
      ),
    )
    .first;

void main() {
  setUpAll(loadFonts);

  group('the name goes above', () {
    test("a turn's first entry of the agent's, whatever it is, once", () {
      expect(
        _named([
          userSays('u1', 'Look'),
          call('r1', 'read', 'Read'),
          call('r2', 'read', 'Read'),
          agentSays('m1', 'Seen.'),
          agentSays('m2', 'Done.'),
          userSays('u2', 'And now?'),
          agentSays('m3', 'Now this.'),
        ]),
        ['r1', 'm3'],
      );
    });

    test("no notice of Nushi's, but what the agent does after it", () {
      expect(
        _named([
          userSays('u1', 'Look'),
          _notice('n1', 'branch_renamed'),
          agentSays('m1', 'Seen.'),
          _notice('n2', 'own_turn'),
          agentSays('m2', 'The tests passed.'),
        ]),
        ['m1', 'm2'],
      );
    });

    test('nothing after a label, which heads its turn', () {
      expect(
        _named([
          userSays('u1', 'Check the rain gauge')..scheduled = 'Morning prep',
          agentSays('m1', 'It rained.'),
        ]),
        isEmpty,
      );
    });

    test("a page's first entry only where the chat starts", () {
      final items = [agentSays('m1', 'Hello.'), userSays('u1', 'Hello')];
      expect(_named(items), ['m1']);
      expect(_named(items, whole: false), isEmpty);
    });
  });

  test(
    'its time: the clock alone today, or under a line that says the day',
    () {
      expect(turnTime(DateTime(2026, 10, 29, 9, 5)), '09:05');
      expect(turnTime(DateTime(2026, 10, 28, 9, 5)), '28 Oct, 09:05');
      expect(turnTime(DateTime(2025, 10, 29, 9, 5)), '29 Oct 2025, 09:05');
      expect(turnTime(DateTime(2026, 10, 28, 9, 5), dayShown: true), '09:05');
    },
  );

  for (final (size, scale) in const [
    (Size(390, 844), 1.0),
    (Size(320, 568), 2.0),
    (Size(812, 375), 1.0),
  ]) {
    testWidgets('a message is a bubble at the right, as wide as its words, '
        '${size.width.round()} wide at $scale', (tester) async {
      const long =
          'The ferns by the north window get watered twice when the clocks '
          'change, and the moss not at all. Can you find out why, and what '
          'else the timer gets wrong on that night?';
      final (phone, _) = await openFern(
        tester,
        items: [
          userSays('u1', long),
          agentSays('m1', 'Looking.'),
          userSays('u2', 'Go on'),
          agentSays('m2', 'It is the hour that repeats.'),
        ],
        size: size,
        scale: scale,
      );
      final column = size.width - 40;
      final wide = tester.getRect(_bubble('north window'));
      final short = tester.getRect(_bubble('Go on'));
      expect(wide.right, closeTo(size.width - 20, 0.5));
      expect(short.right, closeTo(size.width - 20, 0.5));
      expect(wide.width, lessThanOrEqualTo(column * 0.9 + 0.5));
      expect(wide.width, lessThanOrEqualTo(640));
      expect(short.width, lessThan(wide.width));
      expect(
        tester.getRect(find.textContaining('Looking')).left,
        closeTo(20, 0.5),
      );
      await endPhone(tester, phone);
    });
  }

  testWidgets("a turn's name and time stay one as it streams, and a time no "
      "one saw isn't said", (tester) async {
    final (phone, fake) = await openFern(
      tester,
      items: [
        userSays('u1', 'Look'),
        agentSays('m1', 'Seen.'),
        at(userSays('u2', 'Go on'), const Duration(minutes: 3)),
      ],
      still: false,
    );
    expect(find.byType(SpeakerLine), findsOne);
    expect(
      find.descendant(
        of: find.byType(SpeakerLine),
        matching: find.textContaining(':'),
      ),
      findsNothing,
    );
    var seq = 0;
    void says(String text, {bool append = true}) => fake.emit(
      EventsResponse(
        chatId: 'fern',
        seq: Int64(++seq),
        item: ItemEvent(
          item: at(agentSays('m2', text), const Duration(minutes: 2)),
          index: 3,
          append: append,
        ),
      ),
    );
    says('It is', append: false);
    await tester.pumpAndSettle();
    expect(find.byType(SpeakerLine), findsNWidgets(2));
    final line = tester.element(find.byType(SpeakerLine).last);
    var built = 0;
    debugOnRebuildDirtyWidget = (e, _) {
      if (e.widget is SpeakerLine) built++;
    };
    for (final words in [' the hour', ' that', ' repeats.']) {
      says(words);
      await tester.pumpAndSettle();
    }
    expect(find.textContaining('It is the hour that repeats.'), findsOne);
    expect(find.byType(SpeakerLine), findsNWidgets(2));
    expect(tester.element(find.byType(SpeakerLine).last), same(line));
    expect(find.text('11:58'), findsOne);
    expect(built, 0, reason: 'a word more builds no name again');

    // Found by another name, it says so with nothing streamed; past
    // midnight the time says its day, at the next word.
    final agents = agentList.value;
    addTearDown(() => agentList.value = agents);
    agentList.value = {'claude': Agent(name: 'claude', title: 'Claude Two')};
    await tester.pumpAndSettle();
    expect(find.text('Claude Two'), findsNWidgets(2));
    final today = clock();
    final was = clock;
    addTearDown(() => clock = was);
    clock = () => today.add(const Duration(days: 1));
    says(' So');
    await tester.pumpAndSettle();
    expect(find.text('11:58'), findsNothing);
    expect(find.textContaining(', 11:58'), findsOne);
    debugOnRebuildDirtyWidget = null;
    await endPhone(tester, phone);
  });

  test('the entry held is the first left, or the last in sight whose line '
      'above it comes or goes', () {
    LaidEntry entry(String key, {bool name = false}) =>
        (key: key, day: false, name: name);
    final was = [entry('a'), entry('b'), entry('c')];
    final older = entry('older');
    ({int was, int now})? held(List<LaidEntry> now, {int seen = 3}) =>
        heldEntry(was, now, shows: (i) => i < seen);
    expect(held([older, ...was]), (was: 0, now: 1));
    expect(held([older, was[1], was[2]]), (was: 1, now: 1));
    final named = [older, was[0], entry('b', name: true), was[2]];
    expect(held(named), (was: 1, now: 2));
    expect(held(named, seen: 1), (was: 0, now: 1));
    expect(held([older]), isNull);
  });

  // What Nushi says of the chat goes above the name, not under it: the
  // first row there is stays, and one below it gets the name.
  for (final notices in [0, 1, 2]) {
    testWidgets('the page with what a turn answers puts its name above it, and '
        'the words being read stay, a run in it open, after $notices notices', (
      tester,
    ) async {
      final c = fernChat(status: ChatStatus());
      final paged = PagedChat(c, [
        userSays('u0', 'Count the pots'),
        for (var i = 0; i < notices; i++) _notice('n$i', 'branch_renamed'),
        call('r1', 'read', 'Read', paths: ['lib/timer.dart']),
        call('r2', 'read', 'Read', paths: ['lib/schedule.dart']),
        for (var i = 2; i < Daemon.recentItems - notices; i++)
          agentSays('m$i', 'Pot $i is dry.'),
      ])..hold = Completer<void>();
      final fake = FakeDaemon([c])..answer = paged.answer;
      final phone = await startPhone(tester, fake, still: true);
      phone.opening.value = c.id;
      await tester.pumpAndSettle();
      expect(find.byType(SpeakerLine), findsNothing);
      final list = tester.state<ScrollableState>(
        find
            .descendant(
              of: find.byType(Transcript),
              matching: find.byType(Scrollable),
            )
            .first,
      );
      list.position.jumpTo(0);
      await tester.pump();
      await tester.tap(find.textContaining('Read 2 files'));
      await tester.pump(const Duration(seconds: 1));
      final file = find.textContaining('schedule.dart').last;
      expect(file, findsOne);
      final fileAt = tester.getTopLeft(file);
      final pot = find.textContaining('Pot 4 is dry.');
      final before = tester.getTopLeft(pot);
      paged.hold!.complete();
      paged.hold = null;
      await tester.pumpAndSettle();
      expect(find.textContaining('Count the pots'), findsOne);
      expect(find.byType(SpeakerLine), findsOne);
      expect(tester.getTopLeft(pot).dy, closeTo(before.dy, 1));
      expect(tester.getTopLeft(file).dy, closeTo(fileAt.dy, 1));
      await endPhone(tester, phone);
    });
  }

  // Nothing after the run to measure it by: its own end is what's held.
  for (final notices in [0, 1, 2]) {
    testWidgets('and an open run that ends the chat stays, after $notices '
        'notices', (tester) async {
      final c = fernChat(status: ChatStatus());
      final paged = PagedChat(c, [
        userSays('u0', 'Count the pots'),
        for (var i = 0; i < notices; i++) _notice('n$i', 'branch_renamed'),
        for (var i = notices; i < Daemon.recentItems; i++)
          call('r$i', 'read', 'Read', paths: ['lib/pot_$i.dart']),
      ])..hold = Completer<void>();
      final fake = FakeDaemon([c])..answer = paged.answer;
      final phone = await startPhone(tester, fake, still: true);
      phone.opening.value = c.id;
      await tester.pumpAndSettle();
      await tester.tap(
        find.textContaining('Read ${Daemon.recentItems - notices} files'),
      );
      await tester.pumpAndSettle();
      tester
          .state<ScrollableState>(
            find
                .descendant(
                  of: find.byType(Transcript),
                  matching: find.byType(Scrollable),
                )
                .first,
          )
          .position
          .jumpTo(300);
      await tester.pump();
      final file = find.textContaining('pot_${notices + 12}.dart').last;
      final at = tester.getTopLeft(file).dy;
      expect(at, inInclusiveRange(0, 844), reason: 'in sight');
      expect(find.byType(SpeakerLine), findsNothing);
      paged.hold!.complete();
      paged.hold = null;
      await tester.pumpAndSettle();
      expect(find.byType(SpeakerLine), findsOne);
      expect(find.textContaining('Count the pots'), findsOne);
      expect(file, findsOne, reason: 'still open');
      expect(tester.getTopLeft(file).dy, closeTo(at, 1));
      await endPhone(tester, phone);
    });
  }

  testWidgets('the Mac has no such line: its header names the agent', (
    tester,
  ) async {
    final fake = FakeDaemon([chat('c', 'claude', 'Water the ferns')])
      ..chatItems['c'] = fernItems();
    final d = await openApp(tester, fake);
    expect(find.textContaining('The first one.'), findsOne);
    expect(find.byType(SpeakerLine), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
