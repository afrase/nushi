import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/account_rows.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

/// A site's row while the site is asked who its token is ([asking]), and
/// once it said the token was refused.
Widget _row(Tokens tokens, {required bool asking}) => themed(
  Builder(
    builder: (context) {
      final t = NushiTheme.of(context).t;
      return SizedBox(
        width: 460,
        child: AccountRow(
          icon: Icons.task_alt,
          title: 'lantern.example.net',
          lines: [
            ('rowan@example.com', t.textSecondary),
            if (asking)
              ('Checking…', t.textMuted)
            else
              ('The token was refused', t.crashed),
          ],
          busyLine: asking ? 1 : null,
          state: asking ? null : ('Not connected', NoteTone.crashed),
          onAllow: () {},
        ),
      );
    },
  ),
  tokens: tokens,
);

void main() {
  setUpAll(loadFonts);

  testWidgets('the line still being asked has a spinner, gone with its '
      'answer, and the row keeps its height', (tester) async {
    await tester.pumpWidget(_row(Tokens.dark, asking: true));
    expect(find.byType(Spinner), findsOneWidget);
    expect(
      tester.getCenter(find.byType(Spinner)).dy,
      moreOrLessEquals(tester.getCenter(find.text('Checking…')).dy, epsilon: 1),
    );
    final height = tester.getSize(find.byType(AccountRow)).height;
    await tester.pumpWidget(_row(Tokens.dark, asking: false));
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getSize(find.byType(AccountRow)).height, height);
  });

  for (final tokens in [Tokens.dark, Tokens.light]) {
    final name = tokens.brightness.name;
    testWidgets("golden, a site's row being checked, $name", (tester) async {
      viewport(tester, const Size(460, 70), ratio: 2);
      await tester.pumpWidget(_row(tokens, asking: true));
      await expectLater(
        find.byType(AccountRow),
        matchesGoldenFile('goldens/account_row_busy_$name.png'),
      );
    });
  }
}
