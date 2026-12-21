import 'package:fixnum/fixnum.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'fixture_now.dart';

// The assistant's invented data (ADR 0168), for FakeDaemon's assistant
// (fake_assistant.dart): a morning of its chat and its schedules in every
// state the Schedules page and Today show.

/// [d] with the assistant on, its chat holding [assistantItems] and its
/// schedules [schedulesInEveryState].
FakeDaemon withAssistant(FakeDaemon d, {String agent = 'claude'}) => d
  ..assistantOn(agent: agent)
  ..chatItems[assistantChatId] = assistantItems()
  ..schedules = schedulesInEveryState()
  ..notes = assistantNotes();

/// The notes the assistant wrote, newest change first: Markdown with a
/// heading, a page with a title, a Markdown file with none (its name
/// shows) and a file of another kind; nine in all.
List<AssistantNote> assistantNotes() => [
  _note('notes/seed-order.md', 'Seed order for spring', minutes: 20),
  _note('notes/1-1-hazel.md', '1:1 with Hazel', minutes: 3 * 60),
  _note('notes/garden/beds.html', 'Raised beds tracker', minutes: 26 * 60),
  _note('notes/rain-gauge.md', '', minutes: 4 * 24 * 60),
  _note('notes/compost.csv', '', minutes: 9 * 24 * 60),
  _note(
    'notes/bakery-visit.md',
    'Bakery visit: sourdough starter and the rye loaf',
    minutes: 12 * 24 * 60,
  ),
  _note('notes/shed-key.md', 'Shed key', minutes: 20 * 24 * 60),
  _note('notes/bulbs.md', 'Bulbs', minutes: 25 * 24 * 60),
  _note('notes/frost.md', 'Frost dates', minutes: 40 * 24 * 60),
];

/// A note at [path] titled [title], changed [minutes] ago.
AssistantNote _note(String path, String title, {required int minutes}) =>
    AssistantNote(
      path: path,
      title: title,
      changed: _ms(Duration(minutes: minutes)),
    );

/// A time [ago] before [fixtureNow], in Unix milliseconds.
Int64 _ms(Duration ago) => msAgo(ago);

/// A time [ahead] after [fixtureNow], in Unix milliseconds.
Int64 _msAhead(Duration ahead) =>
    Int64(fixtureNow.add(ahead).millisecondsSinceEpoch);

/// The assistant chat's morning: a user's message, a scheduled turn that
/// spoke, a scheduled turn that stayed quiet, the harness's compaction,
/// and a turn that added a schedule, ending with its notice.
List<Item> assistantItems() => [
  userSays('a-u1', 'Remind me to water the ferns on Thursdays.'),
  agentSays('a-m1', 'Added to your list, due Thursday.'),
  Item(
    id: 'a-s1',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Look over today and say what needs me.',
    scheduled: 'Morning prep',
    sent: _ms(const Duration(hours: 2)),
  ),
  agentSays('a-m2', 'Two things today: the seed order and the shed key.'),
  Item(
    id: 'a-s2',
    kind: ItemKind.ITEM_KIND_USER_MESSAGE,
    text: 'Check the rain gauge log for anything odd.',
    scheduled: 'Rain check',
    quiet: true,
  ),
  Item(
    id: 'a-q1',
    kind: ItemKind.ITEM_KIND_TOOL_CALL,
    toolKind: 'read',
    title: 'Read rain.md',
    status: 'completed',
    quiet: true,
  ),
  Item(
    id: 'a-q2',
    kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
    text: '<nushi-quiet/>',
    quiet: true,
  ),
  Item(
    id: 'a-c1',
    kind: ItemKind.ITEM_KIND_TOOL_CALL,
    toolKind: 'other',
    title: 'Compact',
    status: 'completed',
    compaction: true,
  ),
  userSays('a-u2', 'Every Friday afternoon, sum up the week.'),
  agentSays('a-m3', 'Done: Friday wrap-up runs Fridays at 16:00.'),
  Item(
    id: 'a-n1',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'schedule',
    text: 'Schedule added: Friday wrap-up',
  ),
];

/// A run of [file] named [name] that ended [ago] with [outcome].
ScheduleRun _ran(
  String file,
  String name,
  Duration ago,
  String outcome, {
  String note = '',
  String report = '',
}) => ScheduleRun(
  id: '$file-${ago.inMinutes}',
  file: file,
  name: name,
  due: _ms(ago + const Duration(minutes: 1)),
  started: outcome == 'missed' ? null : _ms(ago + const Duration(minutes: 1)),
  ended: _ms(ago),
  outcome: outcome,
  note: note,
  report: report,
);

/// The assistant's schedules, in file name order: the dream, one off,
/// one whose file doesn't read, one running now, one that stayed quiet,
/// one that runs late if missed, one missed and one waiting on the user.
List<Schedule> schedulesInEveryState() => [
  Schedule(
    file: 'dream.md',
    name: 'Memory consolidation',
    when: 'daily 03:00',
    words: 'Daily at 03:00',
    on: true,
    dream: true,
    added: _ms(const Duration(days: 9)),
    next: _msAhead(const Duration(hours: 15)),
    last: _ran(
      'dream.md',
      'Memory consolidation',
      const Duration(hours: 6),
      'done',
      report: 'Consolidated memory/garden.md and moved two old items to done.',
    ),
  ),
  Schedule(
    file: 'friday-wrap-up.md',
    name: 'Friday wrap-up',
    when: 'fri 16:00',
    words: 'Fridays at 16:00',
    added: _ms(const Duration(minutes: 30)),
  ),
  Schedule(
    file: 'garden-log.md',
    name: 'Garden log',
    when: 'daily 5am',
    problem:
        "Can't read schedules/garden-log.md: '5am' is not a time like "
        '05:00.',
    added: _ms(const Duration(days: 2)),
  ),
  Schedule(
    file: 'morning-prep.md',
    name: 'Morning prep',
    when: 'weekdays sometime 08:00-10:00',
    words: 'Weekdays, sometime 08:00 to 10:00',
    on: true,
    added: _ms(const Duration(days: 9)),
    next: _msAhead(const Duration(hours: 20)),
    nextEnd: _msAhead(const Duration(hours: 22)),
    last: _ran(
      'morning-prep.md',
      'Morning prep',
      const Duration(days: 1),
      'done',
    ),
    running: ScheduleRun(
      id: 'morning-prep.md-now',
      file: 'morning-prep.md',
      name: 'Morning prep',
      due: _ms(const Duration(minutes: 4)),
      started: _ms(const Duration(minutes: 4)),
    ),
  ),
  Schedule(
    file: 'rain-check.md',
    name: 'Rain check',
    when: 'daily every 3h 06:00-21:00',
    words: 'Daily, every 3 hours from 06:00 to 21:00',
    on: true,
    late: true,
    added: _ms(const Duration(days: 5)),
    next: _msAhead(const Duration(hours: 1)),
    last: _ran(
      'rain-check.md',
      'Rain check',
      const Duration(hours: 2),
      'quiet',
    ),
  ),
  Schedule(
    file: 'seed-order.md',
    name: 'Seed order',
    when: 'once 2026-10-29 07:00',
    words: 'Once, 29 October 2026 at 07:00',
    on: true,
    added: _ms(const Duration(days: 3)),
    last: _ran(
      'seed-order.md',
      'Seed order',
      const Duration(hours: 4, minutes: 59),
      'missed',
      note: 'the Mac was asleep',
    ),
  ),
  Schedule(
    file: 'shed-key.md',
    name: 'Shed key',
    when: 'daily 11:00',
    words: 'Daily at 11:00',
    on: true,
    added: _ms(const Duration(days: 4)),
    next: _msAhead(const Duration(hours: 23)),
    last: _ran(
      'shed-key.md',
      'Shed key',
      const Duration(hours: 24, minutes: 58),
      'done',
    ),
    running: ScheduleRun(
      id: 'shed-key.md-now',
      file: 'shed-key.md',
      name: 'Shed key',
      due: _ms(const Duration(hours: 1)),
      started: _ms(const Duration(hours: 1)),
      outcome: 'waiting',
      note: 'a permission waits for you',
    ),
  ),
];

/// [d] with Shed key as a schedule that runs once a day, run by hand at
/// 07:12 today, so its 11:00 slot was skipped: its last run is the skip,
/// nothing runs now and its next is tomorrow's 11:00.
FakeDaemon shedKeySkippedToday(FakeDaemon d) {
  final at = d.schedules.indexWhere((s) => s.file == 'shed-key.md');
  d.schedules[at] = d.schedules[at].deepCopy()
    ..onceADay = true
    ..clearRunning()
    ..next = _msAhead(const Duration(hours: 23))
    ..last = ScheduleRun(
      id: 'shed-key.md-skipped',
      file: 'shed-key.md',
      name: 'Shed key',
      due: _ms(const Duration(hours: 1)),
      ended: _ms(const Duration(hours: 1)),
      outcome: 'skipped',
      note: 'already ran at 07:12',
    );
  return d;
}

/// The assistant's dream runs for ListDreams, newest first: last night's,
/// which added two lines, removed one and took two days of chat, still in
/// place (the next Undo's, as the fake's `nextDream` says once set),
/// and the night before's, which changed nothing.
List<Dream> dreamRuns() => [
  Dream(
    run: 'dream-2',
    commit: 'b2',
    before: 'b1',
    started: _ms(const Duration(hours: 7)),
    ended: _ms(const Duration(hours: 7) - const Duration(minutes: 4)),
    report: 'Merged the two on-call lines and added the seed order date.',
    days: ['2026-10-27', '2026-10-28'],
    files: [
      DreamFile(
        path: 'MEMORY.md',
        added: [
          'Ben is on call from 2 to 6 November.',
          'The seed order goes out on Friday.',
        ],
        removed: ['Ben is on call next week.'],
      ),
    ],
    added: 2,
    removed: 1,
    trackedBefore: 44,
  ),
  Dream(
    run: 'dream-1',
    commit: 'b1',
    before: 'b0',
    started: _ms(const Duration(days: 1, hours: 7)),
    ended: _ms(const Duration(days: 1, hours: 7) - const Duration(minutes: 2)),
    report: 'Nothing to change.',
    days: ['2026-10-27'],
    trackedBefore: 44,
  ),
];
