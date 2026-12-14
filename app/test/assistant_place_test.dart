import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_area.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/open_file.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/window/visits.dart';
import 'package:nushi/window/where_you_were.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's place (ADR 0168): one place per page, kept across a
// relaunch as `#assistant/<page>`, and the place its chat shows in.

const _today = AssistantPlace(AssistantPage.today);
const _schedules = AssistantPlace(AssistantPage.schedules);

void main() {
  test('equal on the same page only', () {
    expect(_today, const AssistantPlace(AssistantPage.today));
    expect(_today.hashCode, const AssistantPlace(AssistantPage.today).hashCode);
    expect(_today, isNot(_schedules));
    expect(_today, isNot(const ChatPlace()));
    expect(const Visit(_today), isNot(const Visit(_schedules)));
    expect({
      _today,
      _schedules,
      AssistantPlace(AssistantPage.values.first),
    }, hasLength(2));
  });

  test('kept as #assistant/<page>, and read back', () {
    const where = Where(
      chat: 'c',
      view: _schedules,
      visits: [
        Visit(ChatPlace(), chat: 'c'),
        Visit(_today),
        Visit(_schedules),
      ],
      at: 2,
    );
    expect(where.json['view'], 'assistant/schedules');
    expect(where.json['visits'], [
      'c',
      '#assistant/today',
      '#assistant/schedules',
    ]);
    expect(Where.read(where.json), where);
    // Memory (beta 2) comes back too.
    const memory = AssistantPlace(AssistantPage.memory);
    expect(Where.read({'view': 'assistant/memory'})!.view, memory);
    expect(const Where(view: memory, visits: [Visit(memory)]).json['visits'], [
      '#assistant/memory',
    ]);
    // To do (API 173) comes back too; a page this app doesn't know comes
    // back as no place.
    expect(
      Where.read({'view': 'assistant/todo'})!.view,
      const AssistantPlace(AssistantPage.todo),
    );
    expect(Where.read({'view': 'assistant/inbox'})!.view, const ChatPlace());
    expect(
      Where.read({
        'visits': ['#assistant/inbox', 'c'],
      })!.visits,
      [const Visit(ChatPlace(), chat: 'c')],
    );
  });

  testWidgets('Back and Forward go between its pages', (tester) async {
    final fake = withAssistant(
      FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
    );
    final d = await fake.connect(tester);
    d
      ..select('c')
      ..go(_today)
      ..go(_schedules);
    expect(d.place, _schedules);
    d.goBack();
    expect(d.place, _today);
    d.goBack();
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    d.goForward();
    expect(d.place, _today);
    await closeView(tester, d);
  });

  testWidgets('a relaunch on its place while it is off comes back on the '
      'chat behind it', (tester) async {
    whereYouWere.value = const Where(chat: 'c', view: _today);
    final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')]);
    final d = await fake.connect(tester);
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    await closeView(tester, d);
  });

  testWidgets('in its place its chat is picked and shows: the daemon is '
      'told the Mac views it', (tester) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d.select('c');
    await tester.pump();
    d.go(_today);
    await tester.pump();
    expect(d.selectedId, assistantChatId);
    expect(d.selected, same(d.assistantChat));
    expect(d.chatBehindAssistant, 'c');
    expect(d.chatShows, isTrue);
    expect(d.macView.showing, assistantChatId);
    expect(
      fake.calls.whereType<SetDeviceViewRequest>().last.chatId,
      assistantChatId,
    );
    // Another page: still its chat, the chat behind it kept, but its
    // transcript out of sight: the daemon is told the Mac views nothing.
    d.go(_schedules);
    await tester.pump();
    expect(d.selectedId, assistantChatId);
    expect(d.chatBehindAssistant, 'c');
    expect((d.chatShows, d.transcriptShows), (true, false));
    expect(d.macView.showing, '');
    expect(fake.calls.whereType<SetDeviceViewRequest>().last.chatId, '');
    d.go(_today);
    await tester.pump();
    expect(d.transcriptShows, isTrue);
    expect(
      fake.calls.whereType<SetDeviceViewRequest>().last.chatId,
      assistantChatId,
    );
    // Left for a chat's place from Schedules: the chat behind it, shown.
    d
      ..go(_schedules)
      ..back();
    await tester.pump();
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    expect(d.chatBehindAssistant, isNull);
    expect(d.chatShows, isTrue);
    expect(fake.calls.whereType<SetDeviceViewRequest>().last.chatId, 'c');
    await closeView(tester, d);
  });

  testWidgets('left for GitHub, the chat behind it is picked, not shown', (
    tester,
  ) async {
    final d = await _fake().connect(tester);
    d
      ..select('c')
      ..go(_today)
      ..go(const GitHubPlace());
    expect(d.selectedId, 'c');
    expect(d.chatShows, isFalse);
    await closeView(tester, d);
  });

  testWidgets('its chat outside its place: not shown', (tester) async {
    final d = await _fake().connect(tester);
    d.selectedId = assistantChatId; // never by a pick
    expect(d.chatShows, isFalse);
    await closeView(tester, d);
  });

  testWidgets('picking its chat opens its place, on the page it is on', (
    tester,
  ) async {
    final d = await _fake().connect(tester);
    d
      ..select('c')
      ..select(assistantChatId);
    expect(d.place, _today);
    expect(d.chatBehindAssistant, 'c');
    d
      ..go(_schedules)
      ..select(assistantChatId);
    expect(d.place, _schedules);
    // A chat picked from it: the chat's place, nothing kept behind.
    d.select('c');
    expect(d.place, const ChatPlace());
    expect(d.chatBehindAssistant, isNull);
    await closeView(tester, d);
  });

  testWidgets('turned off while it shows: back on the chat behind it', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    d
      ..select('c')
      ..go(_today);
    fake
      ..assistantOff()
      ..sendAssistant();
    for (var i = 0; i < 5; i++) {
      await tester.pump();
    }
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    expect(d.chatShows, isTrue);
    // Back passes over its place now.
    expect(d.canGoForward, isFalse);
    d.goBack();
    expect(d.place, const ChatPlace());
    await closeView(tester, d);
  });

  testWidgets('the window: its chat in its place, and ⌘P opens its files', (
    tester,
  ) async {
    viewport(tester, const Size(1700, 900));
    final d = await _fake().connect(tester);
    d
      ..select('c')
      ..go(_today);
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    expect(find.byType(AssistantArea), findsOne);
    expect(
      find.text('Two things today: the seed order and the shed key.'),
      findsOne,
    );
    await press(tester, LogicalKeyboardKey.keyP, cmd: true);
    expect(find.byType(OpenFileBox), findsOne);
    expect(
      tester.widget<OpenFileBox>(find.byType(OpenFileBox)).folder,
      assistantHome,
    );
    await closeView(tester, d);
  }, variant: onMac);
}

/// Chat c and the assistant on.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));
