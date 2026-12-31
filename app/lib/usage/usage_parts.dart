import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage.dart';
import 'package:nushi/usage/usage_rows.dart';

// Settings › Usage's parts above and below its breakdowns (ADR 0136): the
// totals, a muted line in a card, and the small print.

/// A line in a group's card, muted: an empty state or why there's nothing.
class UsageNote extends StatelessWidget {
  const new(this.words, {super.key});

  final String words;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return SettingsGroup(
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
          child: Text(words, style: theme.ui(theme.t.textMuted)),
        ),
      ],
    );
  }
}

/// One card for the selected metric, its daily chart and its explanation.
class UsageTotalsCard extends StatefulWidget {
  const new(
    this.r,
    this.measure, {
    required this.earliest,
    required this.chart,
    required this.onSelect,
    super.key,
  });

  final GetUsageResponse r;
  final UsageMeasure measure;
  final Widget chart;
  final DateTime earliest;
  final ValueChanged<UsageMetric> onSelect;

  @override
  State<UsageTotalsCard> createState() => _UsageTotalsCardState();
}

class _UsageTotalsCardState extends State<UsageTotalsCard> {
  bool _details = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final r = widget.r;
    final u = r.totals;
    final measure = widget.measure;
    final metric = measure.metric;
    final estimates = u.hasEstimatedUsd();
    final none = r.noCost.isEmpty
        ? null
        : 'Cost unknown for ${andList(r.noCost.map(agentTitle))}';
    final showMissing = measure.costs || !measure.showCosts;
    final message = switch (metric) {
      UsageMetric.cost => [
        if (u.amounts.length > 1) 'Chart in ${measure.currency}',
        if (estimates)
          'Includes ${money(u.estimatedUsd, 'USD')} in estimates'
        else if (none == null)
          'Cost reported by agents',
      ].join('. '),
      UsageMetric.tokens =>
        '${tokens(u.inputTokens.toInt())} in, '
            '${tokens(u.outputTokens.toInt())} out',
      UsageMetric.cached => [
        '${cachedShare(u)} of all input',
        if (u.cacheWriteTokens > 0)
          '${tokens(u.cacheWriteTokens.toInt())} written',
      ].join(', '),
      UsageMetric.turns =>
        '${r.days.length} active ${r.days.length == 1 ? 'day' : 'days'}',
    };
    final note = theme.ui(t.textMuted, size: 12);
    final detail = switch (metric) {
      UsageMetric.cost =>
        u.breakdown == null
            ? null
            : '${u.breakdown}. ≈ marks amounts that include estimates.',
      UsageMetric.tokens =>
        '${u.inputTokens} input tokens, ${u.outputTokens} output tokens.',
      UsageMetric.cached =>
        '${u.cacheReadTokens} tokens read, ${u.cacheWriteTokens} written.',
      UsageMetric.turns => null,
    };
    return SettingsGroup(
      children: [
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            LayoutBuilder(
              builder: (context, box) {
                final metrics = measure.columns;
                final across =
                    box.maxWidth / metrics.length <
                        MediaQuery.textScalerOf(context).scale(118)
                    ? 2
                    : metrics.length;
                return Column(
                  spacing: 1,
                  children: [
                    for (var i = 0; i < metrics.length; i += across)
                      Row(
                        children: [
                          for (final m in metrics.skip(i).take(across))
                            Expanded(
                              child: _Figure(
                                m,
                                usageFigure(m, u),
                                active: m == metric,
                                onTap: () => widget.onSelect(m),
                              ),
                            ),
                          if (metrics.length - i == 1) const Spacer(),
                        ],
                      ),
                  ],
                );
              },
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 10, 22, 12),
              child: widget.chart,
            ),
          ],
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
          child: Row(
            spacing: 8,
            children: [
              Icon(Icons.info_outline, size: 15, color: t.textMuted),
              Expanded(
                child: Wrap(
                  spacing: 6,
                  children: [
                    if (message.isNotEmpty)
                      Text(
                        none != null && showMissing ? '$message.' : message,
                        style: note,
                      ),
                    if (none != null && showMissing)
                      Text(
                        none,
                        key: const ValueKey('usage-no-cost-note'),
                        style: note,
                      ),
                  ],
                ),
              ),
              Semantics(
                expanded: _details,
                child: Tap(
                  key: const ValueKey('usage-details'),
                  onTap: () => setState(() => _details = !_details),
                  padding: const EdgeInsets.symmetric(
                    vertical: 4,
                    horizontal: 3,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        switch (metric) {
                          UsageMetric.tokens => 'Token details',
                          UsageMetric.cached => 'Cache details',
                          UsageMetric.turns => 'Turn details',
                          UsageMetric.cost => 'Cost details',
                        },
                        style: theme.ui(
                          t.link,
                          size: 12,
                          weight: FontWeight.w600,
                        ),
                      ),
                      Icon(
                        _details ? Icons.expand_less : Icons.expand_more,
                        color: t.link,
                        size: 16,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
        if (_details)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 5,
              children: [
                if (detail != null) Text(detail, style: note),
                if (none != null && !showMissing) Text(none, style: note),
                UsageFootnote(
                  widget.earliest,
                  costs: measure.showCosts,
                  estimates: estimates,
                  cached: measure.cached,
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// The full total is the target, not just the label.
class _Figure extends StatelessWidget {
  const new(
    this.metric,
    this.value, {
    required this.active,
    required this.onTap,
  });
  final UsageMetric metric;
  final String value;
  final bool active;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Tap(
      key: ValueKey('usage-${metric.id}'),
      radius: 0,
      selected: active,
      fill: t.raised,
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.fromLTRB(18, 15, 10, 14),
        decoration: BoxDecoration(
          border: Border(
            bottom: BorderSide(width: 2, color: active ? t.accent : t.line),
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 4,
          children: [
            Text(
              metric.label,
              style: theme.ui(
                active ? t.accentInk : t.textMuted,
                size: 13,
                weight: FontWeight.w600,
              ),
            ),
            SizedBox(
              height: 30,
              child: FittedBox(
                fit: BoxFit.scaleDown,
                alignment: Alignment.centerLeft,
                child: Text(
                  value,
                  maxLines: 1,
                  style: tabular(
                    theme.ui(t.text, size: 20, weight: FontWeight.w600),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// What the figures are and aren't, in small print under them.
class UsageFootnote extends StatelessWidget {
  const new(
    this.earliest, {
    required this.costs,
    required this.estimates,
    this.cached = false,
    super.key,
  });

  /// When the first turn kept ended.
  final DateTime earliest;

  /// Whether the page shows costs, and whether any are estimates.
  final bool costs;
  final bool estimates;

  /// Whether the Cached figure shows (anything read from or written to
  /// the cache): then what it is.
  final bool cached;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final since =
        '${months[earliest.month - 1].substring(0, 3)} ${earliest.day}, '
        '${earliest.year}';
    final costNote = estimates
        ? 'Estimates use token counts and model prices. On a subscription, '
              'API cost isn’t what you pay. '
        : 'Spend is what the agent reports, which on a subscription '
              'is what the API would charge. ';
    return Padding(
      padding: const EdgeInsets.only(left: 2),
      child: Text(
        '${costs ? costNote : ''}'
        '${cached ? 'Cached is what the agent read back from its cache, '
                  'apart from the tokens. ' : ''}'
        'Usage starts with the first turn this version recorded ($since). It '
        'excludes background turns such as context checks and workflow '
        'agents’ turns.',
        key: const ValueKey('usage-footnote'),
        style: theme.ui(theme.t.textMuted, size: 12),
      ),
    );
  }
}
