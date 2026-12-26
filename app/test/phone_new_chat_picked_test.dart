// An agent picked by hand on the phone's New chat, and the computer's list
// of agents changing after: gone, it gives way to the default; only not
// ready, it stays, says why, and is what a start asks for. Neither happens
// under a press, nor while a start is on its way. The default agent's
// turns: phone_new_chat_start_test.dart.
import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/start_failure.dart';
import 'package:nushi/phone/trust_dialog.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';
import 'new_chat_fixture.dart';

const _problem = 'Sign in on your computer.';

final Finder _startChat = find.text('Start chat');

/// A daemon whose starts give `new`, and whose folders [check] answers for.
FakeDaemon _fake({FutureOr<CheckFolderResponse> Function()? check}) =>
    FakeDaemon(usualChats())
      ..answer = (input) => switch (input) {
        CheckFolderRequest() => check?.call() ?? CheckFolderResponse(),
        StartChatRequest() => StartChatResponse(chatId: 'new'),
        _ => null,
      };

/// Codex is [gone], or only not ready, and the phone hears of it.
void _changes(FakeDaemon fake, {required bool gone}) {
  if (gone) {
    uninstall(fake, 'codex');
  } else {
    final i = fake.agents.indexWhere((a) => a.name == 'codex');
    fake.agents[i] = fake.agents[i].deepCopy()
      ..ready = false
      ..problem = _problem;
  }
  agentList.value = {for (final a in fake.agents) a.name: a};
}

/// What shows once Codex has changed: the default in its place if it's
/// [gone], else Codex still, and why it isn't ready.
void _expectAfter(WidgetTester tester, {required bool gone}) {
  final agent = gone ? 'Claude' : 'Codex';
  expect(pickedRows(tester), [agent, 'shed']);
  expect(barSays(tester), '$agent in /Users/me/shed');
  expect(choice('Codex'), gone ? findsNothing : findsOne);
  expect(find.text(_problem), gone ? findsNothing : findsOne);
}

void main() {
  setUpAll(loadFonts);

  for (final gone in [true, false]) {
    final how = gone ? 'removed' : 'no longer ready';
    final then = gone ? 'claude' : 'codex';

    testWidgets('one picked, $how under a press: the press starts no other', (
      tester,
    ) async {
      final fake = _fake();
      final phone = await openNewChat(tester, fake);
      await pickRow(tester, 'Codex');
      final at = tester.getCenter(_startChat);
      final press = await tester.startGesture(at);
      await tester.pump(const Duration(milliseconds: 60));
      _changes(fake, gone: gone);
      await tester.pump();
      await press.up();
      await tester.pumpAndSettle();
      if (gone) {
        // It was for Codex, as is a tap just after.
        _expectAfter(tester, gone: gone);
        await tester.tapAt(at);
        await tester.pump();
        expect(fake.started, isEmpty);
        await tester.pump(Settled.wait);
        await tester.tapAt(at);
        await tester.pumpAndSettle();
      }
      expect(fake.started.single.agent, then);
      await endPhone(tester, phone);
    });

    testWidgets('one picked, $how, then started as it shows', (tester) async {
      final fake = _fake();
      final phone = await openNewChat(tester, fake);
      await pickRow(tester, 'Codex');
      _changes(fake, gone: gone);
      await tester.pumpAndSettle();
      _expectAfter(tester, gone: gone);
      await tester.pump(Settled.wait);
      await tester.tap(_startChat);
      await tester.pumpAndSettle();
      expect(fake.started.single.agent, then);
      await endPhone(tester, phone);
    });

    for (final fails in [false, true]) {
      testWidgets('one picked, $how while its folder is read, and the start '
          '${fails ? 'fails' : 'is cancelled'}', (tester) async {
        var held = Completer<CheckFolderResponse>();
        final fake = _fake(check: () => held.future);
        final phone = await openNewChat(tester, fake);
        await pickRow(tester, 'Codex');
        final at = tester.getCenter(_startChat);
        await tester.tap(_startChat);
        await tester.pump();
        _changes(fake, gone: gone);
        await tester.pump();
        // What is starting stays shown.
        expect(find.text('Starting…'), findsOne);
        expect(barSays(tester), 'Codex in /Users/me/shed');
        if (fails) {
          held.completeError(
            ConnectException(Code.internal, 'the folder went away'),
          );
          await tester.pumpAndSettle();
          expect(find.byType(StartFailure), findsOne);
        } else {
          held.complete(CheckFolderResponse(key: 'k', runs: folderRuns));
          await tester.pumpAndSettle();
          expect(find.text('Start Codex here?'), findsOne);
          await tester.tap(find.text('Cancel'));
          await tester.pumpAndSettle();
          expect(find.byType(TrustDialog), findsNothing);
        }
        _expectAfter(tester, gone: gone);
        expect(fake.started, isEmpty);
        expect(fake.calls.whereType<TrustFolderRequest>(), isEmpty);

        // The next start is a press of its own, for what shows now.
        held = Completer()..complete(CheckFolderResponse());
        await tester.pump(Settled.wait);
        expect(tester.getCenter(_startChat), at);
        await tester.tapAt(at);
        await tester.pumpAndSettle();
        expect(fake.started.single.agent, then);
        expect(fake.started.single.folder, shed);
        await endPhone(tester, phone);
      });
    }
  }
}
