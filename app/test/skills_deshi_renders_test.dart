import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'skills_deshi_fixtures.dart';

// Settings › Skills with Deshi's skills in every state, on Deshi's page and
// on Codex's and Claude's, at full size to look at (`make renders
// TEST=test/skills_deshi_renders_test.dart`); its tests are
// skills_deshi_test.dart.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final b in Brightness.values) {
    // As high as the whole page.
    for (final (width, height) in [(1700.0, 1300.0), (720.0, 1700.0)]) {
      final at = '${width.toInt()}_${b.name}';
      for (final agent in ['deshi', 'codex', 'claude']) {
        renderTest('$agent, $at', (tester) async {
          final (_, d) = await bakeryPage(
            tester,
            agent,
            size: Size(width, height),
            brightness: b,
          );
          await render(tester, find.byType(NushiApp), 'skills_${agent}_$at');
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  }
}
