// What the phone's New chat screen starts: what it shows, also when an agent
// changed under the press. Picking, and Start chat in reach:
// phone_new_chat_test.dart.
import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';
import 'new_chat_fixture.dart';

const _step = Duration(milliseconds: 20);

final Finder _startChat = find.text('Start chat');

/// A daemon whose starts give `new`.
FakeDaemon _fake() =>
    FakeDaemon(usualChats())
      ..answer = (input) =>
          input is StartChatRequest ? StartChatResponse(chatId: 'new') : null;

/// The agents as the computer lists them from now on, heard of at once.
void _hear(FakeDaemon fake) =>
    agentList.value = {for (final a in fake.agents) a.name: a};

void main() {
  setUpAll(loadFonts);

  group('what is shown is what starts', () {
    testWidgets('an agent used elsewhere meanwhile changes neither', (
      tester,
    ) async {
      final fake = _fake();
      final phone = await openNewChat(tester, fake);
      expect(barSays(tester), 'Claude in /Users/me/shed');
      fake.emit(
        EventsResponse(
          chatId: 'later',
          chat: chat('later', 'codex', 'Prune the pears', folder: seeds),
        ),
      );
      await tester.pumpAndSettle();
      expect(phone.daemon!.chats['later'], isNotNull);
      expect(defaultAgent(phone.daemon!, ['claude', 'codex']), 'codex');
      // Nor as the agents are read again.
      _hear(fake);
      await tester.pumpAndSettle();
      expect(pickedRows(tester), ['Claude', 'shed']);
      expect(barSays(tester), 'Claude in /Users/me/shed');
      await tester.tap(_startChat);
      await tester.pumpAndSettle();
      expect(
        (fake.started.single.agent, fake.started.single.folder),
        ('claude', shed),
      );
      await endPhone(tester, phone);
    });

    for (final (how, change) in <(String, void Function(FakeDaemon))>[
      ('removed', (fake) => uninstall(fake, 'claude')),
      (
        'no longer ready',
        (fake) => fake.agents = [
          for (final a in fake.agents)
            if (a.name == 'claude')
              a.deepCopy()
                ..ready = false
                ..problem = 'Sign in on your computer.'
            else
              a,
        ],
      ),
    ]) {
      testWidgets('its agent $how under a press: the press starts nothing, '
          'nor does the tap after it', (tester) async {
        final fake = _fake();
        final phone = await openNewChat(tester, fake);
        final at = tester.getCenter(_startChat);

        // Held as the list comes.
        final press = await tester.startGesture(at);
        await tester.pump(const Duration(milliseconds: 60));
        change(fake);
        _hear(fake);
        await tester.pump();
        await press.up();
        await tester.pump();
        expect(pickedRows(tester).first, isNot('Claude'));
        // Fresh, just after.
        await tester.tapAt(at);
        await tester.pump(_step);
        expect(fake.started, isEmpty);
        await tester.pump(Settled.wait);
        await tester.tapAt(at);
        await tester.pumpAndSettle();
        expect(fake.started.single.agent, isNot('claude'));
        await endPhone(tester, phone);
      });

      testWidgets('its agent $how, not drawn yet: a tap starts nothing', (
        tester,
      ) async {
        final fake = _fake();
        final phone = await openNewChat(tester, fake);
        change(fake);
        _hear(fake);
        expect(barSays(tester), 'Claude in /Users/me/shed');
        await tester.tapAt(tester.getCenter(_startChat));
        await tester.pumpAndSettle();
        expect(fake.started, isEmpty);
        await endPhone(tester, phone);
      });
    }

    testWidgets('an agent tapped stays, whatever else is removed or listed '
        'late', (tester) async {
      final fake = _fake();
      final held = Completer<ListAgentsResponse>();
      final phone = await startPhone(tester, fake, still: true);
      fake.on((input) => input is ListAgentsRequest ? held.future : null);
      await tester.tap(find.bySemanticsLabel('New chat'));
      await tester.pumpAndSettle();
      await pickRow(tester, 'Codex');
      uninstall(fake, 'claude');
      held.complete(ListAgentsResponse(agents: fake.agents));
      await tester.pumpAndSettle();
      expect(choice('Claude'), findsNothing);
      expect(pickedRows(tester), ['Codex', 'shed']);
      await tester.pump(Settled.wait);
      await tester.tap(_startChat);
      await tester.pumpAndSettle();
      expect(fake.started.single.agent, 'codex');
      await endPhone(tester, phone);
    });
  });
}
