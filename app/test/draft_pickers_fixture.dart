import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/pickers.dart' show ModelMenu;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Agent;

/// Agents in an order that isn't alphabetical: one that isn't ready, and
/// one that isn't installed.
void listBakers() => agentList.value = {
  for (final a in [
    Agent(name: 'baker', title: 'Baker', path: '/bin/baker', ready: true),
    Agent(name: 'ghost', title: 'Ghost'),
    Agent(name: 'apprentice', title: 'Apprentice', builtIn: true, ready: true),
    Agent(
      name: 'miller',
      title: 'Miller',
      path: '/bin/miller',
      problem: 'Needs 2.0 or newer',
    ),
  ])
    a.name: a,
};

final Finder agentPill = find.byWidgetPredicate(
  (w) => w is MenuField && w.tooltip == 'Agent',
);

final Finder modelPill = find.descendant(
  of: find.byType(ModelMenu),
  matching: find.byType(MenuField),
);

/// What a closed [pill] says, after the letter some agents have for a mark.
String pillText(WidgetTester tester, Finder pill) {
  final text = tester
      .widgetList<Text>(find.descendant(of: pill, matching: find.byType(Text)))
      .last;
  return text.data ?? text.textSpan!.toPlainText();
}

Future<void> openPill(WidgetTester tester, Finder pill) async {
  await tester.tap(pill);
  await tester.pumpAndSettle();
}

/// Picks the row [label] of the menu that is open.
Future<void> pickRow(WidgetTester tester, String label) async {
  await tester.tap(menuRow(label));
  await tester.pumpAndSettle();
}

/// The open menu's row [label], whatever detail follows it.
Finder menuRow(String label) => find.descendant(
  of: find.byWidgetPredicate((w) => w is MenuItemButton || w is SubmenuButton),
  matching: find.textContaining(RegExp('^${RegExp.escape(label)}(   |\$)')),
);

/// The rows of the open menu that can be picked, in order.
List<String> menuRows(WidgetTester tester) => [
  for (final e
      in find
          .descendant(
            of: find.byType(MenuItemButton),
            matching: find.byWidgetPredicate(
              (w) => w is Text && w.textSpan != null,
            ),
          )
          .evaluate())
    (e.widget as Text).textSpan!.toPlainText(),
];

/// Whether the open menu's row [label] has the check.
bool rowChecked(WidgetTester tester, String label) => find
    .descendant(
      of: find.ancestor(
        of: menuRow(label),
        matching: find.byType(MenuItemButton),
      ),
      matching: find.byIcon(Icons.check),
    )
    .evaluate()
    .isNotEmpty;

Future<void> closeMenu(WidgetTester tester) async {
  await tester.tapAt(const Offset(2, 300));
  await tester.pumpAndSettle();
}
