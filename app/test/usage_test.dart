import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/usage/usage.dart';
import 'package:nushi/usage/usage_chart.dart';
import 'package:nushi/usage/usage_rows.dart';

import 'harness.dart';
import 'usage_fixtures.dart';

void main() {
  test("the cache's share of the input: a whole per cent, never 0% or "
      "100% when it isn't exactly so", () {
    String share({int input = 0, int read = 0, int written = 0}) =>
        cachedShare(usageTotals(input: input, read: read, written: written));
    expect(share(input: 5800000, read: 95100000, written: 1200000), '93%');
    expect(share(input: 1000, read: 3000), '75%');
    expect(share(input: 100000, read: 10), 'under 1%');
    expect(share(input: 10, read: 100000), 'over 99%');
    expect(share(read: 100000), '100%');
    expect(share(input: 100, written: 50), '0%');
  });

  // The made-up weeks the renders show add up, as the
  // daemon's would: each breakdown and the days sum to the totals (turns
  // by agent and by day; models and projects carry none).
  for (final (name, usage) in [
    ('busy', busyUsage),
    ('estimated', estimatedUsage),
    ('cached', cachedUsage),
    ('nocost', noCostUsage),
    ('two-currency', twoCurrencyUsage),
  ]) {
    test('the $name fixture adds up', () {
      final r = usage();
      String sum(List<UsageGroup> groups, {required bool turns}) {
        var (input, output, read, written, n) = (0, 0, 0, 0, 0);
        final cost = <String, int>{};
        var estimate = 0;
        for (final g in groups) {
          final t = g.totals;
          input += t.inputTokens.toInt();
          output += t.outputTokens.toInt();
          read += t.cacheReadTokens.toInt();
          written += t.cacheWriteTokens.toInt();
          n += t.turns.toInt();
          estimate += (t.estimatedUsd * 100).round();
          for (final c in t.cost) {
            cost[c.currency] =
                (cost[c.currency] ?? 0) + (c.amount * 100).round();
          }
        }
        return '$input in, $output out, $read read, $written written, '
            '${turns ? n : '-'} turns, $cost, $estimate estimated';
      }

      final want = sum([UsageGroup(totals: r.totals)], turns: true);
      final wantNoTurns = sum([UsageGroup(totals: r.totals)], turns: false);
      expect(sum(r.days, turns: true), want, reason: 'days');
      expect(sum(r.agents, turns: true), want, reason: 'agents');
      expect(sum(r.models, turns: false), wantNoTurns, reason: 'models');
      expect(sum(r.folders, turns: false), wantNoTurns, reason: 'folders');
    });
  }

  test('a currency identifies a reported chat cost, including zero', () {
    expect(cost(Usage(cost: 0.19, currency: 'USD')), r'$0.19');
    expect(cost(Usage(cost: 1.5, currency: 'EUR')), '1.50 EUR');
    expect(cost(Usage(cost: 0, currency: 'USD')), r'$0.00');
    expect(cost(Usage(cost: 0.19)), '');
  });

  test('a zero API estimate survives a chat update', () {
    final u = Usage.fromBuffer(Usage(estimatedUsd: 0).writeToBuffer());
    expect(spendOf(chatCosts(u)), r'≈$0.00');
    expect(spendOf(chatCosts(Usage())), '');
  });

  test('usage totals distinguish missing, zero and sub-cent spend', () {
    expect(spendOf(usageTotals()), '');
    expect(spendOf(usageTotals(usd: 0)), r'$0.00');
    expect(spendOf(usageTotals(usd: 0.003)), r'<$0.01');
    expect(spendOf(usageTotals(usd: 0.01)), r'$0.01');
    expect(cost(Usage(cost: 0.009, currency: 'EUR')), '<0.01 EUR');
    expect(cost(Usage(cost: 0.002, currency: 'USD')), r'<$0.01');
    expect(UsageMeasure.mostSpent(usageTotals(usd: 0)).costs, isFalse);
  });

  test('only USD includes estimates, even when another currency leads', () {
    final totals = usageTotals(usd: 1.5, estimate: 2)
      ..cost.add(UsageCost(currency: 'EUR', amount: 3));
    expect(spendOf(totals), r'≈$3.50, 3.00 EUR');
    final usd = UsageMeasure.mostSpent(totals);
    expect(usd.currency, 'USD');
    expect(usd.of(totals), 3.5);
    expect(usd.amount(usageTotals(estimate: 0)), 0);
    expect(usd.amount(usageTotals()), isNull);
    totals.estimatedUsd = 1.5; // tie: currency code decides
    expect(UsageMeasure.mostSpent(totals).currency, 'EUR');
    totals.estimatedUsd = 2;
    totals.cost.removeAt(0);
    final eur = UsageMeasure.mostSpent(totals);
    expect(eur.currency, 'EUR');
    expect(eur.write(eur.of(totals), totals: totals), '3.00 EUR');
    expect(spendOf(totals), r'3.00 EUR, ≈$2.00');
    expect(spendOf(usageTotals(estimate: 0.003)), r'≈<$0.01');
  });

  testWidgets('known zero and unknown costs stay distinct', (tester) async {
    for (final width in [360.0, 660.0]) {
      Future<void> show(double? usd) => tester.pumpWidget(
        themed(
          Center(
            child: SizedBox(
              width: width,
              child: UsageTableRow(
                entry: UsageEntry('Grove', usageTotals(usd: usd, input: 48)),
                heading: 'Project',
                sort: UsageMetric.cost,
                descending: true,
                onSort: (_) {},
                measure: const UsageMeasure('USD'),
              ),
            ),
          ),
        ),
      );
      await show(null);
      final row = find.byType(UsageTableRow);
      final height = tester.getSize(row).height;
      final missing = find.text('—');
      expect(
        tester.widget<Text>(missing).semanticsLabel,
        'Grove, cost unknown',
      );
      expect(
        tester.getCenter(find.text('Grove')).dy,
        tester.getCenter(missing).dy,
      );
      expect(find.text('48'), findsOne);
      expect(find.byTooltip('Cost unknown'), findsOne);
      await show(0);
      expect(tester.getSize(row).height, height);
      expect(find.text(r'$0.00'), findsOne);
      expect(find.byTooltip('Cost unknown'), findsNothing);
    }
  });

  testWidgets('sub-cent spend keeps whole-cent chart ticks', (tester) async {
    final tiny = usageTotals(usd: 0.003, turns: 1);
    await tester.pumpWidget(
      themed(
        Center(
          child: UsageDayChart(
            days: [UsageGroup(key: usageDay(0), totals: tiny)],
            first: fixtureNow,
            today: fixtureNow,
            measure: UsageMeasure.mostSpent(tiny),
          ),
        ),
      ),
    );
    expect(find.text('0'), findsOne);
    expect(find.text(r'$0.01'), findsOne);
    expect(UsageMeasure.mostSpent(tiny).write(.003, totals: tiny), r'<$0.01');
    expect(find.text(r'$0.00'), findsNothing);
  });

  test('what /context lists says how full it is, without the free space, '
      'the buffer or the deferred', () {
    ContextCategory c(
      String name,
      int tokens, {
      String kind = '',
      String part = '',
    }) => ContextCategory(
      name: name,
      tokens: Int64(tokens),
      kind: kind,
      part: part,
    );
    expect(
      breakdownFill([
        c('System prompt', 5000),
        c('Messages', 100000, part: 'messages'),
        c('Tools', 327000, kind: 'deferred'),
        // Named as no agent names it: its part says it's the buffer.
        c('Reserve', 45000, part: 'buffer'),
        c('Free space', 850000, kind: 'free'),
      ]),
      closeTo(105000 / 1000000, 1e-9),
    );
    expect(breakdownFill([]), isNull);
  });

  testWidgets('the meter: a percentage from the usage, else from /context, '
      'else nothing', (tester) async {
    Future<void> show(ContextMeter m) =>
        tester.pumpWidget(themed(Center(child: m)));
    await show(
      ContextMeter(
        Usage(contextUsed: Int64(105100), contextSize: Int64(1000000)),
      ),
    );
    expect(find.text('11%'), findsOneWidget);
    await show(
      ContextMeter(
        Usage(),
        breakdown: GetContextUsageResponse(
          categories: [
            ContextCategory(name: 'Messages', tokens: Int64(30000)),
            ContextCategory(
              name: 'Free space',
              tokens: Int64(70000),
              kind: 'free',
            ),
          ],
        ),
      ),
    );
    expect(find.text('30%'), findsOneWidget);
    await show(ContextMeter(Usage()));
    expect(find.byType(Text), findsNothing);
  });
}
