import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_tabs.dart';
import 'package:nushi/agents/skills/skills_rows.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'skills_deshi_fixtures.dart';

// Deshi's page of Settings › Skills, and the same shared skills on others'
// pages; to look at in skills_deshi_renders_test.dart.

/// Your proof on another agent's page, as [hidden] is on Deshi's.
const _hiddenNote =
    'Deshi: not used here, ~/bakery-site/.agents/skills/proof comes first';

/// The [at]th row of a skill called [name]: the nearest one around its name
/// with the ⋯ in it.
Finder _row(String name, {int at = 0}) {
  final rows = find.ancestor(
    of: find.text(name).at(at),
    matching: find.byType(Row),
  );
  for (var i = 0; i < rows.evaluate().length; i++) {
    final more = find.descendant(
      of: rows.at(i),
      matching: find.byTooltip('More'),
    );
    if (more.evaluate().isNotEmpty) return rows.at(i);
  }
  throw StateError('no row of $name');
}

Finder _in(Finder row, Finder what) => find.descendant(of: row, matching: what);

/// Every line of [row], from its name to who loads it, without its cost and
/// its switch.
List<String> _lines(WidgetTester tester, Finder row) => [
  for (final t in tester.widgetList<Text>(
    _in(_in(row, find.byType(Expanded)).first, find.byType(Text)),
  ))
    ...?t.data?.split('\n'),
];

double _opacity(WidgetTester tester, Finder row) =>
    tester.widget<Opacity>(_in(row, find.byType(Opacity)).first).opacity;

SkillSwitch _switch(WidgetTester tester, Finder row) =>
    tester.widget(_in(row, find.byType(SkillSwitch)));

String _tooltip(WidgetTester tester, Finder row) => tester
    .widget<Tooltip>(
      _in(_in(row, find.byType(SkillSwitch)), find.byType(Tooltip)).first,
    )
    .message!;

void main() {
  setUpAll(loadFonts);

  testWidgets('each of Deshi’s skills says how Deshi has it, and is dimmed '
      'when Deshi doesn’t use it', (tester) async {
    final (_, d) = await bakeryPage(tester, 'deshi');
    for (final (name, at, lines, dimmed) in [
      ('tidy', 0, <String>[], false),
      ('label', 0, <String>[], false),
      ('oven', 0, [noEnd], true),
      ('glaze', 0, [noEnd], true),
      ('icing', 0, [noEnd, 'Codex'], true),
      ('proof', 0, ['Codex, Deshi'], false),
      ('publish', 0, ['Codex, Deshi'], false),
      ('scale', 0, ['Codex, Deshi', 'Off for Codex'], false),
      ('crumb', 0, ['Codex, Deshi', 'Off for Deshi'], true),
      ('pantry', 0, [nameOnly, 'Codex, Deshi'], false),
      ('proof', 1, [hidden, 'Codex'], true),
    ]) {
      final row = _row(name, at: at);
      final said = _lines(tester, row);
      expect(said.first, name);
      expect(said.sublist(said.length - lines.length), lines, reason: name);
      expect(_opacity(tester, row), dimmed ? 0.5 : 1, reason: name);
    }
    expect(_in(_row('publish'), find.text('Only by /name')), findsOne);
    expect(_in(_row('scale'), find.text('Not by /name')), findsOne);
    expect(find.text('Only by /name'), findsOne);
    expect(find.text('Not by /name'), findsOne);
    expect(find.text('No agent loads it here'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('why Deshi can’t use a skill is not dimmed with its name', (
    tester,
  ) async {
    final (_, d) = await bakeryPage(tester, 'deshi');
    expect(find.text(noEnd), findsNWidgets(3));
    expect(
      find.ancestor(of: find.text(noEnd), matching: find.byType(Opacity)),
      findsNothing,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a skill that can’t be used has its switch off and disabled, '
      'with the same words, in the place of the others', (tester) async {
    final (fake, d) = await bakeryPage(tester, 'deshi');
    for (final (name, at, why) in [
      ('oven', 0, noEnd),
      ('glaze', 0, noEnd),
      ('proof', 1, hidden),
    ]) {
      final row = _row(name, at: at);
      expect(_switch(tester, row).on, isFalse, reason: name);
      expect(_tooltip(tester, row), why);
      await tester.tap(_in(row, find.byType(Toggle)), warnIfMissed: false);
      await tester.pumpAndSettle();
    }
    expect(fake.calls.whereType<SetSkillOnRequest>(), isEmpty);
    final places = {
      for (final e in find.byType(Toggle).evaluate())
        tester.getTopRight(find.byWidget(e.widget)).dx,
    };
    expect(places, hasLength(1));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('in a narrow window, where a skill is goes below its name and '
      'its state', (tester) async {
    final (_, d) = await bakeryPage(
      tester,
      'deshi',
      size: const Size(720, 1700),
    );
    Offset at(String text) =>
        tester.getTopLeft(_in(_row('publish'), find.text(text)));
    expect(at('Only by /name').dx, greaterThan(at('publish').dx));
    expect(at('~/.agents/skills').dx, at('publish').dx);
    expect(at('~/.agents/skills').dy, greaterThan(at('Only by /name').dy));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a switch says when a chat takes the change: Deshi’s with its '
      'next message, others’ as they restart', (tester) async {
    final (fake, d) = await bakeryPage(tester, 'deshi');
    expect(
      _tooltip(tester, _row('proof')),
      'On for Deshi. A chat picks up a change with its next message.',
    );
    expect(
      _tooltip(tester, _row('label')),
      'On by name, everywhere. A chat picks up a change with its next message.',
    );
    await tester.tap(_in(_row('crumb'), find.byType(Toggle)));
    await tester.pumpAndSettle();
    final set = fake.calls.whereType<SetSkillOnRequest>().single;
    expect(
      (set.agent, set.source, set.name, set.on),
      ('deshi', 'shared', 'crumb', true),
    );
    await tester.tap(
      find.descendant(of: find.byType(AgentTabs), matching: find.text('Codex')),
    );
    await tester.pumpAndSettle();
    expect(
      _tooltip(tester, _row('proof')),
      'On for Codex. Chats pick up a change when they restart.',
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('on another agent’s page, Deshi isn’t among those that load a '
      'skill it can’t use, and a note says why', (tester) async {
    final (_, d) = await bakeryPage(tester, 'codex');
    expect(find.text('glaze'), findsNothing); // nobody can use it
    for (final (name, at, lines) in [
      (
        'icing',
        0,
        ['Codex', 'Deshi: not used, its front matter has no closing ---'],
      ),
      ('proof', 0, ['Codex, Deshi']),
      ('publish', 0, ['Codex, Deshi']),
      ('scale', 0, ['Codex, Deshi', 'Off for Codex']),
      ('crumb', 0, ['Codex, Deshi', 'Off for Deshi']),
      ('pantry', 0, ['Codex, Deshi']),
      ('proof', 1, ['Codex', _hiddenNote]),
    ]) {
      final row = _row(name, at: at);
      // Its name and its description, then these alone.
      expect(
        _lines(tester, row).where((l) => l != '~/.agents/skills').skip(2),
        lines,
        reason: name,
      );
      expect(_opacity(tester, row), name == 'scale' ? 0.5 : 1, reason: name);
    }
    // Deshi's states are not Codex's.
    expect(find.textContaining('by /name'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Delete… names those that lose a skill, not Deshi when it '
      'can’t use it', (tester) async {
    final (_, d) = await bakeryPage(tester, 'deshi');
    for (final (name, words) in [
      ('proof', 'Codex and Deshi lose it.'),
      ('icing', 'Codex loses it.'),
      ('glaze', 'No agent loads it here.'),
    ]) {
      final more = _in(_row(name), find.byTooltip('More'));
      await tester.ensureVisible(more);
      await tester.pumpAndSettle();
      await tester.tap(more);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Delete…'));
      await tester.pumpAndSettle();
      expect(find.text('Delete $name?'), findsOne);
      expect(find.textContaining(words), findsOne);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
    }
    await closeView(tester, d);
  }, variant: onMac);
}
