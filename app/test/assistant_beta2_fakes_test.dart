import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// FakeDaemon's shared knobs for the assistant's beta 2, as the app sees
// them: a daemon of beta 1, offers on, off and unreadable, the dream
// runs, the assistant chat's items and a folder's MCP servers.

FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

void main() {
  testWidgets('a daemon of beta 1', (tester) async {
    final fake = _fake()..beforeBeta2();
    final d = await fake.connect(tester);
    expect(d.daemonApi, assistantApi);
    expect(d.hasAssistant, isTrue);
    expect(d.hasAssistantBeta2, isFalse);
    await closeView(tester, d);
  });

  testWidgets('offers off, then unreadable, reach the app', (tester) async {
    final fake = _fake()..offers(on: false);
    final d = await fake.connect(tester);
    expect(d.assistant.value!.offersOff, isTrue);
    expect(d.assistant.value!.offersProblem, isEmpty);
    fake
      ..offers(on: false, problem: "Can't read options.json: not JSON")
      ..sendAssistant();
    await tester.pump();
    expect(d.assistant.value!.offersOff, isTrue);
    expect(d.assistant.value!.offersProblem, contains('not JSON'));
    fake
      ..offers(on: true)
      ..sendAssistant();
    await tester.pump();
    expect(d.assistant.value!.offersOff, isFalse);
    expect(d.assistant.value!.offersProblem, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('the dream runs, listed', (tester) async {
    final fake = _fake()
      ..dreams = dreamRuns()
      ..nextDream = 'dream-2';
    final d = await fake.connect(tester);
    await d.fetchDreams();
    final runs = d.dreams.value!;
    expect(runs.next, 'dream-2');
    expect(runs.list.map((r) => (r.run, r.added, r.removed)), [
      ('dream-2', 2, 1),
      ('dream-1', 0, 0),
    ]);
    expect(runs.last!.files.single.added, hasLength(2));
    await closeView(tester, d);
  });

  testWidgets("the assistant chat's items, and a folder's MCP servers", (
    tester,
  ) async {
    final fake = _fake()
      ..assistantChatItems = [userSays('a-u9', 'What is due this week?')]
      ..mcpServersIn[assistantHome] = [
        McpServer(name: 'mail', scope: 'project', state: 'connected'),
      ]
      ..readsMcpOf({'claude'});
    expect(fake.chatItems[assistantChatId]!.single.id, 'a-u9');
    expect(fake.agents.where((a) => a.mcp).map((a) => a.name), ['claude']);
    final d = await fake.connect(tester);
    final r = await d.client.listMcpServers(
      ListMcpServersRequest(folder: assistantHome, agent: 'claude'),
    );
    expect(r.servers.single.name, 'mail');
    await closeView(tester, d);
  });
}
