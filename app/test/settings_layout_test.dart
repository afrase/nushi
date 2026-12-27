import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_nav.dart';
import 'package:nushi/settings/settings_rows.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('the selected section stays in view in a short window', (
    tester,
  ) async {
    final d = await pumpSettingsApp(
      tester,
      settingsFake(),
      SettingsSection.logs,
      size: const Size(900, 700),
    );
    void visible(SettingsSection section) {
      final nav = tester.getRect(find.byType(SettingsNav));
      final row = tester.getRect(
        find.byKey(ValueKey('settings-nav-${section.name}')),
      );
      expect(row.top, greaterThan(nav.top));
      expect(row.bottom, lessThan(nav.bottom));
    }

    visible(SettingsSection.logs);
    tester.view.physicalSize = const Size(900, 480);
    await tester.pumpAndSettle();
    visible(SettingsSection.logs);
    d.openSettings(section: SettingsSection.general);
    await tester.pumpAndSettle();
    visible(SettingsSection.general);
    d.openSettings(section: SettingsSection.logs);
    await tester.pumpAndSettle();
    visible(SettingsSection.logs);

    // A manual scroll survives a rebuild that leaves the height alone.
    await tester.drag(find.byType(SettingsNav), const Offset(0, 340));
    await tester.pumpAndSettle();
    visible(SettingsSection.general);
    tester.view.physicalSize = const Size(940, 480);
    await tester.pumpAndSettle();
    visible(SettingsSection.general);
    await closeView(tester, d);
  }, variant: onMac);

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
