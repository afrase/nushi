import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'draft_choices_fixture.dart';
import 'harness.dart';

// What a desktop draft can start on (DraftChoices): the saved list at once, a
// provider asked only by a refresh, and no answer that takes a good list or the
// draft's own picks away. Late answers are in draft_choices_late_test.dart.

void main() {
  testWidgets('the saved list shows with no provider asked, and a refresh of '
      'one without models brings its first', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft(model: 'mill/oat'));
    expect(modelsOf(c), ['oven/rye']);
    expect(c.options!.providers, ['oven', 'mill']);
    expect((c.model, c.selected), ('mill/oat', null));
    expect(b.checked, isEmpty);

    final done = c.refresh('mill');
    await tester.pump();
    expect((c.refreshing('mill'), c.refreshing('oven')), (true, false));
    expect(modelsOf(c), ['oven/rye']);
    await b.lists(tester, 'mill', ['oat']);
    await done;
    expect(b.checked, ['mill']);
    expect(b.read.last.model, 'mill/oat');
    expect(modelsOf(c), ['oven/rye', 'mill/oat']);
    expect(c.selected?.id, 'oat');
    expect(c.refreshing('mill'), isFalse);
    expect((c.problem('mill'), c.stale), (null, false));
    await closeView(tester, d);
  });

  testWidgets('a check that gives no list leaves everything as it was, and '
      'can be tried again', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft(model: 'oven/rye', effort: 'high');
    final c = await openChoices(d, draft);
    final reads = b.read.length;
    for (final said in [
      // The count is of the models it kept.
      TestConnectionResponse(models: 1, problem: 'No', failure: 'key_refused'),
      TestConnectionResponse(models: 1, failure: 'busy'),
      TestConnectionResponse(models: 1, noList: true),
      TestConnectionResponse(),
    ]) {
      await b.refresh(tester, c);
      expect(c.problem('oven'), isNull);
      b.checks.last.complete(said);
      await tester.pump();
      expect(c.problem('oven')?.said, said);
      expect(c.refreshing('oven'), isFalse);
    }
    await b.refresh(tester, c);
    b.checks.last.completeError(ConnectException(Code.internal, 'no oven'));
    await tester.pump();
    expect(
      c.problem('oven')?.error,
      isA<ConnectException>().having((e) => e.message, 'message', 'no oven'),
    );
    expect(b.read, hasLength(reads));
    expect(modelsOf(c), ['oven/rye']);
    expect((c.model, c.effort), ('oven/rye', 'high'));

    await b.refresh(tester, c);
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect(c.problem('oven'), isNull);
    expect(modelsOf(c), ['oven/rye', 'oven/bun']);
    expect((c.model, c.effort), ('oven/rye', 'high'));
    expect(b.checked, hasLength(6));
    await closeView(tester, d);
  });

  testWidgets('a read that fails or is empty keeps the last good list', (
    tester,
  ) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft());
    b.reads = (_) => throw ConnectException(Code.internal, 'no disk');
    await b.refresh(tester, c);
    await b.lists(tester, 'oven', ['rye', 'bun']);
    expect(modelsOf(c), ['oven/rye']);
    expect(c.stale, isTrue);
    expect(c.loadError, isA<ConnectException>());
    expect((c.refreshing('oven'), c.problem('oven')), (false, null));

    for (final state in [
      DraftOptionsState.DRAFT_OPTIONS_STATE_KNOWN,
      DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED,
    ]) {
      b.reads = (_) => GetDraftOptionsResponse(state: state);
      await c.load();
      expect(modelsOf(c), ['oven/rye']);
      expect((c.model, c.stale, c.loadError), ('oven/rye', true, null));
    }
    b.reads = null;
    await c.load();
    expect(modelsOf(c), ['oven/rye', 'oven/bun']);
    expect(c.stale, isFalse);
    await closeView(tester, d);
  });

  testWidgets('a provider in place of another can be refreshed, the one that '
      'is gone not', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft(model: 'oven/rye'));
    b.saved.clear();
    await c.load();
    expect(c.options!.providers, isEmpty);
    expect(modelsOf(c), isEmpty);
    expect((c.stale, c.model, c.selected), (false, 'oven/rye', null));
    b.saved['kiln'] = [];
    await c.load();
    expect(c.options!.providers, ['kiln']);
    expect(modelsOf(c), isEmpty);
    await c.refresh('oven');
    expect(b.checked, isEmpty);
    await b.refresh(tester, c, 'kiln');
    await b.lists(tester, 'kiln', ['brick']);
    expect(modelsOf(c), ['kiln/brick']);
    await closeView(tester, d);
  });

  testWidgets('a part of the list keeps the models of the providers there '
      'still are', (tester) async {
    final b = DraftBakery()
      ..saved['mill'] = ['oat']
      ..saved['cellar'] = ['malt'];
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft(model: 'oven/rye'));
    // The cellar is deleted, and the oven's models can't be read.
    b.saved.remove('cellar');
    b.saved['mill'] = ['bran'];
    b.reads = (r) => b.options(r)
      ..models.removeWhere((m) => m.provider == 'oven')
      ..partial = true;
    for (var i = 0; i < 2; i++) {
      await c.load();
      expect(c.options!.providers, ['oven', 'mill']);
      expect(modelsOf(c), ['oven/rye', 'mill/bran']);
      expect((c.stale, c.selected?.id), (true, 'rye'));
    }
    await c.refresh('cellar');
    expect(b.checked, isEmpty);
    b
      ..reads = null
      ..saved['oven'] = ['bun'];
    await c.load();
    expect(modelsOf(c), ['oven/bun', 'mill/bran']);
    expect(c.stale, isFalse);
    await closeView(tester, d);
  });

  testWidgets('a part of a list that names no provider replaces no whole one', (
    tester,
  ) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final c = await openChoices(d, bakersDraft());
    Future<void> reads(List<String> models, {bool partial = false}) async {
      b.reads = (_) => GetDraftOptionsResponse(
        state: DraftOptionsState.DRAFT_OPTIONS_STATE_KNOWN,
        models: [for (final m in models) DraftModel(value: m)],
        partial: partial,
      );
      await c.load();
    }

    await reads(['rye', 'bun']);
    await reads(['oat'], partial: true);
    expect(modelsOf(c), ['rye', 'bun']);
    expect(c.stale, isTrue);
    await reads(['oat', 'bun']);
    expect(modelsOf(c), ['oat', 'bun']);
    expect(c.stale, isFalse);
    await closeView(tester, d);
  });

  testWidgets('a model that is gone stays picked, with its effort', (
    tester,
  ) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft(model: 'oven/rye', effort: 'high');
    final c = await openChoices(d, draft);
    await b.refresh(tester, c);
    await b.lists(tester, 'oven', ['bun']);
    expect(modelsOf(c), ['oven/bun']);
    expect((c.model, c.effort, c.selected), ('oven/rye', 'high', null));
    expect((draft.model.value, draft.effort.value), ('oven/rye', 'high'));
    await closeView(tester, d);
  });

  testWidgets('a suggestion stays out of the draft, and none stands in for a '
      'model that is gone', (tester) async {
    final b = DraftBakery();
    final d = await b.fake.connect(tester);
    final draft = bakersDraft();
    final c = await openChoices(d, draft);
    expect((c.model, c.effort), ('oven/rye', 'low')); // remembered
    for (final (models, shown, effort) in [
      (['rye', 'bun'], 'oven/rye', 'low'),
      (['bun'], '', ''), // the only one, in place of the remembered one
      (['bun', 'rye'], 'oven/rye', 'low'),
    ]) {
      await b.refresh(tester, c);
      await b.lists(tester, 'oven', models);
      expect((c.model, c.effort), (shown, effort));
      expect((draft.model.value, draft.effort.value), ('', ''));
    }
    expect(b.read.every((r) => r.model.isEmpty), isTrue);

    // Nor does a pick the user took back, until the daemon has answered.
    draft.model.value = 'oven/bun';
    await tester.pump();
    draft.model.value = '';
    expect(c.model, isEmpty);
    await tester.pump();
    expect(c.model, 'oven/rye');
    await closeView(tester, d);
  });

  testWidgets('a remote or older daemon, an agent that lists nothing and an '
      'unlisted provider are not asked', (tester) async {
    final older = DraftBakery()..fake.api = draftOptionsApi - 1;
    final d = await older.fake.connect(tester);
    final c = await openChoices(d, bakersDraft());
    await c.refresh('oven');
    expect((c.supported, c.options, c.loadError), (false, null, null));
    expect([...older.read, ...older.checked], isEmpty);
    await closeView(tester, d);

    final far = DraftBakery();
    final phone = Daemon(transport: far.fake, remote: true);
    addTearDown(phone.dispose);
    await phone.ping();
    final r = await openChoices(phone, bakersDraft());
    await r.refresh('oven');
    expect((r.supported, r.options), (false, null));
    expect([...far.read, ...far.checked], isEmpty);

    final b = DraftBakery();
    final d2 = await b.fake.connect(tester);
    final known = await openChoices(d2, bakersDraft());
    await known.refresh('cellar');
    b.reads = (_) => GetDraftOptionsResponse(
      state: DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED,
    );
    final none = await openChoices(d2, bakersDraft());
    await none.refresh('oven');
    expect((none.supported, none.model), (true, ''));
    expect(b.checked, isEmpty);
    await closeView(tester, d2);
  });
}
