import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter/services.dart' show LogicalKeyboardKey;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/assistant_memory.dart';
import 'package:nushi/assistant/dream_card.dart';
import 'package:nushi/assistant/dream_report.dart';
import 'package:nushi/assistant/dream_words.dart';
import 'package:nushi/assistant/dreams.dart' show DreamRow;
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/assistant/memory_files.dart' show MemoryFileView;
import 'package:nushi/assistant/schedule_words.dart' show ScheduleTone;
import 'package:nushi/controls/plain_tabs.dart' show TabDot;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show FilesPane;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/markdown/markdown.dart' show AgentMarkdown;
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'assistant/u2_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's Memory page (beta 2, spec 10.5): its files, and under
// them the Last dream, whose card has its lines, warnings, Undo and Dream
// now, and the earlier dreams. The list decides the whole right side, a
// pick from its top (ADR 0168's amendment of 2026-12-17).

const _memory = AssistantPlace(AssistantPage.memory);

FakeDaemon _fake({List<Dream>? runs}) =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]))
      ..memoryHome()
      ..dreamsAre(runs ?? [lastNightRun(), nightBeforeRun(), quietRun()]);

Future<Daemon> _open(
  WidgetTester tester, {
  FakeDaemon? fake,
  Size size = const Size(1700, 900),
  Brightness? brightness,
  Place at = _memory,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  d
    ..select('c')
    ..go(at);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

/// The Memory page opened, then its Last dream picked.
Future<Daemon> _openDream(
  WidgetTester tester, {
  FakeDaemon? fake,
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  final d = await _open(tester, fake: fake, size: size, brightness: brightness);
  await pickLastDream(tester);
  return d;
}

/// Last night's dream failed before it kept a record: the newest kept
/// is the night before's.
FakeDaemon _failedNoRecord() {
  final fake = _fake(runs: [nightBeforeRun(), quietRun()]);
  final failed = lastNightRun();
  fake.schedules = [
    for (final s in fake.schedules)
      if (s.dream)
        s.deepCopy()
          ..last = (s.last.deepCopy()
            ..id = 'r-failed'
            ..started = failed.started
            ..ended = failed.ended
            ..outcome = 'failed'
            ..note = 'the agent quit before it answered')
      else
        s,
  ];
  return fake;
}

/// A long night's dream first, the card taller than the window.
FakeDaemon _longDream() =>
    _fake(runs: [longNightRun(), lastNightRun(), nightBeforeRun(), quietRun()]);

/// Whether the list's row named [name] is the picked one.
bool _picked(WidgetTester tester, String name) => tester
    .widget<Tap>(
      find
          .ancestor(
            of: find.descendant(
              of: find.byType(MemoryFileList),
              matching: find.text(name),
            ),
            matching: find.byType(Tap),
          )
          .first,
    )
    .selected;

/// The page's own top: where a pick's first line starts.
double _pageTop(WidgetTester tester) =>
    tester.getRect(find.byType(AssistantMemory)).top;

Finder _inCard(Finder f) =>
    find.descendant(of: find.byType(DreamCard), matching: f);

/// Every word on the dream card, as its texts draw them.
String _cardWords(WidgetTester tester) => [
  for (final w in tester.widgetList(_inCard(find.byType(RichText))))
    (w as RichText).text.toPlainText(),
].join('\n');

List<RestoreAssistantFileRequest> _restores(FakeDaemon f) =>
    f.beta2Calls.whereType<RestoreAssistantFileRequest>().toList();

void main() {
  setUpAll(loadFonts);

  group('its files', () {
    testWidgets("MEMORY.md with its lines, the topics, the journal's days, "
        'SOUL.md; MEMORY.md shown', (tester) async {
      final d = await _open(tester);
      for (final name in [
        'MEMORY.md',
        'memory/atlas.md',
        'memory/people.md',
        'journal',
        'SOUL.md',
      ]) {
        expect(find.text(name), findsWidgets, reason: name);
      }
      expect(find.text('8 lines'), findsNWidgets(2)); // the list and the view
      expect(find.text('2 days'), findsOne);
      expect(find.textContaining('Prefers short answers'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a pick shows that file; journal its newest day', (
      tester,
    ) async {
      final d = await _open(tester);
      await tester.tap(find.text('memory/people.md'));
      await tester.pumpAndSettle();
      expect(find.text('people'), findsOne); // its heading
      await tester.tap(find.text('journal'));
      await tester.pumpAndSettle();
      expect(find.text('journal/2026-10-28.md'), findsOne);
      expect(find.text('2026-10-28.md'), findsOne); // its heading
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a journal with no day says so', (tester) async {
      final fake = _fake()..memoryHome(days: []);
      final d = await _open(tester, fake: fake);
      await tester.tap(find.text('journal'));
      await tester.pumpAndSettle();
      expect(find.text('No journal days yet'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Open in Files shows the file; Open home in Files the home', (
      tester,
    ) async {
      final d = await _open(tester);
      await tester.tap(find.text('Open in Files'));
      await tester.pumpAndSettle();
      expect(find.byType(FilesPane), findsOne);
      expect(d.place, _memory);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Open home in Files opens the pane on the home', (
      tester,
    ) async {
      final d = await _open(tester);
      await tester.tap(find.text('Open home in Files'));
      await tester.pumpAndSettle();
      expect(find.byType(FilesPane), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('narrow, the files are a menu over the file', (tester) async {
      final d = await _open(tester, size: const Size(720, 900));
      expect(find.byType(MemoryFileList), findsNothing);
      expect(find.byType(MemoryFileMenu), findsOne);
      expect(find.byType(DreamCard), findsNothing);
      final menu = tester.getRect(find.byType(MemoryFileMenu));
      expect(
        menu.bottom,
        lessThan(tester.getRect(find.byType(MemoryFileView)).top),
      );
      await tester.tap(
        find.descendant(
          of: find.byType(MemoryFileMenu),
          matching: find.text('MEMORY.md'),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('SOUL.md').last);
      await tester.pumpAndSettle();
      expect(find.textContaining('who keeps a garden'), findsOne);
      expectTextInside(tester, 720);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('skeleton topics while memory/ is listed', (tester) async {
      final fake = _fake();
      final was = fake.streams;
      // A folder still on its way: a listing that never comes.
      final held = StreamController<WatchChatFolderResponse>();
      addTearDown(held.close);
      fake.streams = (i) => i is WatchChatFolderRequest && i.path == 'memory'
          ? held.stream
          : was?.call(i);
      final d = await _open(tester, fake: fake);
      expect(
        find.descendant(
          of: find.byType(MemoryFileList),
          matching: find.byType(Skeleton),
        ),
        findsWidgets,
      );
      expect(find.text('journal'), findsOne);
      await closeView(tester, d);
    }, variant: onMac);
  });

  group('the list decides the right side', () {
    testWidgets('a picked topic gone from memory/ gives way to MEMORY.md', (
      tester,
    ) async {
      final fake = _fake();
      final was = fake.streams;
      final topics = StreamController<WatchChatFolderResponse>();
      addTearDown(topics.close);
      FolderListing listing(List<String> names) => FolderListing(
        path: 'memory',
        entries: [for (final n in names) FolderEntry(name: n, kind: 'file')],
      );
      topics.add(
        WatchChatFolderResponse(
          folders: [
            listing(['atlas.md', 'people.md']),
          ],
        ),
      );
      fake.streams = (i) => i is WatchChatFolderRequest && i.path == 'memory'
          ? topics.stream
          : was?.call(i);
      final d = await _open(tester, fake: fake);
      await tester.tap(find.text('memory/people.md'));
      await tester.pumpAndSettle();
      expect(_picked(tester, 'memory/people.md'), isTrue);
      // A dream merged it into atlas.md.
      fake.files.remove('memory/people.md');
      topics.add(
        WatchChatFolderResponse(
          folders: [
            listing(['atlas.md']),
          ],
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('memory/people.md'), findsNothing);
      expect(_picked(tester, 'MEMORY.md'), isTrue);
      expect(
        tester.widget<MemoryFileView>(find.byType(MemoryFileView)).path,
        'MEMORY.md',
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('it opens on MEMORY.md, the dream only in the list', (
      tester,
    ) async {
      final d = await _open(tester, fake: _longDream());
      expect(_picked(tester, 'MEMORY.md'), isTrue);
      expect(_picked(tester, lastDreamName), isFalse);
      expect(find.byType(DreamCard), findsNothing);
      expect(find.byType(MemoryFileView), findsOne);
      // The dream's group comes under the files.
      expect(
        tester.getRect(find.text(lastDreamName)).top,
        greaterThan(tester.getRect(find.text('SOUL.md')).bottom),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a pick past a long dream shows its file from the top', (
      tester,
    ) async {
      // Under the card, the file was below a 900 high window's edge.
      final d = await _open(tester, fake: _longDream());
      await pickLastDream(tester);
      expect(find.byType(DreamCard), findsOne);
      expect(find.byType(MemoryFileView), findsNothing);
      // Read down the card, then pick a file.
      await tester.drag(find.byType(DreamCard), const Offset(0, -900));
      await tester.pumpAndSettle();
      expect(
        tester.getRect(find.byType(DreamCard)).top,
        lessThan(_pageTop(tester)),
      );
      await tester.tap(find.text('memory/people.md'));
      await tester.pumpAndSettle();
      expect(_picked(tester, 'memory/people.md'), isTrue);
      expect(find.byType(DreamCard), findsNothing);
      final file = tester.getRect(find.byType(MemoryFileView));
      expect(file.top, _pageTop(tester) + 20);
      expect(tester.getRect(find.text('people')).bottom, lessThan(900));
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Last dream shows the card alone, from its top, each pick', (
      tester,
    ) async {
      final d = await _open(tester, fake: _longDream());
      await pickLastDream(tester);
      expect(_picked(tester, lastDreamName), isTrue);
      expect(_picked(tester, 'MEMORY.md'), isFalse);
      final card = tester.getRect(find.byType(DreamCard));
      expect(card.top, _pageTop(tester) + 20);
      await tester.drag(find.byType(DreamCard), const Offset(0, -400));
      await tester.pumpAndSettle();
      await tester.tap(find.text('journal'));
      await tester.pumpAndSettle();
      expect(find.text('journal/2026-10-28.md'), findsOne);
      await pickLastDream(tester);
      expect(tester.getRect(find.byType(DreamCard)), card);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('narrow: Last dream in the menu, under Dream; picked, the '
        'card alone and its name on the menu', (tester) async {
      final d = await _open(tester, size: const Size(720, 900));
      await tester.tap(
        find.descendant(
          of: find.byType(MemoryFileMenu),
          matching: find.byType(MenuField),
        ),
      );
      await tester.pumpAndSettle();
      expect(
        tester.getRect(find.text(lastDreamName).last).top,
        greaterThan(tester.getRect(find.text('Consolidation').last).bottom),
      );
      expect(
        tester.getRect(find.text('Consolidation').last).top,
        greaterThan(tester.getRect(find.text('SOUL.md').last).bottom),
      );
      await tester.tap(find.text(lastDreamName).last);
      await tester.pumpAndSettle();
      expect(find.byType(DreamCard), findsOne);
      expect(find.byType(MemoryFileView), findsNothing);
      expect(
        find.descendant(
          of: find.byType(MemoryFileMenu),
          matching: find.text(lastDreamName),
        ),
        findsOne,
      );
      expect(
        tester.getRect(find.byType(MemoryFileMenu)).bottom,
        lessThan(tester.getRect(find.byType(DreamCard)).top),
      );
      expectTextInside(tester, 720);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('narrow: a pick keeps the focus on the menu', (tester) async {
      // A keyboard user tabs to the menu and opens it; the pick must not
      // take its field away, or the next Tab starts from the top.
      final d = await _open(tester, size: const Size(720, 900));
      bool inMenu() {
        var found = false;
        FocusManager.instance.primaryFocus?.context?.visitAncestorElements((e) {
          found = e.widget is MemoryFileMenu;
          return !found;
        });
        return found;
      }

      for (var i = 0; i < 40 && !inMenu(); i++) {
        await tester.sendKeyEvent(LogicalKeyboardKey.tab);
        await tester.pump();
      }
      expect(inMenu(), isTrue);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      await tester.pumpAndSettle();
      await tester.tap(find.text('SOUL.md').last);
      await tester.pumpAndSettle();
      expect(find.textContaining('who keeps a garden'), findsOne);
      expect(inMenu(), isTrue);
      await closeView(tester, d);
    }, variant: onMac);

    for (final width in [1700.0, 720.0]) {
      testWidgets('a dream that wants a look: the dot on Last dream until '
          'it is picked, ${width.toInt()} wide', (tester) async {
        final d = await _open(
          tester,
          fake: _fake(runs: [lastNightRun(removed: 20), quietRun()]),
          size: Size(width, 900),
        );
        final wide = width > 760;
        final where = wide
            ? find.byType(MemoryFileList)
            : find.byType(MemoryFileMenu);
        Finder dot() =>
            find.descendant(of: where, matching: find.byType(TabDot));
        // Memory opened on a file has not shown the dream.
        expect(dreamSeen.value, isEmpty);
        if (wide) {
          expect(dot(), findsOne);
          await pickLastDream(tester);
        } else {
          // Not on the field, which names MEMORY.md: on the entry.
          expect(dot(), findsNothing);
          await tester.tap(
            find.descendant(of: where, matching: find.byType(MenuField)),
          );
          await tester.pumpAndSettle();
          expect(
            find.descendant(
              of: find.byType(DreamIcon),
              matching: find.byType(TabDot),
            ),
            findsOne,
          );
          await tester.tap(find.text(lastDreamName).last);
          await tester.pumpAndSettle();
        }
        expect(dreamSeen.value, ['dream dream-3']);
        expect(dot(), findsNothing);
        await closeView(tester, d);
      }, variant: onMac);
    }

    for (final (what, change, tone) in [
      ('off', (Schedule s) => s.on = false, ScheduleTone.muted),
      (
        'not reading',
        (Schedule s) => s.problem = "Can't read schedules/dream.md.",
        ScheduleTone.crashed,
      ),
    ]) {
      testWidgets('the dream $what: Off on Last dream, wide and narrow', (
        tester,
      ) async {
        final fake = _fake();
        change(fake.schedules.firstWhere((s) => s.dream));
        final d = await _open(tester, fake: fake);
        final off = find.descendant(
          of: find.byType(MemoryFileList),
          matching: find.text(offWord),
        );
        expect(off, findsOne);
        expect(
          tester.widget<Text>(off).style?.color,
          tone.ink(NushiTheme.of(tester.element(off)).t),
        );
        // On the entry's row, not a file's.
        expect(
          tester.getRect(off).center.dy,
          moreOrLessEquals(
            tester.getRect(find.text(lastDreamName)).center.dy,
            epsilon: 2,
          ),
        );
        viewport(tester, const Size(720, 900));
        await tester.pumpAndSettle();
        await tester.tap(
          find.descendant(
            of: find.byType(MemoryFileMenu),
            matching: find.byType(MenuField),
          ),
        );
        await tester.pumpAndSettle();
        // The menu's detail, after the entry's name.
        final entry = find.textContaining(RegExp('$lastDreamName +$offWord'));
        expect(entry, findsOne);
        await tester.tap(entry);
        await tester.pumpAndSettle();
        expect(
          _inCard(
            find.textContaining(what == 'off' ? notTidied : "Can't read"),
          ),
          findsOne,
        );
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('the dream missing: Off on Last dream', (tester) async {
      final fake = _fake();
      fake.schedules = [
        for (final s in fake.schedules)
          if (!s.dream) s,
      ];
      final d = await _open(tester, fake: fake);
      final off = find.text(offWord);
      expect(off, findsOne);
      expect(
        tester.widget<Text>(off).style?.color,
        ScheduleTone.needs.ink(NushiTheme.of(tester.element(off)).t),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a dream that runs: no Off', (tester) async {
      final d = await _open(tester);
      expect(find.text(offWord), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('an ordinary dream: no dot on Last dream', (tester) async {
      final d = await _open(tester);
      expect(
        find.descendant(
          of: find.byType(MemoryFileList),
          matching: find.byType(TabDot),
        ),
        findsNothing,
      );
      await closeView(tester, d);
    }, variant: onMac);
  });

  group('the last dream', () {
    testWidgets('its time and counts, its days, its lines under the file', (
      tester,
    ) async {
      final d = await _openDream(tester);
      expect(_inCard(find.text('Consolidated today at 03:04')), findsOne);
      expect(_inCard(find.text('2 added, 1 removed')), findsOne);
      expect(
        _inCard(find.text('From chat, Tue 27 Oct to Wed 28 Oct')),
        findsOne,
      );
      expect(_inCard(find.text('MEMORY.md')), findsOne);
      expect(
        _inCard(find.text('The seed order goes out on Friday.')),
        findsOne,
      );
      final removed = tester.widget<Text>(
        _inCard(find.text('Ben is on call next week.')),
      );
      expect(removed.style?.decoration, TextDecoration.lineThrough);
      expect(_inCard(find.text('Undone')), findsNothing);
      // No warning for a run that removed little.
      expect(_inCard(find.textContaining('removed 1 of')), findsNothing);
      // The earlier dreams, each a line.
      expect(_inCard(find.text('Earlier consolidations')), findsOne);
      expect(_inCard(find.text('Wed 28 Oct 03:02, 1 added')), findsOne);
      expect(_inCard(find.text('Tue 27 Oct 03:05, nothing changed')), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the report as Markdown, folded to a few lines; Show all '
        'opens the rest and moves no control', (tester) async {
      final d = await _openDream(tester);
      final report = _inCard(find.byType(DreamReport));
      // Drawn as Markdown: no ** or backticks in any text on the card.
      expect(_cardWords(tester), isNot(contains('**')));
      expect(_cardWords(tester), isNot(contains('`')));
      expect(_cardWords(tester), contains('Consolidated memory.'));
      expect(_cardWords(tester), contains('memory/people.md'));
      expect(
        find.descendant(of: report, matching: find.byType(AgentMarkdown)),
        findsOne,
      );
      final folded = tester.getSize(report).height;
      expect(folded, lessThan(DreamReport.folded + 60));
      final fold = tester.getRect(_inCard(find.text(showAllWords)));
      final undo = tester.getRect(
        _inCard(buttonLabeled('Undo last consolidation')),
      );
      final dreamNow = tester.getRect(
        _inCard(buttonLabeled('Consolidate now')),
      );
      await tester.tap(_inCard(find.text(showAllWords)));
      await tester.pumpAndSettle();
      expect(tester.getSize(report).height, greaterThan(folded));
      // Its words and place stay; the buttons above it don't move.
      expect(tester.getRect(_inCard(find.text(showAllWords))), fold);
      expect(
        tester.getRect(_inCard(buttonLabeled('Undo last consolidation'))),
        undo,
      );
      expect(
        tester.getRect(_inCard(buttonLabeled('Consolidate now'))),
        dreamNow,
      );
      await tester.tap(_inCard(find.text(showAllWords)));
      await tester.pumpAndSettle();
      expect(tester.getSize(report).height, folded);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a short report has no fold', (tester) async {
      final d = await _openDream(tester, fake: _fake(runs: [quietRun()]));
      expect(_inCard(find.text(showAllWords)), findsNothing);
      expect(_cardWords(tester), contains('Nothing to change.'));
      await closeView(tester, d);
    }, variant: onMac);

    test('its time as it was: today, yesterday, or its date', () {
      final now = DateTime(2026, 12, 15, 10);
      expect(
        tidiedWords(DateTime(2026, 12, 15, 9, 13), now),
        'Consolidated today at 09:13',
      );
      expect(
        tidiedWords(DateTime(2026, 12, 14, 3), now),
        'Consolidated yesterday at 03:00',
      );
      expect(
        tidiedWords(DateTime(2026, 12, 12, 3), now),
        'Consolidated on Sat 12 Dec at 03:00',
      );
    });

    for (final (removed, warns) in [(11, false), (12, true)]) {
      testWidgets('removed $removed of 44: warned $warns', (tester) async {
        final d = await _openDream(
          tester,
          fake: _fake(runs: [lastNightRun(removed: removed)]),
        );
        expect(
          _inCard(find.text('The consolidation removed $removed of 44 lines.')),
          warns ? findsOne : findsNothing,
        );
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('chat/ changed: Restore brings back chat/ before the run', (
      tester,
    ) async {
      final fake = _fake(runs: [lastNightRun(chatChanged: true)]);
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.text(chatChangedWords)), findsOne);
      await tester.tap(_inCard(buttonLabeled('Restore')));
      await tester.pumpAndSettle();
      expect(_restores(fake).single.what, 'chat');
      expect(_restores(fake).single.run, 'dream-3');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('new rules, said in a line', (tester) async {
      final d = await _openDream(
        tester,
        fake: _fake(runs: [lastNightRun(newRules: true)]),
      );
      expect(_inCard(find.text(newRulesWords)), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('dream.md that does not read: its words and Restore', (
      tester,
    ) async {
      final fake = _fake();
      final dream = fake.schedules.firstWhere((s) => s.dream)
        ..problem = "Can't read schedules/dream.md: 'nightly' is not a when.";
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.text(dream.problem)), findsOne);
      expect(
        tester
            .widget<Button>(_inCard(buttonLabeled('Consolidate now')))
            .onPressed,
        isNull,
      );
      await tester.tap(_inCard(buttonLabeled('Restore')));
      await tester.pumpAndSettle();
      expect(_restores(fake).single.what, 'dream');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the dream off: not tidied, with Turn on', (tester) async {
      final fake = _fake();
      fake.schedules.firstWhere((s) => s.dream).on = false;
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.text('Memory is not consolidated')), findsOne);
      await tester.tap(_inCard(buttonLabeled('Turn on')));
      await tester.pumpAndSettle();
      expect(fake.schedulesSetOn.single.on, isTrue);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the last dream failed: says so', (tester) async {
      final fake = _fake();
      fake.schedules.firstWhere((s) => s.dream).last
        ..outcome = 'failed'
        ..note = 'the agent stopped answering';
      final d = await _openDream(tester, fake: fake);
      expect(
        _inCard(find.text('Failed: the agent stopped answering')),
        findsOne,
      );
      // Its head says the run failed, not that it tidied.
      expect(_inCard(find.text('Failed today at 03:04')), findsOne);
      expect(_inCard(find.text('Consolidated today at 03:04')), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a failed run with no record of its own: the head says when '
        'it failed, the counts when the last tidy was', (tester) async {
      final d = await _openDream(tester, fake: _failedNoRecord());
      expect(_inCard(find.text('Failed today at 03:04')), findsOne);
      expect(
        _inCard(find.text('Consolidated yesterday at 03:02: 1 added')),
        findsOne,
      );
      expect(_inCard(find.text('Consolidated today at 03:04')), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);

    test('a run that failed, stalled or was interrupted, as the head says '
        'it', () {
      final now = DateTime(2026, 12, 15, 10);
      ScheduleRunRow ran(ScheduleOutcome o, DateTime at) => ScheduleRunRow(
        id: 'r1',
        file: 'dream.md',
        name: 'Memory consolidation',
        started: at,
        ended: at,
        outcome: o,
      );
      expect(
        untidiedWords(
          ran(ScheduleOutcome.failed, DateTime(2026, 12, 15, 9, 13)),
          now,
        ),
        'Failed today at 09:13',
      );
      expect(
        untidiedWords(
          ran(ScheduleOutcome.interrupted, DateTime(2026, 12, 14, 3)),
          now,
        ),
        'Interrupted yesterday at 03:00',
      );
      expect(
        untidiedWords(
          ran(ScheduleOutcome.stalled, DateTime(2026, 12, 12, 3)),
          now,
        ),
        'Stalled on Sat 12 Dec at 03:00',
      );
    });

    for (final (note, said) in [
      (
        'the consolidation was stopped',
        'Interrupted: the consolidation was stopped',
      ),
      ('', 'Interrupted'),
    ]) {
      testWidgets('the last dream interrupted: says so ($said)', (
        tester,
      ) async {
        final fake = _fake();
        fake.schedules.firstWhere((s) => s.dream).last
          ..outcome = 'interrupted'
          ..note = note;
        final d = await _openDream(tester, fake: fake);
        expect(_inCard(find.text(said)), findsOne);
        await closeView(tester, d);
      }, variant: onMac);
    }

    testWidgets('no dream yet: when the first runs', (tester) async {
      final d = await _openDream(tester, fake: _fake(runs: []));
      expect(
        _inCard(find.textContaining('No consolidation yet. The first runs ')),
        findsOne,
      );
      expect(_inCard(find.text('Earlier consolidations')), findsNothing);
      final undo = tester.widget<Button>(
        _inCard(buttonLabeled('Undo last consolidation')),
      );
      expect(undo.onPressed, isNull);
      expect(undo.tooltip, 'No consolidation with changes to undo.');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('skeletons until the dreams are listed', (tester) async {
      final fake = _fake()
        ..on(
          (i) => i is ListDreamsRequest
              ? Completer<ListDreamsResponse>().future
              : null,
        );
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.byType(Skeleton)), findsWidgets);
      expect(_inCard(find.text('Last consolidation')), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("dreams that don't list: why in the card's place, and Try "
        'again lists them', (tester) async {
      var fails = true;
      final fake = _fake()
        ..on(
          (i) => i is ListDreamsRequest && fails
              ? throw ConnectException(
                  Code.unavailable,
                  "The home's history can't be opened",
                )
              : null,
        );
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.byType(Skeleton)), findsNothing);
      expect(
        _inCard(
          find.text(
            "The consolidations didn't load: "
            "The home's history can't be opened",
          ),
        ),
        findsOne,
      );
      // Nothing failed: no warning under it.
      expect(_inCard(find.byIcon(Icons.error_outline)), findsNothing);
      fails = false;
      await tester.tap(_inCard(find.text('Try again')));
      await tester.pumpAndSettle();
      expect(_inCard(find.text('Try again')), findsNothing);
      expect(_inCard(find.text('Last consolidation')), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets("dreams that don't list after a failure: the failure still "
        'shows under why', (tester) async {
      final fake = _failedNoRecord()
        ..on(
          (i) => i is ListDreamsRequest
              ? throw ConnectException(
                  Code.unavailable,
                  "The home's history can't be opened",
                )
              : null,
        );
      final d = await _openDream(tester, fake: fake);
      expect(_inCard(find.text('Try again')), findsOne);
      expect(
        _inCard(find.text('Failed: the agent quit before it answered')),
        findsOne,
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Dream now runs the dream, its spinner on itself, and the '
        'lines give way to skeletons', (tester) async {
      final fake = _fake();
      final d = await _openDream(tester, fake: fake);
      final before = tester.getRect(_inCard(buttonLabeled('Consolidate now')));
      await tester.tap(_inCard(buttonLabeled('Consolidate now')));
      await tester.pumpAndSettle();
      expect(fake.runsNow.single.file, 'dream.md');
      expect(_inCard(buttonLabeled('Consolidate now')), findsNothing);
      expect(tester.getRect(_inCard(buttonLabeled('Consolidating…'))), before);
      expect(
        find.descendant(
          of: _inCard(buttonLabeled('Consolidating…')),
          matching: find.byType(Spinner),
        ),
        findsOne,
      );
      expect(_inCard(find.byType(Skeleton)), findsWidgets);
      expect(
        tester
            .widget<Button>(_inCard(buttonLabeled('Undo last consolidation')))
            .tooltip,
        'The consolidation is running.',
      );
      await closeView(tester, d);
    }, variant: onMac);
  });

  group('Undo', () {
    testWidgets('its spinner while it waits, then the toast, the run marked '
        'undone and the next named', (tester) async {
      final fake = _fake();
      final gate = Completer<void>();
      fake.on(
        (i) => i is UndoDreamRequest
            ? gate.future.then((_) => fake.answerAssistant(i))
            : null,
      );
      final d = await _openDream(tester, fake: fake);
      final undo = _inCard(buttonLabeled('Undo last consolidation'));
      final at = tester.getRect(undo);
      await tester.tap(undo);
      await tester.pump(Waits.loading * 2);
      expect(
        find.descendant(of: undo, matching: find.byType(Spinner)),
        findsOne,
      );
      expect(tester.getRect(undo), at);
      gate.complete();
      await tester.pumpAndSettle();
      expect(
        fake.beta2Calls.whereType<UndoDreamRequest>().single.run,
        'dream-3',
      );
      expect(
        find.text(
          'Undid the consolidation of Thu 29 Oct. Memory is back to how it was '
          'at 03:04.',
        ),
        findsOne,
      );
      expect(_inCard(find.text('Undone')), findsOne);
      final added = tester.widget<Text>(
        _inCard(find.text('The seed order goes out on Friday.')),
      );
      expect(added.style?.decoration, TextDecoration.lineThrough);
      expect(
        _inCard(
          find.text(
            'Pressing it again undoes the consolidation of Wed 28 Oct.',
          ),
        ),
        findsOne,
      );
      expect(tester.getRect(undo), at);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a file the dream added and that changed since: the toast '
        'says it stays', (tester) async {
      final fake = _fake()..undoKept = ['memory/garden.md'];
      final d = await _openDream(tester, fake: fake);
      await tester.tap(_inCard(buttonLabeled('Undo last consolidation')));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'Undid the consolidation of Thu 29 Oct. Memory is back to how it was '
          'at 03:04. memory/garden.md changed since the consolidation, so it stays.',
        ),
        findsOne,
      );
      await closeView(tester, d);
    }, variant: onMac);

    test('the toast names several kept files together', () {
      const d = DreamRow(run: 'dream-1');
      expect(
        undidWords(
          d,
          kept: ['memory/garden.md', 'memory/bakery.md', 'memory/seeds.md'],
        ),
        'Undid the consolidation. memory/garden.md, memory/bakery.md and '
        'memory/seeds.md changed since the consolidation, so they stay.',
      );
      expect(undidWords(d), 'Undid the consolidation.');
    });

    testWidgets('nothing earlier: Undo off, saying why', (tester) async {
      final d = await _openDream(
        tester,
        fake: _fake(
          runs: [lastNightRun(undone: true), nightBeforeRun(undone: true)],
        ),
      );
      final undo = tester.widget<Button>(
        _inCard(buttonLabeled('Undo last consolidation')),
      );
      expect(undo.onPressed, isNull);
      expect(undo.tooltip, 'No earlier consolidation to undo.');
      expect(_inCard(find.text('No earlier consolidation to undo.')), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a run whose Undo was refused for good: Undo off, saying '
        'why', (tester) async {
      final d = await _openDream(
        tester,
        fake: _fake(runs: [lastNightRun(noUndo: true), nightBeforeRun()]),
      );
      const why =
          'A chat took a turn while this consolidation ran, so Undo '
          "can't tell its changes apart. The files it added stay.";
      final undo = tester.widget<Button>(
        _inCard(buttonLabeled('Undo last consolidation')),
      );
      expect(undo.onPressed, isNull);
      expect(undo.tooltip, why);
      expect(_inCard(find.text(why)), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a clash: where the files went, with Open in Files', (
      tester,
    ) async {
      final fake = _fake(
        runs: [
          lastNightRun(restored: 'restored/2026-10-29'),
          quietRun(),
        ],
      );
      final d = await _openDream(tester, fake: fake);
      expect(
        _inCard(
          find.text(
            'Memory changed since this consolidation. Its earlier files are in '
            'restored/2026-10-29.',
          ),
        ),
        findsOne,
      );
      await tester.tap(_inCard(find.text('Open in Files')));
      await tester.pumpAndSettle();
      expect(find.byType(FilesPane), findsOne);
      // Its button stays: a press again writes the same files.
      expect(
        tester
            .widget<Button>(_inCard(buttonLabeled('Undo last consolidation')))
            .onPressed,
        isNotNull,
      );
      await closeView(tester, d);
    }, variant: onMac);
  });

  // Memory's window golden, the sidebar hidden (it has its own).
  for (final b in Brightness.values) {
    testWidgets('the window on Memory, ${b.name}', (tester) async {
      sidebarHidden.value = true;
      final d = await _open(tester, brightness: b);
      await expectLater(
        find.byType(NushiApp),
        matchesGoldenFile('goldens/assistant_memory_1700_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        // What each pick shows, a long dream kept to its own entry.
        for (final (name, pick) in [
          ('memory', 'MEMORY.md'),
          ('topic', 'memory/people.md'),
          ('journal', 'journal'),
          ('dream', lastDreamName),
        ]) {
          renderTest('Memory, $pick picked, $w wide, ${b.name}', (
            tester,
          ) async {
            final d = await _open(
              tester,
              fake: _longDream(),
              size: Size(width, 900),
              brightness: b,
            );
            if (pick == lastDreamName) {
              await pickLastDream(tester);
            } else if (pick != 'MEMORY.md') {
              if (width < AssistantMemory.listFrom) {
                await tester.tap(
                  find.descendant(
                    of: find.byType(MemoryFileMenu),
                    matching: find.byType(MenuField),
                  ),
                );
                await tester.pumpAndSettle();
              }
              // A menu's entry with a count is one rich text.
              await tester.tap(find.textContaining(pick).last);
              await tester.pumpAndSettle();
            }
            expectTextInside(tester, width);
            await render(
              tester,
              find.byType(NushiApp),
              'memory_pick_${name}_${w}_${b.name}',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
        renderTest('Memory, a dream unseen, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _open(
            tester,
            fake: _fake(runs: [lastNightRun(removed: 20), quietRun()]),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'memory_unseen_${w}_${b.name}',
          );
          if (width < AssistantMemory.listFrom) {
            await tester.tap(
              find.descendant(
                of: find.byType(MemoryFileMenu),
                matching: find.byType(MenuField),
              ),
            );
            await tester.pumpAndSettle();
            await render(
              tester,
              find.byType(NushiApp),
              'memory_unseen_menu_${w}_${b.name}',
            );
          }
          await closeView(tester, d);
        }, variant: onMac);
        // A dream that doesn't run: Off on its entry.
        for (final (name, change) in [
          ('off', (Schedule s) => s.on = false),
          (
            'broken',
            (Schedule s) => s.problem = "Can't read schedules/dream.md.",
          ),
        ]) {
          renderTest('Memory, the dream $name, $w wide, ${b.name}', (
            tester,
          ) async {
            final fake = _fake();
            change(fake.schedules.firstWhere((s) => s.dream));
            final d = await _open(
              tester,
              fake: fake,
              size: Size(width, 900),
              brightness: b,
            );
            if (width < AssistantMemory.listFrom) {
              await tester.tap(
                find.descendant(
                  of: find.byType(MemoryFileMenu),
                  matching: find.byType(MenuField),
                ),
              );
              await tester.pumpAndSettle();
            }
            expectTextInside(tester, width);
            await render(
              tester,
              find.byType(NushiApp),
              'memory_dream_${name}_${w}_${b.name}',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
        renderTest('Memory, a consolidation running, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _openDream(
            tester,
            size: Size(width, 900),
            brightness: b,
          );
          await tester.tap(_inCard(buttonLabeled('Consolidate now')));
          await tester.pumpAndSettle();
          expect(_inCard(buttonLabeled('Consolidating…')), findsOne);
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'memory_consolidating_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Memory, $w wide, ${b.name}', (tester) async {
          final d = await _openDream(
            tester,
            size: Size(width, 900),
            brightness: b,
          );
          await render(tester, find.byType(NushiApp), 'memory_${w}_${b.name}');
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Memory, its report open, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _openDream(
            tester,
            size: Size(width, 900),
            brightness: b,
          );
          await tester.tap(_inCard(find.text(showAllWords)));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'memory_report_open_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Memory, the dream failed, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _openDream(
            tester,
            fake: _failedNoRecord(),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'memory_failed_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Memory, a large removal, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _openDream(
            tester,
            fake: _fake(runs: [lastNightRun(removed: 20), quietRun()]),
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'memory_large_removal_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest('Memory undone with a clash before, $w wide, ${b.name}', (
          tester,
        ) async {
          final fake = _fake(
            runs: [
              lastNightRun(undone: true, chatChanged: true, removed: 20),
              nightBeforeRun(),
              quietRun(),
            ],
          );
          final d = await _openDream(
            tester,
            fake: fake,
            size: Size(width, 900),
            brightness: b,
          );
          await tester.tap(find.text(showAllWords));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'memory_undone_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        renderTest("Memory, dreams that don't list, $w wide, ${b.name}", (
          tester,
        ) async {
          final fake = _fake()
            ..on(
              (i) => i is ListDreamsRequest
                  ? throw ConnectException(
                      Code.unavailable,
                      "The home's history can't be opened",
                    )
                  : null,
            );
          final d = await _openDream(
            tester,
            fake: fake,
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'memory_not_listed_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}
