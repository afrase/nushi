import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/theme/tokens.dart';
import 'package:nushi/transcript/day_line.dart';
import 'package:nushi/transcript/scheduled_label.dart';
import 'package:nushi/transcript/transcript.dart';
import 'package:nushi/transcript/transcript_entries.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// What the transcript draws for the assistant's chat (ADR 0168), on the
// Mac and the phone: day lines, a schedule's label in its message's
// place, its notices as chips, nothing of a quiet run or the harness's
// compaction, and no Rewind or Fork on its messages. Times are made in
// the machine's own zone, far from midnight, so the days and clocks read
// the same wherever the tests run.

/// Two days before [fixtureNow] (a Tuesday), and its day (a Thursday).
final _tuesday = DateTime(2026, 10, 27);
final _thursday = DateTime(2026, 10, 29);

Int64 _at(DateTime day, int hour, int minute) => Int64(
  day.add(Duration(hours: hour, minutes: minute)).millisecondsSinceEpoch,
);

const ItemKind _user = ItemKind.ITEM_KIND_USER_MESSAGE;
const ItemKind _agent = ItemKind.ITEM_KIND_AGENT_MESSAGE;
const ItemKind _call = ItemKind.ITEM_KIND_TOOL_CALL;

/// The assistant chat's two days (invented): a schedule asked for, its
/// notice; a day later its run, which spoke, a run that stayed quiet,
/// the harness's compaction and a thanks.
List<Item> _days() => [
  Item(
    id: 'u1',
    kind: _user,
    text:
        'Every weekday morning, look over the garden log and tell me '
        'what needs doing.',
    sent: _at(_tuesday, 16, 12),
    rewindable: true,
  ),
  Item(
    id: 'm1',
    kind: _agent,
    text: 'Done. Morning prep runs on weekdays between 08:00 and 10:00.',
    sent: _at(_tuesday, 16, 12),
    forkable: true,
  ),
  Item(
    id: 'n1',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'schedule',
    text: 'Schedule added: Morning prep',
  ),
  Item(
    id: 's1',
    kind: _user,
    text: 'Look over the garden log and say what needs doing today.',
    scheduled: 'Morning prep',
    sent: _at(_thursday, 8, 47),
    rewindable: true,
  ),
  Item(
    id: 'm2',
    kind: _agent,
    text:
        'Good morning. The tomatoes need staking and the seed order '
        'is due today.',
    sent: _at(_thursday, 8, 47),
    forkable: true,
  ),
  Item(
    id: 's2',
    kind: _user,
    text: 'Check the rain gauge log for anything odd.',
    scheduled: 'Rain check',
    sent: _at(_thursday, 9, 30),
    quiet: true,
  ),
  Item(
    id: 'q1',
    kind: _call,
    toolKind: 'read',
    title: 'Read rain-gauge.md',
    status: 'completed',
    quiet: true,
  ),
  Item(id: 'q2', kind: _agent, text: '<nushi-quiet/>', quiet: true),
  Item(
    id: 'c1',
    kind: _call,
    toolKind: 'other',
    title: 'Compact the conversation',
    status: 'completed',
    compaction: true,
  ),
  Item(
    id: 'u2',
    kind: _user,
    text: 'Thanks, staking them now.',
    sent: _at(_thursday, 10, 5),
    rewindable: true,
  ),
  Item(
    id: 'm3',
    kind: _agent,
    text: 'Noted. I will ask about the seed order this afternoon.',
    sent: _at(_thursday, 10, 5),
    forkable: true,
  ),
];

final _status = ChatStatus(canFork: true, canRewind: true);

/// Chat c, the user's own, and the assistant on, both holding [_days]
/// and able to rewind and fork.
FakeDaemon _fake() {
  final fake = withAssistant(
    FakeDaemon([chat('c', 'claude', 'Prune the roses', status: _status)]),
  );
  fake.chats.firstWhere((c) => c.id == assistantChatId).status = _status;
  fake.chatItems
    ..[assistantChatId] = _days()
    ..['c'] = _days();
  return fake;
}

/// The window on the assistant's place ([assistant]) or on chat c.
Future<Daemon> _window(
  WidgetTester tester,
  FakeDaemon fake, {
  bool assistant = true,
  Size size = const Size(1700, 1000),
  Brightness? brightness,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d.select('c');
  if (assistant) d.go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  test('a day says its weekday, day and month; another year says it', () {
    expect(dayWords(DateTime(2026, 12, 14), fixtureNow), 'Monday 14 December');
    expect(dayWords(_tuesday, fixtureNow), 'Tuesday 27 October');
    expect(
      dayWords(DateTime(2025, 12, 31), fixtureNow),
      'Wednesday 31 December 2025',
    );
  });

  test('a day line goes above the first entry of each day that says when', () {
    final items = [
      Item(id: 'old', kind: _user, text: 'Replayed, no time'),
      ..._days().where((it) => !it.quiet),
    ];
    final entries = transcriptEntries(items);
    final days = dayLines(entries);
    String id(Object e) => entryItems(e).first.id;
    expect(
      {for (final MapEntry(:key, :value) in days.entries) id(key): value},
      {'u1': _tuesday, 's1': _thursday},
    );
  });

  test("a schedule's label: its name and the time it was sent", () {
    final item = Item(
      kind: _user,
      scheduled: 'Morning prep',
      sent: _at(_thursday, 8, 47),
    );
    expect(isScheduled(item), isTrue);
    expect(scheduledWords(item), 'Morning prep, 08:47');
    expect(scheduledWords(Item(scheduled: 'Dream')), 'Dream');
    expect(isScheduled(Item(kind: _user, text: 'Hi')), isFalse);
  });

  test('a quiet run is left out of every chat, the compaction out of the '
      "assistant's", () {
    List<String> ids(List<Object> entries) => [
      for (final e in entries) ...entryItems(e).map((it) => it.id),
    ];
    final mine = ids(transcriptEntries(_days()));
    expect(mine, isNot(contains('s2')));
    expect(mine, isNot(contains('q1')));
    expect(mine, isNot(contains('q2')));
    expect(mine, contains('c1'));
    final its = ids(transcriptEntries(_days(), assistant: true));
    expect(its, isNot(contains('c1')));
    expect(its, [...mine]..remove('c1'));
  });

  testWidgets("the assistant's chat: day lines, and a schedule's label in "
      'its message’s place', (tester) async {
    final d = await _window(tester, _fake());
    // The day's words in its line (Today's column heads the day too).
    Finder line(String day) =>
        find.descendant(of: find.byType(DayLine), matching: find.text(day));
    expect(find.byType(DayLine), findsNWidgets(2));
    expect(line('Tuesday 27 October'), findsOne);
    expect(line('Thursday 29 October'), findsOne);
    // Each day's line is above its first message.
    expect(
      tester.getRect(line('Thursday 29 October')).bottom,
      lessThan(tester.getRect(find.text('Morning prep, 08:47')).top),
    );
    expect(
      tester.getRect(find.text('Morning prep, 08:47')).bottom,
      lessThan(tester.getRect(find.textContaining('Good morning.')).top),
    );
    expect(
      find.widgetWithIcon(ScheduledLabel, Icons.schedule),
      findsAtLeast(1),
    );
    // The schedule's own text stands behind its label.
    expect(find.textContaining('say what needs doing today'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a schedule notice is a chip; a quiet run and the compaction '
      'are drawn as nothing', (tester) async {
    final d = await _window(tester, _fake());
    expect(
      find.widgetWithText(NotePill, 'Schedule added: Morning prep'),
      findsOne,
    );
    expect(find.widgetWithIcon(NotePill, Icons.schedule), findsOne);
    expect(find.byType(ScheduledLabel), findsOne);
    // In the transcript: Today's Coming up names the schedule.
    expect(
      find.descendant(
        of: find.byType(Transcript),
        matching: find.textContaining('Rain check'),
      ),
      findsNothing,
    );
    expect(find.text('Read rain-gauge.md'), findsNothing);
    expect(find.textContaining('nushi-quiet'), findsNothing);
    expect(find.text('Compact the conversation'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('another chat has no day lines', (tester) async {
    final d = await _window(tester, _fake(), assistant: false);
    expect(find.textContaining('Every weekday morning'), findsOne);
    expect(find.byType(DayLine), findsNothing);
    // The harness's compaction shows here as any call; a quiet run never.
    expect(find.text('Compact the conversation'), findsOne);
    expect(find.textContaining('nushi-quiet'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("no Rewind or Fork on the assistant's messages; another "
      'chat keeps both', (tester) async {
    Finder rewindHere() => find.byTooltip(RegExp('^Rewind to here'));
    Finder forkHere() =>
        find.byTooltip('Fork from here: a new chat up to this message');
    final mouse = await addMouse(tester);
    Future<void> hover(Finder target) async {
      await mouse.moveTo(tester.getCenter(target));
      await tester.pumpAndSettle();
    }

    for (final assistant in [false, true]) {
      final d = await _window(tester, _fake(), assistant: assistant);
      await hover(find.textContaining('Thanks, staking'));
      expect(rewindHere(), assistant ? findsNothing : findsOne);
      await hover(find.textContaining('Noted. I will ask'));
      expect(forkHere(), assistant ? findsNothing : findsOne);
      await closeView(tester, d);
    }
  }, variant: onMac);

  testWidgets('on the phone: day lines and the label, in the column', (
    tester,
  ) async {
    final phone = await startPhone(tester, _fake());
    phone.opening.value = assistantChatId;
    await tester.pumpAndSettle();
    expect(find.text('Thursday 29 October'), findsOne);
    final label = tester.getRect(
      find.widgetWithText(ScheduledLabel, 'Morning prep, 08:47'),
    );
    final message = tester.getRect(find.textContaining('Good morning.'));
    // The label keeps to the column, where the reply under it starts.
    expect(label.left, message.left);
    await endPhone(tester, phone);
  });

  for (final brightness in renderThemes) {
    final name = brightness.name;
    for (final width in [1700.0, 720.0]) {
      renderTest('render, the place at ${width.round()}, $name', (
        tester,
      ) async {
        final d = await _window(
          tester,
          _fake(),
          size: Size(width, 1000),
          brightness: brightness,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_transcript_${width.round()}_$name',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    for (final size in [const Size(390, 844), const Size(430, 932)]) {
      renderTest('render, the phone at ${size.width.round()}, $name', (
        tester,
      ) async {
        final phone = await startPhone(
          tester,
          _fake(),
          size: size,
          ratio: 3,
          brightness: brightness,
        );
        phone.opening.value = assistantChatId;
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(PhoneApp),
          'assistant_transcript_phone_${size.width.round()}_$name',
        );
        await endPhone(tester, phone);
      });
    }
  }

  // The transcript on its own, on the theme's fill, so the place's
  // header and column around it change nothing here.
  testWidgets('golden of its transcript, both themes', (tester) async {
    for (final (b, tokens) in [
      (Brightness.dark, Tokens.dark),
      (Brightness.light, Tokens.light),
    ]) {
      final d = await _window(tester, _fake(), brightness: b);
      viewport(tester, const Size(720, 560), brightness: b);
      await tester.pumpWidget(
        themed(
          Transcript(chat: d.assistantChat!, daemon: d, onReply: null),
          tokens: tokens,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(Scaffold),
        matchesGoldenFile('goldens/assistant_transcript_${b.name}.png'),
      );
      await closeView(tester, d);
    }
  }, variant: onMac);
}
