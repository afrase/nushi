// What makes the phone's inbox sort and search its chats again, and that
// it does so once for all that changed between two builds.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/inbox.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';

/// A chat that nothing happens to, which counts what the lists read of it:
/// [sorted] of each sort, [searched] of each search.
class _Bystander extends ChatState {
  new(super.id, super.folder);

  int sorted = 0;
  int searched = 0;

  (int, int) get read => (sorted, searched);

  @override
  bool get archived {
    sorted++;
    return super.archived;
  }

  @override
  String get shownTitle {
    searched++;
    return super.shownTitle;
  }
}

/// Lists the agents under other names, as the daemon does on reconnect.
void _rename(Map<String, String> titles) => agentList.value = {
  for (final a in readyAgents())
    a.name: a.deepCopy()..title = titles[a.name] ?? a.title,
};

/// The inbox of [daemon] searched for [query], each one built put in
/// [made].
Future<void> _build(
  WidgetTester tester,
  Daemon daemon,
  String query,
  List<Inbox> made,
) => tester.pumpWidget(
  InboxBuilder(
    daemon: daemon,
    query: query,
    builder: (context, inbox) {
      made.add(inbox);
      return const SizedBox.shrink();
    },
  ),
);

List<String> _ids(List<ChatState> chats) => [for (final c in chats) c.id];

void main() {
  setUpAll(loadFonts);

  testWidgets('a search follows the assistant to another agent, its chat '
      'the same one', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await startInbox(tester, fake);
    final held = phone.daemon!.assistantChat;
    await searchFor(tester, 'claude');
    expect(restShown(tester), ['assistant', 'run', 'asleep']);
    final asked = fake.calls.length;

    final c = fake.chats.firstWhere((c) => c.id == assistantChatId)
      ..agent = 'codex';
    await sendChat(tester, fake, c);
    expect(phone.daemon!.assistantChat, same(held));
    expect(restShown(tester), ['run', 'asleep']);
    await searchFor(tester, 'codex');
    expect(restShown(tester), ['assistant', 'loose']);
    await sendChat(tester, fake, c..agent = 'claude');
    expect(restShown(tester), ['loose']);
    expect(fake.calls, hasLength(asked), reason: 'asked nothing');
    await endPhone(tester, phone);
  });

  testWidgets('a search finds chats by their agents’ names as they come, '
      'after a reconnect too', (tester) async {
    final fake = FakeDaemon(inboxChats())..assistantOn();
    final phone = await startInbox(tester, fake);
    await searchFor(tester, 'gardener');
    expect(find.text('No matching chats'), findsOne);
    final asked = fake.calls.length;

    _rename({'claude': 'Gardener'});
    await tester.pumpAndSettle();
    expect(needsShown(tester), ['ask']);
    expect(restShown(tester), ['assistant', 'run', 'asleep']);
    expect(find.bySemanticsLabel(RegExp(r'Recent\s+2 matches')), findsOne);
    expect(fake.calls, hasLength(asked), reason: 'asked nothing');

    // The daemon comes back with another CLI under that name.
    fake
      ..agents = [
        for (final a in readyAgents())
          a..title = a.name == 'codex' ? 'Gardener' : a.title,
      ]
      ..down = true;
    await phone.link!.check();
    await tester.pumpAndSettle();
    fake.down = false;
    await phone.link!.check(user: true);
    await tester.pumpAndSettle();
    expect(needsShown(tester), ['allow']);
    expect(restShown(tester), ['loose']);
    await endPhone(tester, phone, wait: const Duration(seconds: 40));
  });

  testWidgets('many chats changed before a frame are sorted and searched '
      'once, and what moves no chat costs neither', (tester) async {
    final phone = await startInbox(tester, FakeDaemon(inboxChats()));
    final daemon = phone.daemon!;
    final still = _Bystander('still', shed)
      ..title = 'Rake the leaves'
      ..agent = 'claude'
      ..created = DateTime(2026)
      ..updated = DateTime(2026);
    daemon.chats['still'] = still;
    final made = <Inbox>[];
    await _build(tester, daemon, 'the', made);
    // A change of one chat: what one sort and one search read.
    still.sorted = still.searched = 0;
    daemon.chats['idle']!
      ..title = 'Label the packets'
      ..look.notifyListeners();
    await tester.pump();
    final (sort, search) = still.read;
    expect(sort, greaterThan(0));
    expect(search, 1);
    still.sorted = still.searched = 0;

    // Every chat, twice, as a reconnect's list and events bring them.
    final at = DateTime(2030);
    for (var round = 0; round < 2; round++) {
      for (final (i, id) in ['idle', 'run', 'done', 'loose'].indexed) {
        daemon.chats[id]!
          ..updated = at.add(Duration(minutes: round == 0 ? -i : i))
          ..look.notifyListeners();
      }
    }
    daemon.chats['done']!
      ..title =
          'Sort some seeds' // no longer found
      ..look.notifyListeners();
    expect(still.read, (0, 0), reason: 'left to the build');
    final before = made.length;
    await tester.pump();
    expect(made, hasLength(before + 1));
    expect(_ids(made.last.recent), ['loose', 'run', 'idle', 'asleep', 'still']);
    expect(still.read, (sort, search));

    // What a busy chat tells all day moves nothing, and builds nothing.
    daemon.chats['run']!.status(ChatStatus(busy: true, background: 2));
    daemon.chats['run']!.look.notifyListeners();
    await tester.pump();
    expect(made, hasLength(before + 1));
    // The names again, as they were: searched, not sorted.
    _rename({});
    await tester.pump();
    expect(still.read, (sort, search + 1));
    await endPhone(tester, phone);
  });

  testWidgets('once gone it follows nothing', (tester) async {
    final phone = await startInbox(
      tester,
      FakeDaemon(inboxChats())..assistantOn(),
    );
    final daemon = phone.daemon!;
    final made = <Inbox>[];
    await _build(tester, daemon, 'claude', made);
    await tester.pumpWidget(const SizedBox.shrink());
    final n = made.length;
    _rename({'codex': 'Gardener'});
    daemon.listChanged();
    for (final c in daemon.everyChat) {
      c
        ..agent = 'codex'
        ..look.notifyListeners();
    }
    await tester.pump();
    expect(made, hasLength(n));
    await endPhone(tester, phone);
  });
}
