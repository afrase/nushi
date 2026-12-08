import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

Widget _groups(Tokens tokens) => themed(
  const SizedBox(
    width: 420,
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        SettingsGroup(
          title: 'Plugins',
          about: 'From installed plugins.',
          empty: 'Checking…',
          busy: true,
          children: [],
        ),
        SettingsGroup(
          title: 'Local',
          about: 'Yours, in this project only.',
          empty: 'None',
          children: [],
        ),
      ],
    ),
  ),
  tokens: tokens,
);

void main() {
  setUpAll(loadFonts);

  testWidgets('a group whose rows are on their way has a spinner before '
      'its words, in a row as tall as one that says None', (tester) async {
    await tester.pumpWidget(_groups(Tokens.dark));
    final busy = find.ancestor(
      of: find.text('Checking…'),
      matching: find.byType(BusyWords),
    );
    expect(
      find.descendant(of: busy, matching: find.byType(Spinner)),
      findsOneWidget,
    );
    expect(find.byType(Spinner), findsOneWidget, reason: 'None has none');
    expect(
      tester.getSize(busy).height,
      tester.getSize(find.text('None')).height,
      reason: 'the words swap without the box changing height',
    );
    expect(
      tester.getCenter(find.byType(Spinner)).dy,
      moreOrLessEquals(tester.getCenter(find.text('Checking…')).dy, epsilon: 1),
    );
  });

  for (final (name, tokens) in [
    ('dark', Tokens.dark),
    ('light', Tokens.light),
  ]) {
    testWidgets('golden, a checking group over an empty one, $name', (
      tester,
    ) async {
      viewport(tester, const Size(420, 240), ratio: 2);
      await tester.pumpWidget(_groups(tokens));
      await expectLater(
        find.byType(Column).first,
        matchesGoldenFile('goldens/settings_group_busy_$name.png'),
      );
    });
  }
}
