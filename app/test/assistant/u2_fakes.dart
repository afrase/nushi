import 'dart:async';
import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/controls/controls.dart' show MenuField;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../fake_daemon.dart';
import '../fixture_now.dart';

// The Memory page's states (beta 2's U2) on FakeDaemon: the assistant's
// home as its files list reads it, and dream runs in each state its card
// shows. Invented data only.

/// `MEMORY.md` in the invented home: a heading and six lines.
const memoryText =
    '# Memory\n\n'
    '- Works on Atlas, a scheduling app, with Dana, Ben and Cai.\n'
    '- Morning meetings start at 10:00.\n'
    '- Prefers short answers, opinion first.\n'
    '- Dana runs onboarding; wants numbers weekly.\n'
    '- Cai leads hiring.\n'
    '- Ben is on call from 2 to 6 November.\n';

/// A time [ago] before [fixtureNow], in Unix milliseconds.
Int64 _ms(Duration ago) => msAgo(ago);

/// The home's folders as WatchChatFolder lists them, by path.
FolderListing _listing(String path, List<String> files) => FolderListing(
  path: path,
  entries: [for (final f in files) FolderEntry(name: f, kind: 'file')],
);

/// The Memory page's sides of [FakeDaemon].
extension U2Fakes on FakeDaemon {
  /// Fills the assistant's home: `MEMORY.md` ([memory], none when null),
  /// `memory/`'s [topics] and `journal/`'s [days] (file names), each with
  /// a line or two, and `SOUL.md`. The folders are listed by a watch that
  /// stays open until the test ends.
  void memoryHome({
    String? memory = memoryText,
    List<String> topics = const ['atlas.md', 'people.md'],
    List<String> days = const ['2026-10-27.md', '2026-10-28.md'],
  }) {
    files['MEMORY.md'] = memory == null ? null : utf8.encode(memory);
    files['SOUL.md'] = utf8.encode('# About me\n\nMika, who keeps a garden.\n');
    for (final t in topics) {
      files['memory/$t'] = utf8.encode('# ${t.split('.').first}\n\nNotes.\n');
    }
    for (final d in days) {
      files['journal/$d'] = utf8.encode('# $d\n\nWatered the ferns.\n');
    }
    final listings = {'memory': topics, 'journal': days};
    final was = streams;
    streams = (input) {
      if (input case WatchChatFolderRequest(:final path)
          when listings.containsKey(path)) {
        final c = StreamController<WatchChatFolderResponse>()
          ..add(
            WatchChatFolderResponse(folders: [_listing(path, listings[path]!)]),
          );
        addTearDown(c.close);
        return c.stream;
      }
      return was?.call(input);
    };
  }

  /// Sets ListDreams' answer to [runs], newest first, Undo's next being
  /// [next] (the newest in place with changes when null).
  /// The dream's schedule row, when there is one, has the newest run as
  /// its last, as the daemon's would.
  void dreamsAre(List<Dream> runs, {String? next}) {
    dreams = runs;
    if (runs.firstOrNull case final newest?) {
      schedules = [
        for (final s in schedules)
          if (s.dream)
            s.deepCopy()
              ..last = (s.last.deepCopy()
                ..due = newest.started
                ..started = newest.started
                ..ended = newest.ended
                ..outcome = 'done')
          else
            s,
      ];
    }
    nextDream =
        next ??
        runs
            .where((d) => d.undone == 0 && d.added + d.removed > 0)
            .firstOrNull
            ?.run ??
        '';
  }
}

/// Picks the Memory page's Last dream: its row in the list, or where the
/// page is narrow its entry in the menu.
Future<void> pickLastDream(WidgetTester tester) async {
  final list = find.byType(MemoryFileList);
  if (list.evaluate().isNotEmpty) {
    await tester.tap(
      find.descendant(of: list, matching: find.text(lastDreamName)),
    );
  } else {
    await tester.tap(
      find.descendant(
        of: find.byType(MemoryFileMenu),
        matching: find.byType(MenuField),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text(lastDreamName).last);
  }
  await tester.pumpAndSettle();
}

/// Last night's run's report, as the dream writes one: Markdown with a
/// bold lead, a list and inline code, taller than the card's fold.
const lastNightReport =
    '**Consolidated memory.** Merged the two on-call lines and added the seed '
    'order date.\n'
    '\n'
    '- Moved the hiring note to `memory/people.md`.\n'
    '- Kept the seed order in `MEMORY.md` until **Friday**.\n'
    '- Left the journal as it was: nothing in it is older than a week.\n'
    '\n'
    'Nothing the chat still needs was removed.';

/// Last night's run: two lines added and one removed in `MEMORY.md`, from
/// two days of chat, at 03:04 today; [undone], [restored], [chatChanged]
/// and [newRules] as given, [removed] and [trackedBefore] for a large
/// removal.
Dream lastNightRun({
  bool undone = false,
  String restored = '',
  bool chatChanged = false,
  bool newRules = false,
  int removed = 1,
  int trackedBefore = 44,
  bool noUndo = false,
}) => Dream(
  run: 'dream-3',
  commit: 'c3',
  before: 'c2',
  started: _ms(const Duration(hours: 8, minutes: 56)),
  ended: _ms(const Duration(hours: 8, minutes: 52)),
  report: lastNightReport,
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
  removed: removed,
  trackedBefore: trackedBefore,
  chatChanged: chatChanged,
  newRules: newRules,
  undone: undone ? _ms(const Duration(minutes: 1)) : Int64.ZERO,
  restored: restored,
  noUndo: noUndo,
);

/// The night before's: one line added, still in place.
Dream nightBeforeRun({bool undone = false}) => Dream(
  run: 'dream-2',
  commit: 'c2',
  before: 'c1',
  started: _ms(const Duration(days: 1, hours: 8, minutes: 58)),
  ended: _ms(const Duration(days: 1, hours: 8, minutes: 55)),
  report: 'Added the seed order.',
  days: ['2026-10-27'],
  added: 1,
  trackedBefore: 43,
  undone: undone ? _ms(const Duration(minutes: 1)) : Int64.ZERO,
);

/// Two nights before: nothing changed.
Dream quietRun() => Dream(
  run: 'dream-1',
  commit: 'c1',
  before: 'c0',
  started: _ms(const Duration(days: 2, hours: 8, minutes: 55)),
  ended: _ms(const Duration(days: 2, hours: 8, minutes: 54)),
  report: 'Nothing to change.',
  days: ['2026-10-26'],
  trackedBefore: 43,
);

/// A busy night in the garden: twenty-one lines across three files, the
/// card taller than a wide window, with the earlier runs after it.
Dream longNightRun() => Dream(
  run: 'dream-4',
  commit: 'c4',
  before: 'c3',
  started: _ms(const Duration(hours: 8, minutes: 50)),
  ended: _ms(const Duration(hours: 8, minutes: 44)),
  report: lastNightReport,
  days: ['2026-10-26', '2026-10-27', '2026-10-28'],
  files: [
    DreamFile(
      path: 'MEMORY.md',
      added: [
        'The bakery stall opens at 07:30 on Saturdays.',
        'Sourdough starter is fed at 21:00.',
        'Rye loaves sell out first; bake twelve.',
        'The greenhouse vents open above 24 degrees.',
        'Seed order goes out on Friday.',
      ],
      removed: [
        'The stall opens at 08:00.',
        'Feed the starter twice a day.',
        'Bake eight rye loaves.',
      ],
    ),
    DreamFile(
      path: 'memory/garden.md',
      added: [
        'Tomatoes in bed 3, beans in bed 4.',
        'Mulch the roses before the first frost.',
        'The pear tree needs a stake on its windward side.',
        'Compost turned every second Sunday.',
        'Basil goes by the kitchen door.',
      ],
      removed: ['Tomatoes in bed 2.', 'Turn the compost weekly.'],
    ),
    DreamFile(
      path: 'memory/bakery.md',
      added: [
        'Flour comes from the mill on Tuesdays.',
        'Croissant dough rests overnight in the cold room.',
        'The new oven runs 10 degrees hot.',
        'Cinnamon buns on Sundays only.',
      ],
      removed: [
        'Flour arrives on Mondays.',
        'Croissant dough rests four hours.',
      ],
    ),
  ],
  added: 14,
  removed: 7,
  trackedBefore: 60,
);
