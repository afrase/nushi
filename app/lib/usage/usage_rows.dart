import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage.dart';

/// Figures that line up down a column, whatever their digits.
TextStyle tabular(TextStyle s) =>
    s.copyWith(fontFeatures: const [FontFeature.tabularFigures()]);

/// The tokens counted as used: what went in and came out, not what the
/// cache read or wrote (shown apart, never folded in).
int tokensOf(UsageTotals t) => (t.inputTokens + t.outputTokens).toInt();

/// What the cache read back of [t]'s input, as a whole per cent of all
/// that went in (fresh, read from the cache and written to it): "93%",
/// "under 1%" and "over 99%" where rounding would say 0% or 100% of a
/// share that isn't exactly so.
String cachedShare(UsageTotals t) {
  final read = t.cacheReadTokens.toInt();
  final all = (t.inputTokens + t.cacheReadTokens + t.cacheWriteTokens).toInt();
  if (all <= 0) return '0%';
  return switch ((read * 100 / all).round()) {
    0 when read > 0 => 'under 1%',
    100 when read < all => 'over 99%',
    final p => '$p%',
  };
}

/// One scale for each selectable total. Cache writes are not reads.
enum UsageMetric {
  cost('Cost', 'spend'),
  tokens('Tokens', 'tokens'),
  cached('Cached', 'cached'),
  turns('Turns', 'turns');

  new(this.label, this.id);
  final String label;
  final String id;
}

/// The headline uses the existing compact units.
String usageFigure(UsageMetric metric, UsageTotals t) => switch (metric) {
  UsageMetric.cost => spendOf(t),
  UsageMetric.tokens => tokens(tokensOf(t)),
  UsageMetric.cached => tokens(t.cacheReadTokens.toInt()),
  UsageMetric.turns => '${t.turns}',
};

/// The currency for this report, independent of which figure is selected.
/// With only zeroes show the costs but start the chart on tokens.
final class UsageMeasure {
  const new(
    this.currency, {
    this.metric = UsageMetric.cost,
    this.cached = false,
  });

  factory mostSpent(UsageTotals t, {UsageMetric? selected}) {
    final leading = t.leadingCost;
    final cached = t.cacheReadTokens > 0 || t.cacheWriteTokens > 0;
    final fallback = leading != null && leading.value > 0
        ? UsageMetric.cost
        : UsageMetric.tokens;
    return UsageMeasure(
      leading?.key,
      cached: cached,
      metric: switch (selected) {
        UsageMetric.cost when leading == null => fallback,
        UsageMetric.cached when !cached => fallback,
        null => fallback,
        final m => m,
      },
    );
  }

  final UsageMetric metric;
  final String? currency;
  final bool cached;
  bool get showCosts => currency != null;
  bool get costs => metric == UsageMetric.cost;
  List<UsageMetric> get columns => [
    if (showCosts) UsageMetric.cost,
    UsageMetric.tokens,
    if (cached) UsageMetric.cached,
    UsageMetric.turns,
  ];

  UsageMeasure forRows(Iterable<UsageTotals> rows) => UsageMeasure(
    currency,
    metric: metric,
    cached: cached && rows.any((t) => t.cacheReadTokens > 0),
  );

  /// No amount is not a reported zero.
  double? amount(UsageTotals t, {UsageMetric? by}) => switch (by ?? metric) {
    UsageMetric.cost => t.amounts[currency],
    UsageMetric.tokens => tokensOf(t).toDouble(),
    UsageMetric.cached => t.cacheReadTokens.toDouble(),
    UsageMetric.turns => t.turns.toDouble(),
  };
  double of(UsageTotals t) => amount(t) ?? 0;
  String write(double v, {UsageTotals? totals}) {
    final c = currency;
    if (!costs || c == null) return tokens(v.round());
    if (totals != null) return totals.formatCost(c, v);
    return v == 0 ? '0' : money(v, c);
  }
}

/// A thin bar on the meter's track, filled to [share] (0 to 1) in the
/// accent; a share above none shows at least a dot.
class ShareBar extends StatelessWidget {
  const new(this.share, {super.key, this.color});

  /// The track's height, reserved even when the amount is unavailable.
  static const height = 6.0;

  final double share;

  /// The fill's color; the accent's unless given (a limit's state).
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final round = BorderRadius.circular(NushiTheme.pill);
    return Container(
      height: height,
      decoration: BoxDecoration(color: t.lifted, borderRadius: round),
      alignment: Alignment.centerLeft,
      child: share <= 0
          ? null
          : FractionallySizedBox(
              widthFactor: share.clamp(0.0, 1.0),
              child: ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 6),
                child: Container(
                  decoration: BoxDecoration(
                    color: color ?? t.accent,
                    borderRadius: round,
                  ),
                ),
              ),
            ),
    );
  }
}

/// One row of the selected breakdown. Titles and agent marks belong to
/// the label column, including for chats that can no longer be opened.
class UsageEntry {
  const new(
    this.label,
    this.totals, {
    this.agent,
    this.tip = '',
    this.parent = '',
    this.muted = false,
    this.chatId,
    this.onOpen,
  });
  final String label;
  final UsageTotals totals;
  final String? agent;
  final String tip;
  final String parent;
  final bool muted;
  final String? chatId;
  final VoidCallback? onOpen;
}

/// Header and data rows share the available width. At the smallest
/// settings width save space for the more important leading label.
class UsageTableRow extends StatelessWidget {
  const new({
    required this.measure,
    required this.sort,
    required this.heading,
    required this.descending,
    required this.onSort,
    this.entry,
    super.key,
  });
  final UsageMeasure measure;
  final UsageEntry? entry;
  final String heading;
  final UsageMetric? sort;
  final bool descending;
  final ValueChanged<UsageMetric?> onSort;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final row = entry;
    final tableRow = LayoutBuilder(
      builder: (context, box) {
        final narrow = box.maxWidth < 540;
        final gap = narrow ? 6.0 : 12.0;
        double width(UsageMetric m) => switch (m) {
          UsageMetric.cost => narrow ? 80 : 112,
          UsageMetric.turns => narrow ? 48 : 78,
          _ => narrow ? 56 : 92,
        };
        return Padding(
          padding: EdgeInsets.symmetric(
            horizontal: narrow ? 10 : 20,
            vertical: row == null ? 0 : 12,
          ),
          child: Row(
            spacing: gap,
            children: [
              Expanded(
                child: row == null
                    ? _header(theme, null)
                    : _label(context, theme, row),
              ),
              for (final m in measure.columns)
                SizedBox(
                  width: width(m),
                  child: row == null
                      ? _header(theme, m)
                      : _cell(context, theme, row, m),
                ),
            ],
          ),
        );
      },
    );
    if (row?.onOpen == null) return tableRow;
    return Tap(
      key: ValueKey('usage-chat-${row!.chatId}'),
      radius: 0,
      tooltip: 'Open chat',
      onTap: row.onOpen,
      child: tableRow,
    );
  }

  Widget _header(NushiTheme theme, UsageMetric? metric) {
    final t = theme.t;
    final name = metric?.label ?? heading;
    final active = metric == sort;
    return Tap(
      key: ValueKey('sort-${metric?.id ?? 'name'}'),
      onTap: () => onSort(metric),
      radius: 0,
      tooltip: active
          ? 'Sort ${descending ? 'ascending' : 'descending'}'
          : 'Sort by $name',
      padding: const EdgeInsets.symmetric(vertical: 11),
      child: Row(
        mainAxisAlignment: metric == null
            ? MainAxisAlignment.start
            : MainAxisAlignment.end,
        spacing: 2,
        children: [
          if (active)
            Icon(
              descending ? Icons.arrow_downward : Icons.arrow_upward,
              size: 12,
              color: t.textSecondary,
            ),
          Flexible(
            child: Text(
              name,
              style: theme.ui(t.textMuted, size: 12, weight: FontWeight.w600),
            ),
          ),
        ],
      ),
    );
  }

  Widget _label(BuildContext context, NushiTheme theme, UsageEntry row) {
    final t = theme.t;
    Widget label = Text.rich(
      TextSpan(
        children: [
          TextSpan(text: row.label),
          if (row.parent.isNotEmpty)
            TextSpan(text: ' ${row.parent}', style: theme.ui(t.textMuted)),
        ],
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme
          .ui(row.muted ? t.textMuted : t.text)
          .copyWith(
            fontStyle: row.chatId != null && row.muted
                ? FontStyle.italic
                : null,
          ),
    );
    if (row.tip.isNotEmpty) label = tooltip(context, row.tip, label);
    return Row(
      spacing: 8,
      children: [
        if (row.agent case final a?)
          SizedBox(width: 16, child: Center(child: AgentMark(a))),
        Expanded(child: label),
      ],
    );
  }

  Widget _cell(
    BuildContext context,
    NushiTheme theme,
    UsageEntry row,
    UsageMetric metric,
  ) {
    final t = theme.t;
    final totals = row.totals;
    final cost = metric == UsageMetric.cost;
    final missing = cost && totals.amounts.isEmpty;
    final cached = metric == UsageMetric.cached;
    final value = cost
        ? totals.costLines.join('\n')
        : usageFigure(metric, totals);
    final words = missing ? '${row.label}, cost unknown' : null;
    Widget figure = Text(
      missing ? '—' : value,
      key: missing ? const ValueKey('usage-no-cost') : null,
      semanticsLabel: words,
      textAlign: TextAlign.right,
      style: tabular(
        theme.ui(
          missing ? t.textMuted : t.text,
          weight: !missing && metric == sort ? FontWeight.w600 : null,
        ),
      ),
    );
    if (cost) {
      final note = missing ? 'Cost unknown' : totals.breakdown;
      if (note != null) figure = tooltip(context, note, figure);
    }
    return SizedBox(
      key: cached ? const ValueKey('usage-cached-cell') : null,
      child: cached && totals.cacheReadTokens == 0
          ? null
          : FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerRight,
              child: figure,
            ),
    );
  }
}
