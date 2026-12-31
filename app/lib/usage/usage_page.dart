import 'dart:async';

import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/session_inspector.dart';
import 'package:nushi/usage/usage_breakdown.dart';
import 'package:nushi/usage/usage_chart.dart';
import 'package:nushi/usage/usage_limits.dart';
import 'package:nushi/usage/usage_parts.dart';
import 'package:nushi/usage/usage_range.dart';
import 'package:nushi/usage/usage_rows.dart';

/// Settings › Usage (ADR 0136): what the agents' turns used over a span
/// of days ([usageRange]), as the daemon summed it: the totals, the
/// account limits, a chart by day,
/// the breakdowns by agent, model and project, and the costliest chats,
/// which open on a click. Only the limits refresh in the background. The Mac's
/// only: the phone has no such page.
class UsageSection extends StatefulWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  @override
  State<UsageSection> createState() => _UsageSectionState();
}

class _UsageSectionState extends State<UsageSection> {
  UsageMetric? _metric;
  GetUsageResponse? _got; // the last answer, kept while another is asked
  String? _error; // why the last ask failed, until one doesn't
  // An ask under way for a moment: it says so.
  late final _slow = SlowFlag(() => setState(() {}));
  int _asks = 0; // which ask is the latest: an older answer is dropped

  // The usage asked for while the daemon was gone.
  late final _again = LoadAgain(widget.daemon, () {
    if (mounted) unawaited(_load());
  });

  Daemon get daemon => widget.daemon;

  @override
  void initState() {
    super.initState();
    usageRange.addListener(_rangeChanged);
    // The daemon asks the agents for their limits again when those it has
    // are old, once it hears that someone looks (ADR 0183).
    daemon.accountLimits.addListener(_limitsChanged);
    minuteClock.addListener(daemon.accountLimits.refresh);
    unawaited(daemon.accountLimits.refresh());
    unawaited(_load());
  }

  @override
  void dispose() {
    usageRange.removeListener(_rangeChanged);
    daemon.accountLimits.removeListener(_limitsChanged);
    minuteClock.removeListener(daemon.accountLimits.refresh);
    _again.cancel();
    _slow.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    _again.cancel();
    final ask = ++_asks;
    _slow.start();
    try {
      final got = await daemon.client.getUsage(
        usageRange.value.request(clock()),
      );
      if (!mounted || ask != _asks) return;
      setState(() {
        _got = got;
        _error = null;
      });
    } on Object catch (e) {
      if (!mounted || ask != _asks) return;
      setState(() => _error = errorText(e));
      _again.failed(e);
    } finally {
      if (mounted && ask == _asks) setState(_slow.stop);
    }
  }

  /// Another span, picked here or set in settings.json: asked again.
  void _rangeChanged() {
    if (!mounted) return;
    setState(() {});
    unawaited(_load());
  }

  /// Listen here even when the limits are below the visible slivers.
  /// Keep the same report so a refresh preserves the table sort.
  void _limitsChanged() {
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final got = _got;
    return SettingsPage(
      title: 'Usage',
      actions: [
        // The page's one wait cue past a moment, over what shows: a kept
        // answer, or why the last ask failed, whose Try again stays
        // still beside it. With neither, Reading… is in the page's body.
        if (_slow.slow && (got != null || _error != null))
          const BusyWords('Reading…'),
        MenuField(
          key: const ValueKey('usage-range'),
          label: Text(usageRange.value.menuLabel),
          entries: [
            for (final range in UsageRange.values)
              MenuEntry(
                range.menuLabel,
                checked: range == usageRange.value,
                onPick: () => usageRange.value = range,
              ),
          ],
        ),
      ],
      children: [
        if (_error case final e?)
          SettingsGroup(
            children: [
              SettingsRow(
                "Couldn't read usage",
                description: e,
                descriptionColor: theme.t.crashed,
                control: Button(
                  label: 'Try again',
                  // design: Reading… at the page's top says the wait
                  onPressed: () => unawaited(_load()),
                ),
              ),
            ],
          ),
        if (got == null)
          if (_slow.slow && _error == null)
            const BusyWords('Reading…', key: ValueKey('usage-reading'))
          else
            const SizedBox()
        else
          ..._report(got),
        if (daemon.daemonApi >= accountLimitsApi)
          UsageLimits(daemon.accountLimits.agents)
        else if (got != null && got.limits.isNotEmpty)
          UsageLimits.legacy(got.limits),
        if (!daemon.remote && daemon.daemonApi >= inspectionApi)
          ValueListenableBuilder(
            valueListenable: agentList,
            builder: (_, agents, _) => (agents['deshi']?.builtIn ?? false)
                ? DeshiSpendingSettings(daemon: daemon)
                : const SizedBox(),
          ),
      ],
    );
  }

  /// The page for [r]: nothing yet, nothing in the span, or its figures.
  List<Widget> _report(GetUsageResponse r) {
    if (r.earliest == 0) {
      return const [
        UsageNote(
          key: ValueKey('usage-none'),
          'Usage will appear here after the first turn.',
        ),
      ];
    }
    final range = usageRange.value;
    final measure = UsageMeasure.mostSpent(r.totals, selected: _metric);
    final used =
        r.totals.turns > 0 ||
        tokensOf(r.totals) > 0 ||
        measure.showCosts ||
        measure.cached;
    final now = clock();
    final today = DateTime(now.year, now.month, now.day);
    final earliest = DateTime.fromMillisecondsSinceEpoch(r.earliest.toInt());
    return [
      if (used)
        UsageTotalsCard(
          r,
          measure,
          earliest: earliest,
          onSelect: (metric) => setState(() => _metric = metric),
          chart: UsageDayChart(
            days: r.days,
            first: range.from(now) ?? _first(earliest, today),
            today: today,
            measure: measure,
          ),
        )
      else
        UsageNote(
          key: const ValueKey('usage-quiet'),
          range == UsageRange.all
              ? 'No usage recorded'
              : 'No usage recorded in the last ${range.label}',
        ),
      if (used) UsageBreakdown(daemon: daemon, report: r, measure: measure),
      if (!used) UsageFootnote(earliest, costs: false, estimates: false),
    ];
  }

  /// The chart's first day for All: the first turn's, a week back at
  /// least, so a few days' bars aren't each half the chart.
  DateTime _first(DateTime earliest, DateTime today) {
    final week = DateTime(today.year, today.month, today.day - 6);
    return earliest.isBefore(week)
        ? DateTime(earliest.year, earliest.month, earliest.day)
        : week;
  }
}
