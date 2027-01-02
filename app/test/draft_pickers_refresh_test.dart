import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart' show Size;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart' show Waits;
import 'package:nushi/settings/settings.dart' show recentModels;

import 'draft_choices_fixture.dart';
import 'draft_composer_fixture.dart';
import 'draft_pickers_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// Refresh models in a desktop draft's model menu (DraftPickers): the only row
// that asks a provider.

Future<(DraftPane, Daemon)> _show(
  WidgetTester tester,
  DraftBakery b,
  LocalDraft draft,
) async {
  final d = await b.fake.connect(tester);
  listBakers();
  final pane = DraftPane(tester, daemon: d);
  await pane.open(const Size(1200, 800));
  await pane.show(draft);
  await tester.pumpAndSettle();
  return (pane, d);
}

const _failed = 'Couldn’t refresh models from oven.';

void main() {
  setUpAll(loadFonts);

  testWidgets('the only provider is named beside the action, and only the '
      'action asks it', (tester) async {
    final b = DraftBakery()..saved.remove('mill');
    final draft = bakersDraft(model: 'oven/rye');
    final (_, d) = await _show(tester, b, draft);
    await openPill(tester, modelPill);
    expect(menuRows(tester), contains('Refresh models   oven'));
    expect(b.checked, isEmpty);
    await pickRow(tester, 'Refresh models');
    expect(b.checked, ['oven']);
    await tester.pump(Waits.slow);
    await tester.pumpAndSettle();
    const running = 'Refreshing models from oven…';
    expect(find.text(running), findsOne); // the toast
    await openPill(tester, modelPill);
    expect(menuRows(tester), contains(running));
    expect(menuRow('Refresh models'), findsNothing);
    await closeMenu(tester);

    await b.lists(tester, 'oven', ['rye', 'bun']);
    await tester.pumpAndSettle();
    expect(find.text(running), findsNothing);
    await openPill(tester, modelPill);
    expect(menuRow('Bun'), findsOne);
    expect(draft.model.value, 'oven/rye');
    expect(b.checked, ['oven']);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('several providers are in a submenu, with those that have no '
      'model', (tester) async {
    final b = DraftBakery();
    final draft = bakersDraft();
    final (_, d) = await _show(tester, b, draft);
    await openPill(tester, modelPill);
    await tester.tap(menuRow('Refresh models'));
    await tester.pumpAndSettle();
    expect(
      menuRows(tester),
      containsAllInOrder(['oven', 'mill   No models yet']),
    );
    expect(b.checked, isEmpty);
    await pickRow(tester, 'mill');
    expect(b.checked, ['mill']);
    await b.lists(tester, 'mill', ['oat']);
    await tester.pumpAndSettle();
    await openPill(tester, modelPill);
    await tester.tap(find.text('Oat')); // in the browser of both providers
    await tester.pumpAndSettle();
    expect(draft.model.value, 'mill/oat');
    expect(pillText(tester, modelPill), 'Oat, mill  low');
    expect(recentModels.value, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a refresh that fails says so in a toast and in the menu, in '
      'Nushi’s words', (tester) async {
    final b = DraftBakery()..saved.remove('mill');
    final (_, d) = await _show(tester, b, bakersDraft(model: 'oven/rye'));
    await openPill(tester, modelPill);
    await pickRow(tester, 'Refresh models');
    b.checks.last.complete(TestConnectionResponse(problem: 'flour fire'));
    await tester.pumpAndSettle();
    expect(find.text(_failed), findsOne);
    await openPill(tester, modelPill);
    expect(find.text(_failed), findsNWidgets(2));
    expect(find.textContaining('flour fire'), findsNothing);
    expect(menuRow('Rye'), findsOne);
    await closeMenu(tester);
    await tester.pump(const Duration(seconds: 10)); // the toast goes
    await tester.pumpAndSettle();
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a refresh that fails after the draft was left says nothing', (
    tester,
  ) async {
    final b = DraftBakery()..saved.remove('mill');
    final (pane, d) = await _show(tester, b, bakersDraft(model: 'oven/rye'));
    await openPill(tester, modelPill);
    await pickRow(tester, 'Refresh models');
    await pane.leave();
    b.checks.last.complete(TestConnectionResponse(problem: 'flour fire'));
    await tester.pumpAndSettle();
    expect(find.text(_failed), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);
}
