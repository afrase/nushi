import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

/// A pill checking beside one that has said, as an MCP server's row
/// shows them.
Widget _pills(Tokens tokens, {required bool busy}) => themed(
  Padding(
    padding: const EdgeInsets.all(8),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      spacing: 8,
      children: [
        NotePill(
          busy ? 'Checking…' : 'Connected',
          key: const ValueKey('pill'),
          tone: busy ? NoteTone.quiet : NoteTone.done,
          busy: busy,
        ),
        const NotePill('Off'),
      ],
    ),
  ),
  tokens: tokens,
);

void main() {
  setUpAll(loadFonts);

  testWidgets('a busy pill has a spinner before its words, gone once its '
      'state has come, at the same height', (tester) async {
    await tester.pumpWidget(_pills(Tokens.dark, busy: true));
    final pill = find.byKey(const ValueKey('pill'));
    expect(
      find.descendant(of: pill, matching: find.byType(Spinner)),
      findsOneWidget,
    );
    expect(find.byType(Spinner), findsOneWidget, reason: 'Off has none');
    final height = tester.getSize(pill).height;
    await tester.pumpWidget(_pills(Tokens.dark, busy: false));
    expect(find.byType(Spinner), findsNothing);
    expect(tester.getSize(pill).height, height);
  });

  for (final tokens in [Tokens.dark, Tokens.light]) {
    final name = tokens.brightness.name;
    testWidgets('golden, a checking pill beside an off one, $name', (
      tester,
    ) async {
      viewport(tester, const Size(240, 40), ratio: 2);
      await tester.pumpWidget(_pills(tokens, busy: true));
      await expectLater(
        find.byType(Padding).first,
        matchesGoldenFile('goldens/note_pill_busy_$name.png'),
      );
    });
  }
}
