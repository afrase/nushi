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

String _tooltip(WidgetTester tester, Finder row) => tester
    .widget<Tooltip>(
      _in(_in(row, find.byType(SkillSwitch)), find.byType(Tooltip)).first,
    )
    .message!;

void main() {
  setUpAll(loadFonts);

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
}
