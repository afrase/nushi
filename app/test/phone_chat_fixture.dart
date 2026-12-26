import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// An invented conversation for the phone's chat screen: an ordinary one,
// the agent at work, a branch of its own; the same with every kind of row
// the agent makes; and one that waits on the user.

const _repo = '/Users/me/play/fernery';
const _tree = '$_repo/.worktrees/quiet-moss';

/// The chat, at work; what a test changes of it, on its own copy.
Chat fernChat({ChatStatus? status, String title = 'Water the ferns on time'}) =>
    chat(
        'fern',
        'claude',
        title,
        folder: _tree,
        status:
            status ??
            ChatStatus(
              busy: true,
              started: msAgo(const Duration(minutes: 1, seconds: 12)),
            ),
      )
      ..worktree = Worktree(
        repo: _repo,
        path: _tree,
        branch: 'quiet-moss',
        base: 'main',
      );

/// [it], begun [ago].
Item at(Item it, Duration ago) => it..sent = msAgo(ago);

/// A call of the agent's, done unless [status] says otherwise.
Item call(
  String id,
  String kind,
  String title, {
  String status = 'completed',
  List<String> paths = const [],
  List<FileChange> diffs = const [],
  String text = '',
}) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_TOOL_CALL,
  toolKind: kind,
  title: title,
  status: status,
  paths: paths,
  diffs: diffs,
  text: text,
);

/// An ordinary conversation, its second turn under way.
List<Item> fernItems() => [
  at(
    userSays(
      'u1',
      'The ferns get watered twice when the clocks change. Can you find out '
          'why?',
    ),
    const Duration(minutes: 14),
  ),
  at(
    agentSays(
      'm1',
      'I’ll look at how the timer picks its next run, then at what it does '
          'when an hour repeats.',
    ),
    const Duration(minutes: 14),
  ),
  call('r1', 'read', 'Read', paths: ['lib/timer.dart']),
  call('r2', 'read', 'Read', paths: ['lib/schedule.dart']),
  call('r3', 'search', 'Search for nextRun'),
  at(
    agentSays(
      'm2',
      'The next run is worked out from the **local** hour, so 02:30 comes '
          'twice on the last Sunday of October. Two ways to mend it:\n\n'
          '- Keep the last run in UTC and compare with `lastRun`\n'
          '- Skip a run less than an hour after the one before\n\n'
          'The first is right all year, and it’s four lines in '
          '`nextRun()`.',
    ),
    const Duration(minutes: 12),
  ),
  at(
    userSays('u2', 'The first one. Add a test for it too.'),
    const Duration(minutes: 1),
  ),
  at(
    agentSays('m3', 'On it: the last run goes to UTC first, then the test.'),
    const Duration(minutes: 1),
  ),
  call(
    'e1',
    'edit',
    'Edit',
    paths: ['lib/timer.dart'],
    diffs: [
      FileChange(
        path: 'lib/timer.dart',
        oldText: 'final last = store.lastRun;\nreturn last.add(day);\n',
        newText: 'final last = store.lastRun.toUtc();\nreturn last.add(day);\n',
      ),
    ],
  ),
  call('x1', 'execute', 'dart test test/timer_test.dart', status: 'in_progress')
    ..started = msAgo(const Duration(seconds: 8)),
];

/// A turn with the rest of what the transcript draws.
List<Item> fernToolItems() => [
  at(
    userSays('u1', 'Show me what changed, and check the pump’s log.'),
    const Duration(minutes: 9),
  ),
  Item(
    id: 'th',
    kind: ItemKind.ITEM_KIND_THOUGHT,
    text: 'The log is long. The last hour is what matters.',
  ),
  call('r1', 'read', 'Read', paths: ['logs/pump.log']),
  call('r2', 'search', 'Search for dry run'),
  Item(
    id: 'plan',
    kind: ItemKind.ITEM_KIND_PLAN,
    plan: [
      PlanEntry(content: 'Read the pump’s log', status: 'completed'),
      PlanEntry(content: 'Show the change', status: 'in_progress'),
      PlanEntry(content: 'Run the timer’s tests', status: 'pending'),
    ],
  ),
  at(
    agentSays(
      'm1',
      'One line changed:\n\n'
          '```dart\nfinal last = store.lastRun.toUtc(); // was local, and so '
          'ran twice in October\n```\n\n'
          '| Bed | Runs | Litres |\n| --- | --- | --- |\n'
          '| Ferns | 2 | 4.5 |\n| Moss | 1 | 1.2 |\n',
    ),
    const Duration(minutes: 8),
  ),
  Item(
    id: 'n1',
    kind: ItemKind.ITEM_KIND_NOTICE,
    status: 'branch_renamed',
    text: 'The branch is now quiet-moss',
  ),
  call(
    'x1',
    'execute',
    'dart test test/timer_test.dart',
    text: '00:01 +12: All tests passed!',
  ),
  at(
    agentSays('m2', 'The pump never ran dry, and the tests pass.'),
    const Duration(minutes: 6),
  ),
];

/// A question with a description on each option, and a box for another
/// answer.
Item fernQuestion() => Item(
  id: 'q',
  kind: ItemKind.ITEM_KIND_QUESTION,
  status: 'pending',
  fields: [
    Field(
      id: 'question_0',
      title: 'Missed run',
      description: 'What should a run missed while the power was out do?',
      type: FieldType.FIELD_TYPE_CHOICE,
      options: [
        Option(
          id: 'now',
          name: 'Water once the power is back',
          description: 'At most one run, however many were missed',
        ),
        Option(
          id: 'skip',
          name: 'Wait for the next run',
          description: 'The ferns can go a day without',
        ),
        Option(id: 'ask', name: 'Ask me each time'),
      ],
    ),
    Field(
      id: 'question_0_other',
      title: 'Other',
      type: FieldType.FIELD_TYPE_TEXT,
      otherFor: 'question_0',
      note: true,
    ),
  ],
);

/// Several questions at once, the first with any number of answers.
Item fernQuestions() => Item(
  id: 'qs',
  kind: ItemKind.ITEM_KIND_QUESTION,
  status: 'pending',
  fields: [
    Field(
      id: 'question_0',
      title: 'Beds',
      description: 'Which beds should the timer water?',
      type: FieldType.FIELD_TYPE_CHOICES,
      options: [
        Option(id: 'ferns', name: 'Ferns', description: 'Twice a day'),
        Option(id: 'moss', name: 'Moss', description: 'Once a day'),
        Option(id: 'herbs', name: 'Herbs'),
      ],
    ),
    Field(
      id: 'question_1',
      title: 'Start',
      description: 'When should the first run be?',
      type: FieldType.FIELD_TYPE_CHOICE,
      options: [
        Option(id: 'now', name: 'Now'),
        Option(id: 'night', name: 'Tonight'),
      ],
    ),
  ],
);

/// A permission prompt with a long command and a long option.
Item fernPermission() => Item(
  id: 'p',
  kind: ItemKind.ITEM_KIND_PERMISSION,
  status: 'pending',
  title: 'dart run tool/water.dart --bed ferns --litres 2.5 --dry-run',
  options: [
    Option(id: 'y', name: 'Yes'),
    Option(
      id: 'a',
      name: 'Yes, and don’t ask again for dart run in this folder',
    ),
    Option(id: 'n', name: 'No, and tell Claude what to do instead'),
  ],
);

/// The status of a chat that waits on an answer.
ChatStatus fernWaits() => ChatStatus(
  busy: true,
  waiting: true,
  started: msAgo(const Duration(minutes: 1)),
);

/// The phone with [c] open on [items], on [size].
Future<(Phone, FakeDaemon)> openFern(
  WidgetTester tester, {
  Chat? c,
  List<Item>? items,
  Size size = const Size(390, 844),
  EdgeInsets? insets,
  Brightness brightness = Brightness.light,
  double scale = 1,
  bool still = true,
}) async {
  if (scale != 1) {
    tester.platformDispatcher.textScaleFactorTestValue = scale;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  }
  final it = c ?? fernChat();
  final fake = FakeDaemon([it])..chatItems[it.id] = items ?? fernItems();
  final phone = await startPhone(
    tester,
    fake,
    size: size,
    insets: insets,
    brightness: brightness,
    still: still,
  );
  phone.opening.value = it.id;
  await tester.pumpAndSettle();
  // What moved as it opened takes a finger again.
  await tester.pump(Settled.wait);
  await tester.pumpAndSettle();
  return (phone, fake);
}
