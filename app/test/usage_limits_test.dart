import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/window/place.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'usage_fixtures.dart';

void main() {
  setUpAll(loadFonts);
  final heading = find.text('Account limits');
  Future<void> show(
    WidgetTester tester,
    GetAccountLimitsResponse report, {
    double width = 1000,
  }) async {
    final fake = settingsFake()
      ..usage = busyUsage()
      ..accountLimits = report;
    final d = await fake.connect(tester);
    await pumpSettings(
      tester,
      d,
      SettingsSection.usage,
      size: Size(width, 1700),
    );
    addTearDown(d.dispose);
  }

  testWidgets('warnings open the compact rows and stay visible when closed', (
    tester,
  ) async {
    await show(tester, claudeLimits());
    expect(find.text('Claude 5-hour'), findsOne);
    expect(find.text('Claude Weekly'), findsOne);
    expect(find.text('86% used'), findsOne);
    expect(find.text('Near limit'), findsOne);
    expect(find.text('Within limit'), findsOne);
    expect(find.text('12m ago'), findsNWidgets(2));
    final reset = tester.getCenter(find.text('Resets in 1h 05m'));
    final seen = tester.getCenter(find.text('12m ago').first);
    expect(reset.dy, seen.dy);
    expect(reset.dx, lessThan(seen.dx));
    expect(find.text('Resets Nov 2, 2026, 12:00 PM'), findsOne);
    await tester.tap(heading);
    await tester.pumpAndSettle();
    expect(find.text('Claude near limit'), findsOne);
    expect(find.text('Claude Weekly'), findsNothing);
  }, variant: macAndLinux);

  testWidgets('normal reports are collapsed, missing values stay absent', (
    tester,
  ) async {
    final report = claudeLimits();
    report.agents.single.limits.first
      ..level = AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_OK
      ..clearUtilization()
      ..clearResetsAt()
      ..clearSeen();
    await show(tester, report, width: 640);
    expect(find.text('Last report 12m ago'), findsOne);
    expect(find.text('Claude 5-hour'), findsNothing);
    await tester.tap(heading);
    await tester.pumpAndSettle();
    expect(find.text('Claude 5-hour'), findsOne);
    expect(find.text('Report time unknown'), findsOne);
    expect(find.text('0% used'), findsNothing);
    expect(find.text('86% used'), findsNothing);
    expectTextInside(tester, 640);
  }, variant: macAndLinux);

  testWidgets(
    'the window expires while the page is open, not a new allowance',
    (tester) async {
      final report = claudeLimits();
      final reset = fixtureNow.add(const Duration(minutes: 1));
      report.agents.single.limits.first
        ..level = AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_REACHED
        ..resetsAt = Int64(reset.millisecondsSinceEpoch);
      report.agents.single.limits.last.resetsAt = msAgo(
        const Duration(days: 2),
      );
      await show(tester, report);
      expect(find.text('Limit reached'), findsOne);
      expect(find.text('Within limit'), findsNothing);
      expect(find.text('64% used'), findsNothing);
      final saved = clock;
      addTearDown(() => clock = saved);
      clock = () => reset;
      await tester.pump(const Duration(minutes: 1));
      expect(find.text('Limit reached'), findsNothing);
      expect(find.text('Out of date'), findsWidgets);
      expect(find.text('86% used'), findsNothing);
    },
    variant: macAndLinux,
  );

  testWidgets('a stale reading is not healthy even before reset', (
    tester,
  ) async {
    final report = codexLimits(0.25);
    report.agents.single.limits.single.staleAt = msAgo(
      const Duration(minutes: 1),
    );
    await show(tester, report);
    expect(find.text('Out of date'), findsOne);
    await tester.tap(heading);
    await tester.pumpAndSettle();
    expect(find.text('Within limit'), findsNothing);
    expect(find.text('25% used'), findsNothing);
    expect(find.text('Resets in 3h 00m'), findsOne);
  });

  testWidgets('named limits sharing a window and unavailable agents', (
    tester,
  ) async {
    final report = codexLimits(0.86);
    report.agents.single.limits.add(
      codexLimits(0.42).agents.single.limits.single
        ..id = 'extra'
        ..name = 'Extra',
    );
    report.agents.add(
      AccountLimits(
        agent: 'claude',
        state: AccountLimitsState.ACCOUNT_LIMITS_STATE_NO_CHAT,
      ),
    );
    await show(tester, report, width: 640);
    expect(find.text('Codex 5-hour'), findsOne);
    expect(find.text('Codex 5-hour, Extra'), findsOne);
    expect(find.text('No chat awake'), findsOne);
    expectTextInside(tester, 640);
  }, variant: macAndLinux);

  testWidgets('no limit reports leave no group', (tester) async {
    await show(tester, GetAccountLimitsResponse());
    expect(find.byKey(const ValueKey('usage-limits')), findsNothing);
    expect(heading, findsNothing);
  });
}
