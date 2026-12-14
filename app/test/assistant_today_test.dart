import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_area.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/chat_header.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/composer/composer.dart' show assistantHint;
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/transcript/day_line.dart' show dayWords;
import 'package:nushi/worktrees/worktree.dart' show NewChatBar;

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's place (ADR 0168) as it shows: its sidebar row, its
// header and Today, the chat with its column beside it.

const _today = AssistantPlace(AssistantPage.today);
const _schedules = AssistantPlace(AssistantPage.schedules);

/// Chat c and the assistant on.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

/// The window at [size] on the assistant's [place].
Future<Daemon> _open(
  WidgetTester tester, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
  AssistantPlace place = _today,
  FakeDaemon? fake,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  d
    ..select('c')
    ..go(place);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('it opens on Today: its header, the chat with its hint, and '
      'the column with the day', (tester) async {
    final d = await _open(tester);
    expect(find.byType(AssistantHeader), findsOne);
    expect(find.byType(ChatHeader), findsNothing);
    expect(find.byType(ChatView), findsOne);
    expect(find.byType(TodayColumn), findsOne);
    expect(find.byType(DetailsPanel), findsNothing);
    expect(
      find.descendant(
        of: find.byType(TodayColumn),
        matching: find.text(dayWords(clock())),
      ),
      findsOne,
    );
    expect(find.text(assistantHint), findsOne);
    expect(find.text('Idle'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fresh chat shows no folder under its box', (tester) async {
    // Turned on just now: its chat has no message yet.
    final fake = _fake()..chatItems[assistantChatId] = [];
    final d = await _open(tester, fake: fake);
    expect(d.assistantChat!.likelyFresh, isTrue);
    expect(find.text(assistantHint), findsOne);
    expect(find.byType(NewChatBar), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its tabs go between its pages and stay put', (tester) async {
    final d = await _open(tester);
    // In the header: the Schedules page has its own title.
    Rect at(String tab) => tester.getRect(
      find.descendant(
        of: find.byType(AssistantHeader),
        matching: find.text(tab),
      ),
    );
    final today = at('Today');
    final schedules = at('Schedules');
    await tester.tap(find.text('Schedules'));
    await tester.pumpAndSettle();
    expect(d.place, _schedules);
    expect(find.byType(ChatView), findsNothing);
    expect(find.byType(TodayColumn), findsNothing);
    expect(at('Today'), today);
    expect(at('Schedules'), schedules);
    await tester.tap(find.text('Today'));
    await tester.pumpAndSettle();
    expect(d.place, _today);
    expect(find.byType(ChatView), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Find opens the chat’s find bar; from Schedules, on Today', (
    tester,
  ) async {
    final d = await _open(tester, place: _schedules);
    await tester.tap(find.text('Find'));
    await tester.pumpAndSettle();
    expect(d.place, _today);
    expect(find.byType(FindBar), findsOne);
    expect(d.assistantChat!.find.focus.hasFocus, isTrue);
    d.assistantChat!.find.close();
    await tester.pumpAndSettle();
    // ⌘F from Schedules too.
    d.go(_schedules);
    await tester.pumpAndSettle();
    await press(tester, LogicalKeyboardKey.keyF, cmd: true);
    expect(d.place, _today);
    expect(find.byType(FindBar), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('⋯ opens its home in Files, which stays beside both pages', (
    tester,
  ) async {
    final d = await _open(tester);
    await tester.tap(find.byTooltip('Assistant menu'));
    await tester.pumpAndSettle();
    expect(find.text('Agent: Claude'), findsOne);
    expect(find.text('Turn off assistant…'), findsOne);
    await tester.tap(find.text('Open home in Files'));
    await tester.pumpAndSettle();
    expect(find.byType(FilesPane), findsOne);
    // Right of the transcript.
    expect(
      tester.getRect(find.byType(FilesPane)).left,
      greaterThanOrEqualTo(tester.getRect(find.byType(ChatView)).right),
    );
    // The pane narrows the header to the tabs' menu.
    d.go(_schedules);
    await tester.pumpAndSettle();
    expect(find.byType(FilesPane), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('⋯’s Turn off asks first, then turns it off and leaves the '
      'place', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    Future<void> ask() async {
      await tester.tap(find.byTooltip('Assistant menu'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Turn off assistant…'));
      await tester.pumpAndSettle();
      expect(find.text('Turn off the assistant?'), findsOne);
    }

    await ask();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(fake.assistantSets, isEmpty);
    expect(d.place, _today);
    await ask();
    await tester.tap(find.text('Turn off'));
    await tester.pumpAndSettle();
    expect(fake.assistantSets.single.on, isFalse);
    expect(d.place, const ChatPlace());
    expect(find.byType(AssistantArea), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('⋯’s agent opens Settings › Assistant', (tester) async {
    final d = await _open(tester);
    await tester.tap(find.byTooltip('Assistant menu'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Agent: Claude'));
    await tester.pumpAndSettle();
    expect(d.settingsOpen?.section, SettingsSection.assistant);
    await closeView(tester, d);
  }, variant: onMac);

  // Today's window golden: the chat with its column, the sidebar hidden
  // (it has its own).
  for (final b in Brightness.values) {
    testWidgets('the window on Today, ${b.name}', (tester) async {
      sidebarHidden.value = true;
      final d = await _open(tester, brightness: b);
      await expectLater(
        find.byType(NushiApp),
        matchesGoldenFile('goldens/assistant_today_1700_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  group('renders', () {
    for (final b in renderThemes) {
      final name = b.name;
      for (final width in [1700.0, 720.0]) {
        renderTest('its menu and home in Files on both pages, '
            '${width.toInt()} wide, $name', (tester) async {
          final d = await _open(tester, size: Size(width, 900), brightness: b);
          final w = width.toInt();
          // The narrow header's pages menu, open.
          if (width < 1000) {
            await tester.tap(find.text('Today'));
            await tester.pumpAndSettle();
            await render(
              tester,
              find.byType(NushiApp),
              'assistant_pages_menu_${w}_$name',
            );
            await tester.tapAt(Offset.zero);
            await tester.pumpAndSettle();
          }
          await tester.tap(find.byTooltip('Assistant menu'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_menu_${w}_$name',
          );
          await tester.tap(find.text('Open home in Files'));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_files_today_${w}_$name',
          );
          d.go(_schedules);
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_files_schedules_${w}_$name',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }

    for (final b in renderThemes) {
      final name = b.name;
      for (final width in [1700.0, 720.0]) {
        for (final hidden in [false, true]) {
          renderTest('Today, ${width.toInt()} wide, sidebar '
              '${hidden ? 'hidden' : 'shown'}, $name', (tester) async {
            sidebarHidden.value = hidden;
            final d = await _open(
              tester,
              size: Size(width, 900),
              brightness: b,
            );
            expect(find.byType(AssistantArea), findsOne);
            await render(
              tester,
              find.byType(NushiApp),
              'assistant_today_${width.toInt()}_'
              '${hidden ? 'hidden' : 'sidebar'}_$name',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
      }
    }
  });
}
