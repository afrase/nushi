import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/alerts_macos.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/history_table.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/sidebar/status_bar.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_breakdown.dart';
import 'package:nushi/window/nothing_open.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'usage_fixtures.dart';

// The assistant's chat is kept out of the app's chats at the source
// (ADR 0168): Daemon.chats never holds it, Daemon.assistantChat does, and
// a lookup by id (chatOf) sees both. So no list shows it: recent folders,
// the sidebar, the status bar, notifications, Chat history, usage and
// Restart's ask.

/// The assistant's chat's title in these tests.
const _title = 'Morning helper';

/// Chat c, chat h, a chat of the user's own started in the assistant's
/// home, and the assistant on, its chat running a turn and asking.
FakeDaemon _fake() {
  final fake = withAssistant(
    FakeDaemon([
      chat('c', 'claude', 'Prune the roses', status: ChatStatus(busy: true)),
      chat('h', 'claude', 'Read the notes', folder: assistantHome, age: 1),
    ]),
  );
  fake.chats.removeWhere((c) => c.id == assistantChatId);
  fake.assistantOn(title: _title);
  fake.chats.last.status = ChatStatus(
    busy: true,
    waiting: true,
    canSleep: true,
  );
  return fake;
}

/// Lets the app's calls and the events they bring settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 5; i++) {
    await tester.pump();
  }
}

void main() {
  setUpAll(loadFonts);

  testWidgets('held apart: not in chats, found by chatOf and selected', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    expect(d.chats.keys, unorderedEquals(['c', 'h']));
    final a = d.assistantChat!;
    expect(a.id, assistantChatId);
    expect(a.title, _title);
    expect(d.chatOf(assistantChatId), same(a));
    expect(d.chatOf('c'), same(d.chats['c']));
    expect(d.chatOf('nope'), isNull);
    expect(d.chatOf(null), isNull);
    expect(d.everyChat, contains(a));
    d.selectedId = assistantChatId;
    expect(d.selected, same(a));
    // Its events reach it.
    fake.emit(
      EventsResponse(chatId: assistantChatId, status: ChatStatus(busy: false)),
    );
    await _settle(tester);
    expect(a.busy, isFalse);
    await closeView(tester, d);
  });

  testWidgets('turned off: let go, and back when turned on again', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d.selectedId = assistantChatId;
    fake
      ..assistantOff()
      ..sendAssistant();
    await _settle(tester);
    expect(d.assistantChat, isNull);
    expect(d.chatOf(assistantChatId), isNull);
    expect(d.selectedId, isNull);
    expect(d.chats.keys, unorderedEquals(['c', 'h']));
    fake
      ..assistantOn()
      ..sendAssistant();
    await _settle(tester);
    expect(d.assistantChat?.id, assistantChatId);
    expect(d.chats.keys, unorderedEquals(['c', 'h']));
    await closeView(tester, d);
  });

  testWidgets('turned off while the app was away: not listed, nothing kept '
      'for it forgotten', (tester) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    chatOpened.value = {...chatOpened.value, assistantChatId: 1};
    fake.assistantOff();
    await fake.restart(tester);
    expect(d.assistantChat, isNull);
    expect(chatOpened.value, contains(assistantChatId));
    fake.assistantOn();
    await fake.restart(tester);
    expect(d.assistantChat?.id, assistantChatId);
    expect(d.chats.keys, unorderedEquals(['c', 'h']));
    await closeView(tester, d);
  });

  testWidgets('recent folders never offer its home', (tester) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    final labels = [for (final e in folderEntries(d, onPick: (_) {})) e.label];
    expect(labels, contains('nushi'));
    expect(labels, isNot(contains('home')));
    await closeView(tester, d);
  });

  testWidgets("the window's recent folders leave its home out", (tester) async {
    viewport(tester, const Size(1700, 900));
    final fake = _fake();
    final d = await fake.connect(tester);
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    Finder recent(String name) => find.descendant(
      of: find.byType(NothingOpen),
      matching: find.text(name),
    );
    expect(recent('nushi'), findsOne);
    expect(recent('home'), findsNothing);
    // Nor does the sidebar list it.
    expect(find.text(_title), findsNothing);
    expect(find.text('Read the notes'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the status bar's memory and asleep count leave it out", (
    tester,
  ) async {
    viewport(tester, const Size(720, 360));
    const mb = 1 << 20;
    final fake = _fake();
    fake.chats.last.status = ChatStatus(asleep: true);
    fake.chats.first.status = ChatStatus(canSleep: true);
    fake.answer = (input) => switch (input) {
      GetMemoryRequest() => GetMemoryResponse(
        daemon: Int64(24 * mb),
        app: Int64(410 * mb),
        chats: {'c': Int64(230 * mb), assistantChatId: Int64(96 * mb)}.entries,
      ),
      _ => null,
    };
    final d = await fake.connect(tester);
    await tester.pumpWidget(
      themed(
        Align(alignment: Alignment.bottomCenter, child: StatusBar(d)),
        banner: false,
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.memory));
    await tester.pumpAndSettle();
    expect(find.text('Prune the roses', findRichText: true), findsOne);
    expect(find.text(_title, findRichText: true), findsNothing);
    expect(find.text('96 MB'), findsNothing);
    expect(find.textContaining('asleep'), findsNothing);
    await closeView(tester, d);
  });

  // Unlike the lists, the Mac's notices take it in, as the phone's
  // pushes do: "Assistant" asks or finished (ADR 0168).
  testWidgets('its question and its turn end are notified as Assistant', (
    tester,
  ) async {
    final posted = <Object?>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(alertsChannel, (c) async {
          if (c.method == 'post') {
            final args = c.arguments as Map;
            posted.add('${args['chat']}: ${args['title']}');
          }
          return c.method == 'status' ? 'authorized' : null;
        });
    addTearDown(
      () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(alertsChannel, null),
    );
    final fake = _fake();
    final d = await fake.connect(tester);
    final alerts = ChatAlerts(d);
    for (final id in [assistantChatId, 'c']) {
      fake
        ..emit(
          EventsResponse(
            chatId: id,
            item: ItemEvent(
              item: Item(
                id: '$id-q',
                kind: ItemKind.ITEM_KIND_QUESTION,
                status: 'pending',
              ),
            ),
          ),
        )
        ..emit(
          EventsResponse(
            chatId: id,
            status: ChatStatus(ended: TurnEnd.TURN_END_DONE),
          ),
        );
    }
    await tester.pump(const Duration(seconds: 3));
    expect(
      posted,
      unorderedEquals([
        '$assistantChatId: Assistant has a question',
        '$assistantChatId: Assistant finished',
        'c: Claude has a question',
        'c: Claude finished',
      ]),
    );
    alerts.dispose();
    d.dispose();
  });

  testWidgets("Chat history doesn't list its copy", (tester) async {
    final now = fixtureNow.millisecondsSinceEpoch;
    final copies = [
      for (final (id, title) in [
        ('a', 'Fix the login redirect'),
        (assistantChatId, _title),
      ])
        TranscriptCopy(
          chatId: id,
          title: title,
          agent: 'claude',
          bytes: Int64(40 << 10),
          lastWrittenMs: Int64(now - 60000),
        ),
    ];
    final settings = settingsFake(copies: copies);
    final fake = withAssistant(FakeDaemon(settingsChats))
      ..settings = settings.settings
      ..answer = settings.answer;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.history);
    final rows = [
      for (final r in tester.widgetList<HistoryRowView>(
        find.byType(HistoryRowView),
      ))
        r.row.copy.chatId,
    ];
    expect(rows, ['a']);
    await closeView(tester, d);
  });

  testWidgets("usage doesn't list it among the chats", (tester) async {
    final usage = busyUsage()
      ..chats.add(
        UsageChat(
          chatId: assistantChatId,
          title: _title,
          agent: 'claude',
          totals: usageTotals(usd: 99, input: 900000, output: 90000),
        ),
      );
    final fake = withAssistant(settingsFake()..usage = usage);
    final d = await fake.connect(tester);
    viewport(tester, const Size(1000, 1700));
    await pumpSettings(
      tester,
      d,
      SettingsSection.usage,
      size: const Size(1000, 1700),
    );
    Finder inBreakdown(String text) => find.descendant(
      of: find.byType(UsageBreakdown),
      matching: find.text(text),
    );
    await tester.tap(inBreakdown('Chats'));
    await tester.pumpAndSettle();
    expect(inBreakdown('Release notes'), findsOneWidget);
    expect(inBreakdown(_title), findsNothing);
    await closeView(tester, d);
  });

  testWidgets("Restart's ask counts only the user's chats", (tester) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await tester.pumpWidget(
      MaterialApp(
        theme: const NushiTheme(Tokens.dark).toThemeData(),
        home: Builder(
          builder: (context) => TextButton(
            onPressed: () => restartDaemonAsking(context, d),
            child: const Text('go'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('go'));
    await tester.pumpAndSettle();
    expect(find.textContaining('stops 1 running turn'), findsOneWidget);
    expect(
      fake.calls.whereType<ListTerminalsRequest>().map((r) => r.chatId),
      isNot(contains(assistantChatId)),
    );
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });
}
