import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

void main() {
  setUpAll(loadFonts);

  for (final width in [720.0, 1100.0]) {
    testWidgets('review bot fields leave room for their hints at $width', (
      tester,
    ) async {
      settingsMoved.value = true;
      final fake = settingsFake();
      fake.settingsValues['github.reviewBots.showFindings'] = 'true';
      final d = await pumpSettingsApp(
        tester,
        fake,
        SettingsSection.github,
        size: Size(width, 900),
      );
      for (final title in ['Bot logins', 'Heading that starts the findings']) {
        final label = find.text(title);
        final row = find.ancestor(
          of: label,
          matching: find.byType(SettingsRow),
        );
        final hint = tester.widget<SettingsRow>(row).description!;
        final words = tester.getRect(find.text(hint));
        final field = tester.getRect(
          find.descendant(of: row, matching: find.byType(TextField)),
        );
        expect(words.height, lessThan(20), reason: hint);
        if (width == 720) {
          expect(field.top, greaterThan(words.bottom));
        } else {
          expect(field.left, greaterThan(words.right));
        }
      }
      expectControlsAtEdge(tester);
      await render(tester, find.byType(MaterialApp), 'review_bots_$width');
      await closeView(tester, d);
    }, variant: onMac);
  }
}
