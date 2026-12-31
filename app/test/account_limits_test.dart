import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/usage/account_limits.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'usage_fixtures.dart';

// The agents' account limits the daemon link holds (Daemon.accountLimits):
// read when asked and on limits_changed while something shows them, never
// by an older daemon's or the phone's app; that Settings › Usage is such a
// thing; and how one stands by the clock.

Iterable<Object> _asked(FakeDaemon fake) =>
    fake.calls.whereType<GetAccountLimitsRequest>();

void main() {
  testWidgets('read again on limits_changed only while it shows', (
    tester,
  ) async {
    final fake = FakeDaemon([])..accountLimits = codexLimits(0.42);
    final d = await fake.connect(tester);
    fake.emit(EventsResponse(limitsChanged: true));
    await tester.pumpAndSettle();
    expect(_asked(fake), isEmpty);

    var told = 0;
    void listener() => told++;
    d.accountLimits.addListener(listener);
    await d.accountLimits.refresh();
    expect(d.accountLimits.agents.single.limits.single.utilization, 0.42);
    fake
      ..accountLimits = codexLimits(0.86)
      ..emit(EventsResponse(limitsChanged: true));
    await tester.pumpAndSettle();
    expect(d.accountLimits.agents.single.limits.single.utilization, 0.86);
    expect((told, _asked(fake).length), (2, 2));
    await d.accountLimits.refresh(); // the same again is no news
    expect((told, _asked(fake).length), (2, 3));

    // A daemon that fails leaves what was read.
    fake.answer = (input) => input is GetAccountLimitsRequest
        ? throw ConnectException(Code.unavailable, 'the mill is closed')
        : null;
    await d.accountLimits.refresh();
    expect(d.accountLimits.agents.single.limits.single.utilization, 0.86);
    d.accountLimits.removeListener(listener);
    await closeView(tester, d);
  });

  testWidgets('Usage has them asked as it shows, and shows what comes', (
    tester,
  ) async {
    final fake = settingsFake();
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    int reports() => fake.calls.whereType<GetUsageRequest>().length;
    await pumpSettings(tester, d, SettingsSection.usage);
    expect((_asked(fake).length, reports()), (1, 1));
    expect(find.text('Account limits'), findsNothing);

    fake
      ..accountLimits = codexLimits(0.86)
      ..emit(EventsResponse(limitsChanged: true));
    await tester.pumpAndSettle();
    expect((_asked(fake).length, reports()), (2, 1));
    expect(find.text('Codex 5-hour'), findsOne);
    expect(find.text('86% used'), findsOne);
    await tester.pump(const Duration(minutes: 1));
    expect((_asked(fake).length, reports()), (3, 1));

    d.closeSettings();
    await tester.pumpAndSettle();
    fake.emit(EventsResponse(limitsChanged: true));
    await tester.pump(const Duration(minutes: 1));
    expect((_asked(fake).length, reports()), (3, 1));
  });

  testWidgets(
    'a sign-out replaces the last warning and no plan hides the row',
    (tester) async {
      final fake = settingsFake()..accountLimits = codexLimits(0.86);
      final d = await fake.connect(tester);
      addTearDown(d.dispose);
      await pumpSettings(tester, d, SettingsSection.usage);
      expect(find.text('86% used'), findsOne);
      Future<void> update(AccountLimitsState state) async {
        fake
          ..accountLimits = GetAccountLimitsResponse(
            agents: [AccountLimits(agent: 'codex', state: state)],
          )
          ..emit(EventsResponse(limitsChanged: true));
        await tester.pumpAndSettle();
      }

      await update(AccountLimitsState.ACCOUNT_LIMITS_STATE_SIGNED_OUT);
      expect(find.text('86% used'), findsNothing);
      expect(find.text('Signed out'), findsWidgets);
      await update(AccountLimitsState.ACCOUNT_LIMITS_STATE_NO_PLAN);
      expect(find.text('Account limits'), findsNothing);
    },
  );

  testWidgets('a late usage report does not trigger another limits read', (
    tester,
  ) async {
    final wait = Completer<GetUsageResponse>();
    final fake = settingsFake()
      ..on((r) => r is GetUsageRequest ? wait.future : null);
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await pumpSettings(tester, d, SettingsSection.usage);
    d.closeSettings();
    await tester.pumpAndSettle();
    final before = _asked(fake).length;
    wait.complete(busyUsage());
    await tester.pumpAndSettle();
    expect(_asked(fake), hasLength(before));
  });

  for (final legacy in [true, false]) {
    testWidgets('only an older daemon uses report limits (legacy: $legacy)', (
      tester,
    ) async {
      final fake = FakeDaemon([])
        ..usage = GetUsageResponse(
          limits: [
            UsageLimit(
              agent: 'claude',
              kind: 'five_hour',
              status: 'allowed_warning',
              utilization: 0.95,
            ),
          ],
        );
      if (legacy) fake.api = accountLimitsApi - 1;
      final d = await fake.connect(tester);
      addTearDown(d.dispose);
      await pumpSettings(tester, d, SettingsSection.usage);
      expect(find.text('95% used'), legacy ? findsOne : findsNothing);
    });
  }

  testWidgets('an older daemon and the phone are never asked', (tester) async {
    final older = FakeDaemon([])..api = accountLimitsApi - 1;
    final d = await older.connect(tester);
    await d.accountLimits.refresh();
    expect(_asked(older), isEmpty);
    await closeView(tester, d);

    final fake = FakeDaemon([]);
    final phone = Daemon(transport: fake, remote: true);
    addTearDown(phone.dispose);
    await phone.ping();
    expect(phone.daemonApi, apiVersion);
    await phone.accountLimits.refresh();
    expect(_asked(fake), isEmpty);
  });

  test('a limit stands by the clock, never healthy past its window', () {
    final noon = DateTime(2027, 3, 8, 12);
    Int64 at(Duration d) => Int64(noon.add(d).millisecondsSinceEpoch);
    AccountLimit limit(AccountLimitLevel level, {Duration? resets}) =>
        AccountLimit(
          level: level,
          seen: at(Duration.zero),
          staleAt: at(const Duration(minutes: 30)),
          resetsAt: resets == null ? null : at(resets),
        );
    const ok = AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_OK;
    const hour = Duration(hours: 1);
    for (final (l, after, want) in [
      (limit(ok), Duration.zero, LimitStanding.ok),
      (
        limit(AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_NEAR),
        Duration.zero,
        LimitStanding.near,
      ),
      (
        limit(AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_REACHED, resets: hour),
        const Duration(minutes: 29),
        LimitStanding.reached,
      ),
      (
        limit(AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_UNSPECIFIED),
        Duration.zero,
        LimitStanding.unknown,
      ),
      (limit(ok), const Duration(minutes: 30), LimitStanding.stale),
      (limit(ok, resets: hour), hour, LimitStanding.over),
      (limit(ok), const Duration(days: 9), LimitStanding.stale),
    ]) {
      expect(l.at(noon.add(after)), want, reason: '$l after $after');
    }
  });
}
