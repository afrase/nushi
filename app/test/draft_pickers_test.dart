import 'package:connectrpc/connect.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart' show recentModels;

import 'draft_choices_fixture.dart';
import 'draft_composer_fixture.dart';
import 'draft_pickers_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The agent, model and effort menus of a desktop draft (DraftPickers). What
// the lists hold is DraftChoices', tested in draft_choices_test.dart.

/// Shows [draft] on [b]'s daemon, its options read.
Future<Daemon> _show(
  WidgetTester tester,
  DraftBakery b,
  LocalDraft draft, {
  Size size = const Size(1200, 800),
}) async {
  final d = await b.fake.connect(tester);
  listBakers();
  final pane = DraftPane(tester, daemon: d);
  await pane.open(size);
  await pane.show(draft);
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the agents installed are listed in the daemon’s order, and '
      'each gets its own picks back', (tester) async {
    final b = DraftBakery()
      ..saved['oven'] = ['rye', 'bun']
      ..efforts['oven/bun'] = ['low', 'high'];
    final data = tempDir('dc');
    final store = LocalDrafts(data.path);
    final draft = store.create()
      ..folder.value = '/work/bread'
      ..draft.text.text = 'Proof the rye overnight'
      ..draft.files.value = [
        const AttachedFile(name: 'rye.pdf', size: 4096, path: '/b/rye.pdf'),
      ];
    final d = await _show(tester, b, draft);
    const picked = TextSelection(baseOffset: 13, extentOffset: 10);
    draft.draft.text.selection = picked;
    final field = draftEditable(tester);

    expect(pillText(tester, agentPill), 'Pick an agent');
    expect(modelPill, findsNothing);
    expect(b.read, isEmpty);
    await openPill(tester, agentPill);
    expect(menuRows(tester), [
      'Baker',
      'Apprentice',
      'Miller   Needs 2.0 or newer',
    ]);
    expect(find.byType(AgentMark), findsNWidgets(3));
    await pickRow(tester, 'Baker');
    expect(pillText(tester, agentPill), 'Baker');

    draft
      ..model.value = 'oven/bun'
      ..effort.value = 'high';
    await tester.pumpAndSettle();
    await openPill(tester, agentPill);
    expect(rowChecked(tester, 'Baker'), isTrue);
    expect(rowChecked(tester, 'Apprentice'), isFalse);
    b.read.clear();
    await pickRow(tester, 'Apprentice');
    expect((draft.agent.value, draft.model.value), ('apprentice', ''));
    expect(draft.effort.value, '');
    // No request pairs one agent with the other's model.
    expect([for (final r in b.read) (r.agent, r.model)], [('apprentice', '')]);
    store.save(draft);
    final saved = LocalDrafts(data.path).load().drafts.single;
    expect((saved.agent.value, saved.model.value), ('apprentice', ''));

    b.read.clear();
    await openPill(tester, agentPill);
    await pickRow(tester, 'Baker');
    expect((draft.model.value, draft.effort.value), ('oven/bun', 'high'));
    expect(
      [for (final r in b.read) (r.agent, r.model)],
      [('baker', 'oven/bun')],
    );
    await openPill(tester, agentPill);
    await pickRow(tester, 'Apprentice');
    expect((draft.model.value, draft.effort.value), ('', ''));

    expect(draft.draft.text.text, 'Proof the rye overnight');
    expect(draft.draft.text.selection, picked);
    expect(draft.draft.files.value.single.name, 'rye.pdf');
    expect(draftEditable(tester), same(field));
    expect(draftFocused(tester), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a suggestion shows but isn’t the draft’s until it is picked, '
      'and a pick is the draft’s alone', (tester) async {
    final b = DraftBakery()
      ..saved['oven'] = ['rye', 'bun']
      ..efforts['oven/rye'] = ['low', 'high']
      ..efforts['oven/bun'] = ['low', 'high'];
    final draft = bakersDraft();
    final d = await _show(tester, b, draft);
    expect(pillText(tester, modelPill), 'Rye  Low');
    await openPill(tester, modelPill);
    expect(rowChecked(tester, 'Rye'), isTrue);
    await closeMenu(tester);
    expect((draft.model.value, draft.effort.value), ('', ''));
    expect(draftFocused(tester), isTrue);

    final calls = b.fake.calls.length;
    await openPill(tester, modelPill);
    await pickRow(tester, 'Bun');
    expect((draft.model.value, draft.effort.value), ('oven/bun', ''));
    await openPill(tester, modelPill);
    await tester.tap(menuRow('Effort'));
    await tester.pumpAndSettle();
    await pickRow(tester, 'High');
    expect((draft.model.value, draft.effort.value), ('oven/bun', 'high'));
    expect(pillText(tester, modelPill), 'Bun  High');
    expect(
      b.fake.calls.skip(calls).where((c) => c is! PingRequest),
      everyElement(isA<GetDraftOptionsRequest>()),
    );
    expect(recentModels.value, isEmpty);
    expect(b.checked, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a fifth model is under More models until it is picked', (
    tester,
  ) async {
    final b = DraftBakery()
      ..saved['oven'] = ['rye', 'bun', 'bagel', 'pita', 'naan'];
    final draft = bakersDraft(model: 'oven/rye');
    final d = await _show(tester, b, draft);
    await openPill(tester, modelPill);
    expect(menuRow('Naan'), findsNothing);
    await tester.tap(menuRow('More models'));
    await tester.pumpAndSettle();
    await pickRow(tester, 'Naan');
    expect(draft.model.value, 'oven/naan');
    await openPill(tester, modelPill);
    expect(rowChecked(tester, 'Naan'), isTrue);
    expect(menuRow('Pita'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an effort the model doesn’t take stays until it is cleared', (
    tester,
  ) async {
    final b = DraftBakery()
      ..saved['oven'] = ['rye', 'bun']
      ..efforts['oven/rye'] = ['low', 'high'];
    final draft = bakersDraft(model: 'oven/rye', effort: 'high');
    final d = await _show(tester, b, draft);
    await openPill(tester, modelPill);
    expect(menuRow('Clear effort'), findsNothing);
    await pickRow(tester, 'Bun');
    expect(draft.effort.value, 'high');
    expect(pillText(tester, modelPill), 'Bun  High');
    await openPill(tester, modelPill);
    expect(menuRow('Effort'), findsNothing);
    await pickRow(tester, 'Clear effort');
    expect(draft.effort.value, '');
    expect(pillText(tester, modelPill), 'Bun');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with no list the agent’s default shows, and a pick from '
      'another folder stays until it is taken back', (tester) async {
    final b = DraftBakery()
      ..reads = (r) => r.folder == '/work/bread'
          ? null
          : GetDraftOptionsResponse(
              state: DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED,
            );
    final draft = bakersDraft(model: 'oven/rye');
    final d = await _show(tester, b, draft);
    expect(pillText(tester, modelPill), 'Rye  low');
    draft.folder.value = '/work/cake';
    await tester.pumpAndSettle();
    expect(draft.model.value, 'oven/rye');
    expect(pillText(tester, modelPill), 'oven/rye');
    await openPill(tester, modelPill);
    expect(find.text('Nushi will check this when you send.'), findsOne);
    expect(rowChecked(tester, 'Agent default'), isFalse);
    await pickRow(tester, 'Agent default');
    expect(draft.model.value, '');
    expect(pillText(tester, modelPill), 'Agent default');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a model has to be picked where providers list them, and one '
      'that is gone is named', (tester) async {
    final b = DraftBakery()
      ..saved['oven'] = ['rye', 'bun']
      ..remembered = 'oven/naan';
    final draft = bakersDraft();
    final d = await _show(tester, b, draft);
    expect(pillText(tester, modelPill), 'Pick a model');
    draft.model.value = 'oven/naan';
    await tester.pumpAndSettle();
    expect(pillText(tester, modelPill), 'oven/naan');
    await openPill(tester, modelPill);
    expect(find.text('oven/naan isn’t on this list.'), findsOne);
    expect(draft.model.value, 'oven/naan');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with no provider it says where to add one, and with no model '
      'that there is none yet', (tester) async {
    final b = DraftBakery()..saved.clear();
    final draft = bakersDraft();
    final d = await _show(tester, b, draft);
    expect(pillText(tester, modelPill), 'Pick a model');
    await openPill(tester, modelPill);
    expect(
      find.text('Add a provider in Settings › Model providers.'),
      findsOne,
    );
    expect(menuRows(tester), isEmpty);
    await closeMenu(tester);

    b.saved['mill'] = [];
    draft.folder.value = '/work/cake';
    await tester.pumpAndSettle();
    await openPill(tester, modelPill);
    expect(find.text('No models yet'), findsOne);
    expect(menuRows(tester), ['Refresh models   mill']);
    // No number on a row that would ask a provider.
    await tester.sendKeyEvent(LogicalKeyboardKey.digit1);
    await tester.pumpAndSettle();
    expect(b.checked, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('options that can’t be read can be read again, and an effort '
      'can still be cleared', (tester) async {
    final b = DraftBakery()
      ..reads = (_) => throw ConnectException(Code.internal, 'no disk');
    final draft = bakersDraft(effort: 'high');
    final d = await _show(tester, b, draft);
    expect(pillText(tester, modelPill), 'Agent default  high');
    await openPill(tester, modelPill);
    expect(menuRow('Clear effort'), findsOne);
    expect(find.text('Couldn’t load models.'), findsOne);
    await pickRow(tester, 'Try again');
    expect(find.text('Couldn’t load models.'), findsOne); // the toast
    expect(find.textContaining('no disk'), findsNothing);

    b.reads = null;
    await openPill(tester, modelPill);
    await pickRow(tester, 'Try again');
    expect(pillText(tester, modelPill), 'Rye  high');

    b.reads = (_) => throw ConnectException(Code.internal, 'no disk');
    draft.model.value = 'oven/rye';
    await tester.pumpAndSettle();
    await openPill(tester, modelPill);
    expect(menuRow('Rye'), findsOne);
    expect(find.text('Some models may be out of date.'), findsOne);
    await closeMenu(tester);
    await tester.pump(const Duration(seconds: 10)); // the toast goes
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);
}
