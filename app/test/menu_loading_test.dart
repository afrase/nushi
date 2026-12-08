import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

const _shot = ValueKey<String>('shot');

/// A menu field whose menu holds [entries], opened.
Future<void> _open(
  WidgetTester tester,
  List<MenuEntry> entries, {
  Tokens tokens = Tokens.dark,
}) async {
  await tester.pumpWidget(
    RepaintBoundary(
      // A new key for new rows: a new app, its menu closed.
      key: ValueKey((_shot, entries.first.label)),
      child: themed(
        banner: false,
        Align(
          alignment: Alignment.topLeft,
          child: Padding(
            padding: const EdgeInsets.all(8),
            child: MenuField(entries: entries, label: const Text('Status')),
          ),
        ),
        tokens: tokens,
      ),
    ),
  );
  await tester.tap(find.text('Status'));
  await tester.pumpAndSettle();
}

/// The menu row holding [label].
Finder _row(String label) => find
    .ancestor(of: find.text(label), matching: find.byType(Row))
    .last;

void main() {
  setUpAll(loadFonts);

  testWidgets("a menu's loading row has a spinner in its icon's place, at "
      'the height of the row that takes its place', (tester) async {
    await _open(tester, [loadingEntry('Loading…')]);
    expect(
      find.descendant(of: _row('Loading…'), matching: find.byType(Spinner)),
      findsOneWidget,
    );
    final height = tester.getSize(_row('Loading…')).height;
    await _open(tester, [
      const MenuEntry('In progress', icon: Icons.circle_outlined),
    ]);
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getSize(_row('In progress')).height, height);
  });

  for (final tokens in [Tokens.dark, Tokens.light]) {
    final name = tokens.brightness.name;
    testWidgets('golden, a menu waiting for its rows, $name', (tester) async {
      viewport(tester, const Size(220, 110), ratio: 2);
      await _open(tester, [loadingEntry('Loading…')], tokens: tokens);
      await expectLater(
        find.byKey(const ValueKey((_shot, 'Loading…'))),
        matchesGoldenFile('goldens/menu_loading_$name.png'),
      );
    });
  }
}
