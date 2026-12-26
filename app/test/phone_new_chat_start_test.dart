// What the phone's New chat screen starts, and only with a yes that was
// meant: the trust question that comes under the finger that pressed Start
// chat, one the screen has left behind, and an agent that changed under
// the press. Picking, and Start chat in reach: phone_new_chat_test.dart.
import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_ask.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/start_bar.dart';
import 'package:nushi/phone/start_failure.dart';
import 'package:nushi/phone/trust_dialog.dart';

import 'agent_gone_fixtures.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'inbox_fixture.dart';
import 'new_chat_fixture.dart';

const _step = Duration(milliseconds: 20);

final Finder _startChat = find.text('Start chat');

CheckFolderResponse _untrusted() =>
    CheckFolderResponse(key: 'k', runs: folderRuns);

/// A daemon whose folders [check] answers for, and whose starts give `new`.
FakeDaemon _fake({FutureOr<CheckFolderResponse> Function()? check}) =>
    FakeDaemon(usualChats())
      ..answer = (input) => switch (input) {
        CheckFolderRequest() => check?.call() ?? CheckFolderResponse(),
        TrustFolderRequest() => TrustFolderResponse(),
        StartChatRequest() => StartChatResponse(chatId: 'new'),
        _ => null,
      };

void _expectNothing(FakeDaemon fake) {
  expect(fake.calls.whereType<TrustFolderRequest>(), isEmpty);
  expect(fake.started, isEmpty);
}

/// The agents as the computer lists them from now on, heard of at once.
void _hear(FakeDaemon fake) =>
    agentList.value = {for (final a in fake.agents) a.name: a};

void main() {
  setUpAll(loadFonts);

  for (final still in [false, true]) {
    final motion = still ? ', with no motion' : '';

    for (final agent in ['Claude', 'Deshi']) {
      testWidgets('taps on Start chat, however many, approve nothing as '
          '$agent’s question comes under them$motion', (tester) async {
        final fake = _fake(check: _untrusted);
        if (agent == 'Deshi') {
          fake.agents = fake.agents
              .where((a) => {'claude', 'deshi'}.contains(a.name))
              .toList();
        }
        final (:size, :insets) = iPhones['390']!;
        final phone = await openNewChat(
          tester,
          fake,
          size: size,
          insets: insets,
          still: still,
        );
        await pickRow(tester, agent);
        await tester.pump(Settled.wait);
        final r = tester.getRect(find.widgetWithText(Button, 'Start chat'));
        // Along the button: some of it is where a way on comes.
        final yes = <Offset>{};
        for (final part in [0.2, 0.4, 0.6, 0.8]) {
          final at = Offset(r.left + r.width * part, r.top + 4);
          await tester.tapAt(at);
          while (find.byType(TrustDialog).evaluate().isEmpty) {
            await tester.pump(_step);
          }
          for (final way in [
            'Start anyway',
            'Start with them',
            'Start without them',
          ]) {
            final button = find.widgetWithText(Button, way);
            if (button.evaluate().isEmpty) continue;
            if (tester.getRect(button).contains(at)) yes.add(at);
          }
          for (var t = Duration.zero; t < Settled.wait - _step; t += _step) {
            await tester.tapAt(at);
            await tester.pump(_step);
          }
          _expectNothing(fake);
          // A tap beside the question, or on Cancel, is a no at once.
          if (find.byType(TrustDialog).evaluate().isNotEmpty) {
            await tester.tap(find.text('Cancel'), warnIfMissed: false);
          }
          await tester.pumpAndSettle();
          await tester.pump(Settled.wait);
          _expectNothing(fake);
        }
        expect(yes, isNotEmpty, reason: 'one was under the finger');

        // Meant, it starts.
        await tester.tap(_startChat);
        await tester.pumpAndSettle();
        await tester.pump(Settled.wait);
        final way = agent == 'Deshi' ? 'Start without them' : 'Start anyway';
        await tester.tap(find.text(way));
        await tester.pumpAndSettle();
        expect(fake.started, hasLength(1));
        expect(
          fake.calls.whereType<TrustFolderRequest>(),
          hasLength(agent == 'Deshi' ? 0 : 1),
        );
        await endPhone(tester, phone);
      });
    }

    testWidgets('Cancel takes a tap at once, and a screen reader every '
        'answer$motion', (tester) async {
      final semantics = tester.ensureSemantics();
      final fake = _fake(check: _untrusted);
      final phone = await openNewChat(tester, fake, still: still);
      await tester.tap(_startChat);
      while (find.byType(TrustDialog).evaluate().isEmpty) {
        await tester.pump(_step);
      }
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(find.byType(TrustDialog), findsNothing);
      _expectNothing(fake);

      await tester.tap(_startChat);
      while (find.byType(TrustDialog).evaluate().isEmpty) {
        await tester.pump(_step);
      }
      await tester.pump(_step);
      final node = tester.getSemantics(
        find.widgetWithText(Button, 'Start anyway'),
      );
      expect(node.getSemanticsData().hasAction(SemanticsAction.tap), isTrue);
      tester.binding.performSemanticsAction(
        SemanticsActionEvent(
          type: SemanticsAction.tap,
          viewId: tester.view.viewId,
          nodeId: node.id,
        ),
      );
      await tester.pumpAndSettle();
      expect(fake.started, hasLength(1));
      semantics.dispose();
      await endPhone(tester, phone);
    });
  }

  for (final (name, size, scale, keyboard) in const [
    ('320', Size(320, 568), 1.0, 0.0),
    ('320 at 2', Size(320, 568), 2.0, 0.0),
    ('its side', Size(844, 390), 1.0, 0.0),
    ('its side at 2', Size(844, 390), 2.0, 0.0),
    ('its side at 2 over the keyboard', Size(844, 390), 2.0, 0.52),
  ]) {
    testWidgets('$name: every word of the question can be read, and each '
        'answer pressed', (tester) async {
      for (final way in ['Start with them', 'Start without them', 'Cancel']) {
        final fake = _fake(check: _untrusted);
        fake.agents = fake.agents
            .where((a) => {'claude', 'deshi'}.contains(a.name))
            .toList();
        final phone = await openNewChat(tester, fake, size: size, scale: scale);
        await pickRow(tester, 'Deshi');
        if (keyboard > 0) {
          await tester.ensureVisible(find.byType(TextField));
          await tester.showKeyboard(find.byType(TextField));
          await keyboardUp(tester, phone, keyboard);
        }
        await tester.pump(Settled.wait);
        await tester.tap(_startChat);
        await tester.pumpAndSettle();
        expectTextInside(tester, size.width);
        final last = find.text(folderRuns.last.command);
        await tester.dragUntilVisible(
          find.text(way),
          find.byType(TrustRuns),
          const Offset(0, -60),
        );
        await tester.pumpAndSettle();
        final button = find.widgetWithText(Button, way);
        await tester.ensureVisible(button);
        await tester.pumpAndSettle();
        final box = tester.getRect(button);
        expect(box.top, greaterThanOrEqualTo(0));
        expect(box.bottom, lessThanOrEqualTo(size.height * (1 - keyboard)));
        expect(last, findsOne);
        // Nothing of the words is cut.
        expectWordsWhole(tester, button);
        await tester.pump(Settled.wait);
        await tester.tap(button);
        await tester.pumpAndSettle();
        expect(find.byType(TrustDialog), findsNothing);
        expect(fake.started, hasLength(way == 'Cancel' ? 0 : 1));
        await endPhone(tester, phone);
      }
    });
  }

  group('left while the folder is read', () {
    for (final (answer, how) in [
      (_untrusted, 'a folder that asks'),
      (CheckFolderResponse.new, 'one that does not'),
    ]) {
      testWidgets('nothing is asked or started, in another New chat either: '
          '$how', (tester) async {
        final held = <Completer<CheckFolderResponse>>[];
        final fake = _fake(check: () => (held..add(Completer())).last.future);
        final phone = await openNewChat(tester, fake);
        await tester.tap(_startChat);
        await tester.pump();
        expect(phone.platform.back(), isTrue);
        await tester.pumpAndSettle();
        await tester.tap(find.bySemanticsLabel('New chat'));
        await tester.pumpAndSettle();
        await pickRow(tester, 'seeds', '/Users/me/play');
        held.first.complete(answer());
        await tester.pumpAndSettle();
        expect(find.byType(TrustDialog), findsNothing);
        expect(newChatShown, findsOne);
        _expectNothing(fake);

        // The one there asks for its own.
        await tester.pump(Settled.wait);
        await tester.tap(_startChat);
        await tester.pump();
        held.last.complete(_untrusted());
        await tester.pumpAndSettle();
        await tester.pump(Settled.wait);
        await tester.tap(find.text('Start anyway'));
        await tester.pumpAndSettle();
        expect(fake.started.single.folder, shop);
        expect(fake.calls.whereType<TrustFolderRequest>().single.folder, shop);
        await endPhone(tester, phone);
      });
    }

    testWidgets('an answer that comes as the screen slides away is too late', (
      tester,
    ) async {
      final held = Completer<CheckFolderResponse>();
      final fake = _fake(check: () => held.future);
      final phone = await openNewChat(tester, fake, still: false);
      await tester.tap(_startChat);
      await tester.pump();
      await tester.tap(find.bySemanticsLabel('Back').last);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 60));
      expect(newChatShown, findsOne, reason: 'still sliding');
      held.complete(_untrusted());
      await tester.pumpAndSettle();
      expect(find.byType(TrustDialog), findsNothing);
      _expectNothing(fake);
      await endPhone(tester, phone);
    });

    testWidgets('a yes whose screen went before the daemon kept it starts '
        'nothing', (tester) async {
      final held = Completer<TrustFolderResponse>();
      final fake = _fake(check: _untrusted)
        ..on((input) => input is TrustFolderRequest ? held.future : null);
      final phone = await openNewChat(tester, fake);
      await tester.tap(_startChat);
      await tester.pumpAndSettle();
      await tester.pump(Settled.wait);
      await tester.tap(find.text('Start anyway'));
      await tester.pump();
      await tester.pump();
      expect(phone.platform.back(), isTrue);
      await tester.pumpAndSettle();
      held.complete(TrustFolderResponse());
      await tester.pumpAndSettle();
      expect(fake.started, isEmpty);
      await endPhone(tester, phone);
    });

    testWidgets('a trust question of another start is left alone', (
      tester,
    ) async {
      final fake = _fake();
      final phone = await openNewChat(tester, fake);
      final daemon = phone.daemon!;
      final ask = TrustAsk('/Users/me/barn', .open, folderRuns, 'claude');
      daemon
        ..trustAsk = ask
        ..notifyListeners();
      await tester.pumpAndSettle();
      expect(find.byType(TrustDialog), findsNothing);
      expect(phone.platform.back(), isTrue);
      await tester.pumpAndSettle();
      expect(daemon.trustAsk, ask);
      expect(ask.answer.isCompleted, isFalse);
      ask.decide(start: false);
      await endPhone(tester, phone);
    });
  });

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

  group('a failure', () {
    final long = [
      for (var i = 1; i <= 60; i++) 'line $i of what the agent said',
    ].join('\n');
    FakeDaemon failing() => _fake()
      ..on(
        (input) => input is StartChatRequest
            ? throw ConnectException(Code.internal, long)
            : null,
      );

    for (final (name, size, scale, keyboard) in const [
      ('390', Size(390, 844), 1.0, 0.0),
      ('320 at 2 over the keyboard', Size(320, 568), 2.0, 0.45),
      ('its side at 2 over the keyboard', Size(844, 390), 2.0, 0.52),
    ]) {
      testWidgets('$name: a long one scrolls to its end between the bar and '
          'the top, and can be dismissed', (tester) async {
        final phone = await openNewChat(
          tester,
          failing(),
          size: size,
          scale: scale,
        );
        if (keyboard > 0) {
          await tester.ensureVisible(find.byType(TextField));
          await tester.showKeyboard(find.byType(TextField));
          await keyboardUp(tester, phone, keyboard);
          await tester.pump(Settled.wait);
        }
        await tester.tap(_startChat);
        await tester.pumpAndSettle();
        final card = tester.getRect(find.byType(ToastCard));
        expect(card.top, greaterThanOrEqualTo(0));
        expect(
          card.bottom,
          lessThanOrEqualTo(tester.getRect(find.byType(StartBar)).top),
        );
        expect(_startChat.hitTestable(), findsOne);
        final words = find.descendant(
          of: find.byType(StartFailure),
          matching: find.byType(Scrollable),
        );
        final at = tester.state<ScrollableState>(words).position;
        expect(at.viewportDimension, greaterThan(30), reason: 'a line');
        await tester.fling(words, const Offset(0, -4000), 9000);
        await tester.pumpAndSettle();
        expect(at.pixels, at.maxScrollExtent);
        final dismiss = find.byTooltip('Dismiss');
        expect(card.contains(tester.getCenter(dismiss)), isTrue);
        await tester.tap(dismiss);
        await tester.pumpAndSettle();
        expect(find.byType(StartFailure), findsNothing);
        await endPhone(tester, phone);
      });
    }

    testWidgets('it goes as the next start begins and with the screen, and '
        'takes no other toast along', (tester) async {
      final phone = await openNewChat(tester, failing());
      showFailure(
        Toasts.maybeOf(tester.element(newChatShown)),
        'the link dropped',
      );
      await tester.tap(_startChat);
      await tester.pumpAndSettle();
      expect(find.byType(StartFailure), findsOne);
      expect(find.text('the link dropped'), findsOne);
      expect(phone.platform.back(), isTrue);
      await tester.pumpAndSettle();
      expect(find.byType(StartFailure), findsNothing);
      expect(find.text('the link dropped'), findsOne);
      await endPhone(tester, phone, wait: const Duration(seconds: 9));
    });
  });

  testWidgets('back while it starts leaves the new chat unopened, unselected', (
    tester,
  ) async {
    final held = Completer<StartChatResponse>();
    final fake = _fake()
      ..on((input) => input is StartChatRequest ? held.future : null);
    final phone = await openNewChat(tester, fake);
    await tester.tap(_startChat);
    await tester.pump();
    expect(phone.platform.back(), isTrue);
    await tester.pumpAndSettle();
    held.complete(StartChatResponse(chatId: 'new'));
    await tester.pumpAndSettle();
    expect(find.byType(ChatScreen), findsNothing);
    expect(phone.daemon!.selectedId, isNull);
    await endPhone(tester, phone);
  });
}
