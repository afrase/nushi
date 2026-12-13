import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/assistant/memory_files.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show FilesPane;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'assistant/u2_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's Memory page (beta 2, spec 10.5): its files.

const _memory = AssistantPlace(AssistantPage.memory);

FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]))
      ..memoryHome();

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

    testWidgets('narrow, the files are a menu over the card', (tester) async {
      final d = await _open(tester, size: const Size(720, 900));
      expect(find.byType(MemoryFileList), findsNothing);
      expect(find.byType(MemoryFileMenu), findsOne);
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

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        renderTest('Memory, $w wide, ${b.name}', (tester) async {
          final d = await _open(tester, size: Size(width, 900), brightness: b);
          await render(tester, find.byType(NushiApp), 'memory_${w}_${b.name}');
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}
