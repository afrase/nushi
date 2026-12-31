import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage.dart';

// Settings › Usage's rows (ADR 0136): a group's rows with a bar to scale,
// a costly chat's row, and an account limit's.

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

  String get costLabel => 'Cost';
  UsageMeasure forRows(Iterable<UsageTotals> rows) => UsageMeasure(
    currency,
    metric: metric,
    cached: cached && rows.any((t) => t.cacheReadTokens > 0),
  );

  /// No amount is not a reported zero.
  double? amount(UsageTotals t) => switch (metric) {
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

/// A row's columns at its end: spend ([measure]'s money, if any), tokens
/// and what was read from the cache (if the span read any; blank for a
/// row that read none), at fixed widths so they line up down a group.
List<Widget> usageColumns(
  BuildContext context,
  UsageTotals t,
  UsageMeasure measure, {
  required String agentWords,
}) {
  final theme = NushiTheme.of(context);
  final tt = theme.t;
  final style = tabular(theme.ui(tt.text, weight: FontWeight.w500));
  final muted = tabular(theme.ui(tt.textMuted, size: 12));
  final spent = t.costLines;
  Widget cost = Text(
    spent.isEmpty ? 'Unknown' : spent.join('\n'),
    key: spent.isEmpty ? const ValueKey('usage-no-cost') : null,
    textAlign: TextAlign.right,
    maxLines: spent.isEmpty ? 1 : spent.length,
    overflow: TextOverflow.ellipsis,
    style: spent.isEmpty ? muted : style,
    semanticsLabel: spent.isEmpty ? '$agentWords, cost unknown' : null,
  );
  if (t.breakdown case final note?) cost = tooltip(context, note, cost);
  return [
    if (measure.showCosts) ...[
      const SizedBox(width: 12),
      SizedBox(width: UsageBarRow.spendWidth, child: cost),
    ],
    const SizedBox(width: 12),
    SizedBox(
      width: UsageBarRow.tokensWidth,
      child: Text(
        tokens(tokensOf(t)),
        textAlign: TextAlign.right,
        maxLines: 1,
        style: measure.costs ? muted : style,
      ),
    ),
    if (measure.cached) ...[
      const SizedBox(width: 12),
      SizedBox(
        key: const ValueKey('usage-cached-cell'),
        width: UsageBarRow.cachedWidth,
        child: t.cacheReadTokens > 0
            ? Text(
                tokens(t.cacheReadTokens.toInt()),
                textAlign: TextAlign.right,
                maxLines: 1,
                style: muted,
              )
            : null,
      ),
    ],
  ];
}

/// The names of [usageColumns]' columns, over a group's rows at the end
/// of its title's line, each over its column.
class UsageColumnsHead extends StatelessWidget {
  const new(this.measure, {super.key});

  final UsageMeasure measure;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.textMuted, size: 11.5);
    Widget head(String name, double width) => SizedBox(
      width: width,
      child: Text(name, textAlign: TextAlign.right, style: style),
    );
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (measure.showCosts) head(measure.costLabel, UsageBarRow.spendWidth),
        const SizedBox(width: 12),
        head('Tokens', UsageBarRow.tokensWidth),
        if (measure.cached) ...[
          const SizedBox(width: 12),
          head('Cached', UsageBarRow.cachedWidth),
        ],
        const SizedBox(width: 14), // the rows' own padding
      ],
    );
  }
}

/// A row of a group's breakdown (by agent, model or project): [lead] (an
/// agent's mark), [label], a bar of its share at [measure]'s scale up to
/// [top], its spend and its tokens. Narrow, the bar goes under the label.
class UsageBarRow extends StatelessWidget {
  const new({
    required this.label,
    required this.totals,
    required this.measure,
    required this.top,
    super.key,
    this.lead,
    this.tip = '',
    this.after = '',
    this.muted = false,
  });

  /// Room for the cost or “Unknown”.
  static const spendWidth = 80.0;

  /// The tokens column's width: "123.4M".
  static const tokensWidth = 56.0;

  /// The cached column's width, a token count as the tokens'.
  static const double cachedWidth = tokensWidth;

  /// The row's width under which the bar goes under the label.
  static const stackBelow = 440.0;

  final String label;
  final UsageTotals totals;
  final UsageMeasure measure;
  final double top;
  final Widget? lead;

  /// The label's tooltip (a project's path).
  final String tip;

  /// Muted words after the label, a space between: a twin project's
  /// parent ("lumen" then "work").
  final String after;

  /// The label in muted text: a name that's no name ("No folder").
  final bool muted;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final amount = measure.amount(totals);
    Widget name = Text.rich(
      TextSpan(
        children: [
          TextSpan(text: label),
          if (after.isNotEmpty)
            TextSpan(text: ' $after', style: theme.ui(t.textMuted)),
        ],
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(muted ? t.textMuted : t.text),
    );
    if (tip.isNotEmpty) name = tooltip(context, tip, name);
    const gap = 5.0;
    final bar = amount == null
        ? null
        : ShareBar(top <= 0 ? 0 : (amount / top).clamp(0.0, 1.0));
    return LayoutBuilder(
      builder: (context, box) {
        final stacked = box.maxWidth < stackBelow;
        return Padding(
          padding: EdgeInsets.symmetric(
            horizontal: 14,
            vertical: stacked ? 8 : 12,
          ),
          child: Row(
            children: [
              if (stacked) ...[
                if (lead case final l?) ...[
                  SizedBox(width: 16, child: Center(child: l)),
                  const SizedBox(width: 10),
                ],
                Expanded(
                  // Keep the row's height and center a name with no track.
                  child: bar == null
                      ? Padding(
                          padding: const EdgeInsets.symmetric(
                            vertical: (gap + ShareBar.height) / 2,
                          ),
                          child: name,
                        )
                      : Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          spacing: gap,
                          children: [name, bar],
                        ),
                ),
              ] else ...[
                // The mark is in the label's share, so every group's bars
                // start at the same place, marked or not.
                Expanded(
                  flex: 4,
                  child: Row(
                    children: [
                      if (lead case final l?) ...[
                        SizedBox(width: 16, child: Center(child: l)),
                        const SizedBox(width: 10),
                      ],
                      Expanded(child: name),
                    ],
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(flex: 5, child: bar ?? const SizedBox.shrink()),
              ],
              ...usageColumns(context, totals, measure, agentWords: label),
            ],
          ),
        );
      },
    );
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

/// A costly chat's row: its agent's mark, its title ("Deleted chat" when
/// it's gone; one line, whole under the pointer), its spend and tokens.
/// [onOpen] opens it (null: it's gone).
class UsageChatRow extends StatelessWidget {
  const new(this.chat, {required this.measure, super.key, this.onOpen});

  final UsageChat chat;
  final UsageMeasure measure;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final gone = chat.title.isEmpty;
    // One line, as a project's row: where the columns leave a narrow page
    // little room the title is cut, and shows whole under the pointer.
    Widget title = Text(
      gone ? 'Deleted chat' : plainName(chat.title),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme
          .ui(gone ? t.textMuted : t.text)
          .copyWith(fontStyle: gone ? FontStyle.italic : null),
    );
    if (!gone) title = tooltip(context, plainName(chat.title), title);
    final row = Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      child: Row(
        children: [
          SizedBox(width: 16, child: Center(child: AgentMark(chat.agent))),
          const SizedBox(width: 10),
          Expanded(child: title),
          ...usageColumns(
            context,
            chat.totals,
            measure,
            agentWords: chat.title,
          ),
        ],
      ),
    );
    return onOpen == null
        ? row
        : Tap(
            key: ValueKey('usage-chat-${chat.chatId}'),
            radius: 0, // the group's corners cut it
            tooltip: 'Open chat',
            onTap: onOpen,
            child: row,
          );
  }
}
