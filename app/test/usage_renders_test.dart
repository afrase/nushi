import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/usage/usage_breakdown.dart';
import 'package:nushi/window/place.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';
import 'settings_harness.dart';
import 'usage_fixtures.dart';

/// Settings › Usage in the whole window, to look at: a week where the
/// cache does most of the work, with a cost and without, wide and at the
/// narrowest window, in both themes. Tall, so the whole page shows.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final (name, usage) in <(String, GetUsageResponse Function())>[
    ('cached', cachedUsage),
    ('estimated', estimatedUsage),
    ('nocost', noCostUsage),
  ]) {
    for (final (width, height) in const [(1700.0, 1100.0), (720.0, 1250.0)]) {
      for (final b in Brightness.values) {
        renderTest('the page, $name, ${width.toInt()}, ${b.name}', (
          tester,
        ) async {
          final fake = settingsFake()..usage = usage();
          if (name != 'nocost') {
            fake.accountLimits = claudeLimits();
            if (name == 'cached') {
              fake.accountLimits.agents.single.limits.first
                ..level = AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_OK
                ..utilization = 0.35;
            }
            fake.accountLimits.agents.add(codexLimits(0.42).agents.single);
          }
          if (b == Brightness.dark) {
            fake.settingsValues['appearance.theme'] = '"tokyo-night"';
          }
          final d = await pumpSettingsApp(
            tester,
            fake,
            SettingsSection.usage,
            size: Size(width, height),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'usage-$name-${width.toInt()}-${b.name}',
          );
          if (name == 'estimated') {
            await tester.tap(find.byKey(const ValueKey('usage-cached')));
            await tester.pumpAndSettle();
            await tester.tap(
              find.descendant(
                of: find.byType(UsageBreakdown),
                matching: find.text('Chats'),
              ),
            );
            await tester.pumpAndSettle();
            await render(
              tester,
              find.byType(NushiApp),
              'usage-chats-${width.toInt()}-${b.name}',
            );
          }
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  }
}
