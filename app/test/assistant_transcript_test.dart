import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/transcript/day_line.dart';
import 'package:nushi/transcript/scheduled_label.dart';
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

  testWidgets("the assistant's chat: day lines, and a schedule's label in "
      'its message’s place', (tester) async {
    final d = await _window(tester, _fake());
    expect(find.byType(DayLine), findsNWidgets(2));
    expect(find.text('Tuesday 27 October'), findsOne);
    expect(find.text('Thursday 29 October'), findsOne);
    // Each day's line is above its first message.
    expect(
      tester.getRect(find.text('Thursday 29 October')).bottom,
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

  testWidgets('another chat has no day lines', (tester) async {
    final d = await _window(tester, _fake(), assistant: false);
    expect(find.textContaining('Every weekday morning'), findsOne);
    expect(find.byType(DayLine), findsNothing);
    await closeView(tester, d);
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
}
