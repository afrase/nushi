// Light and dark renders of a desktop draft's agent, model and effort menus.
// Run `make renders TEST=test/draft_pickers_render_test.dart`.

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft_composer.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

import 'draft_choices_fixture.dart';
import 'draft_pickers_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

const _sizes = {'wide': Size(1100, 760), 'narrow': Size(300, 700)};

void main() {
  setUpAll(loadFonts);

  for (final b in renderThemes) {
    for (final MapEntry(key: width, value: size) in _sizes.entries) {
      Future<void> check(
        WidgetTester tester,
        DraftBakery bakery,
        LocalDraft draft,
        String name, {
        Finder? open,
        String submenu = '',
      }) async {
        viewport(tester, size, ratio: 2);
        final d = await bakery.fake.connect(tester);
        listBakers();
        await tester.pumpWidget(
          themed(
            DraftComposer(draft, daemon: d),
            tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
            banner: false,
          ),
        );
        await tester.pumpAndSettle();
        if (open != null) await openPill(tester, open);
        if (submenu.isNotEmpty) {
          await tester.tap(menuRow(submenu));
          await tester.pumpAndSettle();
        }
        expect(tester.takeException(), isNull);
        expectTextInside(tester, size.width);
        await checkView(
          tester,
          find.byType(MaterialApp),
          'draft_pickers_${name}_${width}_${b.name}',
        );
        await closeView(tester, d);
      }

      DraftBakery one() => DraftBakery()
        ..saved.remove('mill')
        ..saved['oven'] = ['rye', 'bun', 'bagel', 'pita', 'naan']
        ..efforts['oven/rye'] = ['low', 'medium', 'high'];
      DraftBakery two() => one()
        ..saved['mill'] = ['oat', 'spelt']
        ..saved['cellar'] = [];

      testWidgets('the pills, $width, ${b.name}', (tester) async {
        await check(
          tester,
          one(),
          bakersDraft(model: 'oven/rye', effort: 'high'),
          'closed',
        );
      }, variant: onMac);

      testWidgets('no agent yet, $width, ${b.name}', (tester) async {
        final draft = bakersDraft()..agent.value = '';
        await check(tester, one(), draft, 'no_agent', open: agentPill);
      }, variant: onMac);

      testWidgets('one provider, $width, ${b.name}', (tester) async {
        await check(
          tester,
          one(),
          bakersDraft(model: 'oven/rye', effort: 'high'),
          'one',
          open: modelPill,
        );
      }, variant: onMac);

      testWidgets('several providers, $width, ${b.name}', (tester) async {
        await check(
          tester,
          two(),
          bakersDraft(model: 'oven/rye', effort: 'high'),
          'several',
          open: modelPill,
          submenu: 'Refresh models',
        );
      }, variant: onMac);

      testWidgets('a missing model and its effort, $width, ${b.name}', (
        tester,
      ) async {
        await check(
          tester,
          one(),
          bakersDraft(model: 'oven/sourdough-overnight', effort: 'high'),
          'missing',
          open: modelPill,
        );
      }, variant: onMac);

      testWidgets('no list, $width, ${b.name}', (tester) async {
        final bakery = one()
          ..reads = (_) => GetDraftOptionsResponse(
            state: DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED,
          );
        await check(tester, bakery, bakersDraft(), 'unknown', open: modelPill);
      }, variant: onMac);

      testWidgets('options that can’t be read, $width, ${b.name}', (
        tester,
      ) async {
        final bakery = one()..reads = (_) => throw StateError('no disk');
        await check(tester, bakery, bakersDraft(), 'failed', open: modelPill);
      }, variant: onMac);

      testWidgets('no provider, $width, ${b.name}', (tester) async {
        final bakery = one()..saved.clear();
        await check(tester, bakery, bakersDraft(), 'setup', open: modelPill);
      }, variant: onMac);
    }
  }
}
