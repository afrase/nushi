import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/draft_choices.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'draft_choices_fixture.dart';
import 'harness.dart';

// The reads and checks of DraftChoices that cross a change: another pick, agent
// or folder, a second draft, a deadline, a closed composer or a daemon that
// comes back.

void main() {
  testWidgets('only the read for the current pick counts', (tester) async {
    final b = DraftBakery()..saved['mill'] = ['oat'];
    final d = await b.fake.connect(tester);
    final draft = bakersDraft();
    final c = await openChoices(d, draft);
    final held = <String, Completer<Object?>>{};
    b.reads = (r) => (held[r.model] = Completer()).future;
    draft.model.value = 'oven/rye';
    draft.model.value = 'mill/oat';
    await tester.pump();
    expect((c.model, c.effort, c.loading), ('mill/oat', '', true));
    GetDraftOptionsResponse at(String model, String effort) =>
        b.options(GetDraftOptionsRequest(model: model))..effort.value = effort;
    held['mill/oat']!.complete(at('mill/oat', 'medium'));
    await tester.pump();
    held['oven/rye']!.complete(at('oven/rye', 'max'));
    await tester.pump();
    expect((c.model, c.effort, c.loading), ('mill/oat', 'medium', false));
    expect(b.checked, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('another pick during a check keeps its list and drops its '
      'problem', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft(model: 'oven/rye');
    final c = await openChoices(d, draft);
    final cold = TestConnectionResponse(problem: 'Cold', failure: 'busy');
    await b.refresh(tester, c);
    b.checks.last.complete(cold);
    await tester.pump();
    expect(c.problem('oven'), isNotNull);
    draft.model.value = 'oven/bun';
    expect(c.problem('oven'), isNull);

    await b.refresh(tester, c);
    draft.model.value = 'oven/rye';
    await tester.pump();
    expect(c.refreshing('oven'), isTrue);
    b.checks.last.complete(cold);
    await tester.pump();
    expect((c.refreshing('oven'), c.problem('oven')), (false, null));

    await b.refresh(tester, c);
    draft.model.value = 'oven/bun';
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect((b.read.last.model, c.selected?.id), ('oven/bun', 'bun'));
    expect(c.refreshing('oven'), isFalse);
    await closeView(tester, d);
  });

  testWidgets('a check counts only for the agent and folder it was for, also '
      'once they are back', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft();
    final c = await openChoices(d, draft);
    for (final change in [
      () => draft.folder.value = '/work/cake',
      () => draft
        ..agent.value = 'miller'
        ..agent.value = 'baker',
    ]) {
      for (final said in [
        TestConnectionResponse(problem: 'Cold'),
        TestConnectionResponse(models: 1),
      ]) {
        await b.refresh(tester, c);
        change();
        expect((c.options, c.refreshing('oven')), (null, false));
        await tester.pump();
        final reads = b.read.length;
        b.checks.last.complete(said);
        await tester.pump();
        expect((c.problem('oven'), c.refreshing('oven')), (null, false));
        expect(modelsOf(c), ['oven/rye']);
        expect(b.read, hasLength(reads));
        draft.folder.value = '/work/bread';
        await tester.pump();
      }
    }
    await closeView(tester, d);
  });

  testWidgets('refreshes of one provider at once share a check, also from '
      'two drafts', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final one = await openChoices(d, bakersDraft());
    final two = await openChoices(d, bakersDraft());
    unawaited(one.refresh('oven'));
    unawaited(one.refresh('oven'));
    unawaited(two.refresh('oven'));
    await b.refresh(tester, two, 'mill');
    expect(b.checked, ['oven', 'mill']);
    b.saved['oven'] = ['rye', 'bun'];
    b.checks.first.complete(TestConnectionResponse(models: 2));
    await tester.pump();
    for (final c in [one, two]) {
      expect(modelsOf(c), ['oven/rye', 'oven/bun']);
    }
    expect((two.refreshing('oven'), two.refreshing('mill')), (false, true));
    await b.refresh(tester, one);
    expect(b.checked, ['oven', 'mill', 'oven']);
    await tester.pump(DraftChoices.checkWait); // neither is answered
    await closeView(tester, d);
  });

  testWidgets('a check or read that never answers ends, and a late reply '
      'changes nothing', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft());
    await b.refresh(tester, c);
    await tester.pump(DraftChoices.checkWait);
    expect(c.problem('oven')?.error, isA<TimeoutException>());
    expect(c.refreshing('oven'), isFalse);

    // Another try asks again, and the first one's late reply isn't its.
    await b.refresh(tester, c);
    expect(b.checked, ['oven', 'oven']);
    b.checks.first.complete(TestConnectionResponse(models: 1));
    await tester.pump();
    expect((c.refreshing('oven'), b.read.length), (true, 1));

    final held = Completer<Object?>();
    b.reads = (_) => held.future;
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect((c.refreshing('oven'), c.loading), (true, true));
    await tester.pump(DraftChoices.readWait);
    expect((c.refreshing('oven'), c.loading), (false, false));
    expect(c.loadError, isA<TimeoutException>());
    expect(c.stale, isTrue);
    held.complete(b.options(GetDraftOptionsRequest()));
    await tester.pump();
    expect(modelsOf(c), ['oven/rye']);

    b.reads = null;
    await b.refresh(tester, c);
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect(modelsOf(c), ['oven/rye', 'oven/bun']);
    expect((c.loadError, c.problem('oven')), (null, null));
    await closeView(tester, d);
  });

  testWidgets('a reply after the composer closed is dropped', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft();
    for (final fails in [false, true]) {
      final c = DraftChoices(d, draft);
      await c.load();
      final done = c.refresh('oven');
      await tester.pump();
      c.dispose();
      if (fails) {
        b.checks.last.completeError(ConnectException(Code.internal, 'no oven'));
      } else {
        b.checks.last.complete(TestConnectionResponse(models: 1));
      }
      await done;
      final reads = b.read.length;
      draft.model.value = 'oven/$fails';
      await c.load();
      await c.refresh('oven');
      expect(b.read, hasLength(reads));
    }
    expect(b.checked, hasLength(2));
    await closeView(tester, d);
  });

  testWidgets('a daemon that just started is read again once it has looked '
      'for the agents', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    b.reads = (_) => GetDraftOptionsResponse(
      state: DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED,
    );
    final c = await openChoices(d, bakersDraft());
    expect(modelsOf(c), isEmpty);
    b.reads = null;
    for (var i = 0; i < 2; i++) {
      await listAgents(d.client);
      await tester.pump();
      expect(modelsOf(c), ['oven/rye']);
      expect(b.read, hasLength(2)); // not again with a list
    }
    expect(b.checked, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('a daemon that comes back is read anew, its providers not '
      'asked', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft());
    Future<void> back() async {
      b.fake.down = false;
      await d.ping();
      await tester.pump();
    }

    for (final models in [
      ['rye', 'bun'],
      ['rye'],
    ]) {
      b.fake.down = true;
      await d.ping();
      await c.load();
      expect(c.loadError, isA<ConnectException>());
      expect(c.stale, isTrue);
      expect(modelsOf(c), isNotEmpty);
      b.saved['oven'] = models;
      await back();
      expect(modelsOf(c), [for (final m in models) 'oven/$m']);
      expect((c.stale, c.loadError), (false, null));
    }
    // Its connections may be others: no list from before for want of one.
    b.fake.down = true;
    await d.ping();
    b.reads = (_) => throw ConnectException(Code.internal, 'no disk');
    await back();
    expect((c.options, c.model, c.stale), (null, '', false));
    expect(c.loadError, isA<ConnectException>());
    expect(b.checked, isEmpty);
    await closeView(tester, d);
  });

  testWidgets('a check from before the daemon came back is not shared after, '
      'and its timeout changes nothing', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final one = await openChoices(d, bakersDraft());
    await b.refresh(tester, one);
    const left = Duration(seconds: 1);
    await tester.pump(DraftChoices.checkWait - left);
    b.fake.down = true;
    await d.ping();
    b.fake.down = false;
    await d.ping();
    await tester.pump();

    final two = await openChoices(d, bakersDraft());
    await b.refresh(tester, one);
    await b.refresh(tester, two);
    expect(b.checked, ['oven', 'oven']);
    await tester.pump(left);
    for (final c in [one, two]) {
      expect((c.refreshing('oven'), c.problem('oven')), (true, null));
    }
    // Nor does its end take the new one from the drafts that share it.
    final three = await openChoices(d, bakersDraft());
    await b.refresh(tester, three);
    expect(b.checked, ['oven', 'oven']);
    await b.lists(tester, 'oven', ['rye', 'bun']);
    for (final c in [one, two, three]) {
      expect(modelsOf(c), ['oven/rye', 'oven/bun']);
      expect((c.refreshing('oven'), c.problem('oven')), (false, null));
    }
    await closeView(tester, d);
  });

  testWidgets('nor is it shared with a draft opened after, when none was open '
      'as the daemon came back', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final closed = DraftChoices(d, bakersDraft());
    await closed.load();
    await b.refresh(tester, closed);
    closed.dispose();
    b.fake.down = true;
    await d.ping();
    b.fake.down = false;
    await d.ping();
    await tester.pump();

    final c = await openChoices(d, bakersDraft());
    await b.refresh(tester, c);
    expect(b.checked, ['oven', 'oven']);
    b.checks.first.completeError(ConnectException(Code.unavailable, 'gone'));
    await tester.pump();
    expect((c.refreshing('oven'), c.problem('oven')), (true, null));
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect(modelsOf(c), ['oven/rye', 'oven/bun']);
    await closeView(tester, d);
  });
}
