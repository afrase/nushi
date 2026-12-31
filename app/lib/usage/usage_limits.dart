import 'dart:math';

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_rows.dart';

// Settings › Usage's account limits (ADR 0136): only what an agent
// reported of itself, as last seen, never shown as live.

/// A snapshot, independent of the chart's date range. A reset makes a
/// report historical, not evidence that the limit is clear again.
bool _expired(UsageLimit limit, DateTime now) =>
    limit.resetsAt > 0 && limit.resetsAt.toInt() <= now.millisecondsSinceEpoch;

UsageLimit? _warning(List<UsageLimit> limits, DateTime now) {
  UsageLimit? warning;
  for (final limit in limits) {
    if (_expired(limit, now)) continue;
    if (limit.status == 'rejected') return limit;
    if (limit.status == 'allowed_warning') warning ??= limit;
  }
  return warning;
}

class UsageLimits extends StatefulWidget {
  const new(this.limits, {super.key});

  final List<UsageLimit> limits;
  @override
  State<UsageLimits> createState() => _UsageLimitsState();
}

class _UsageLimitsState extends State<UsageLimits> {
  bool? _open;

  @override
  void didUpdateWidget(UsageLimits old) {
    super.didUpdateWidget(old);
    final now = clock();
    final alert = _warning(widget.limits, now);
    if (alert != null && alert != _warning(old.limits, now)) _open = true;
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    // Only advance the ages and expire old snapshots. No network timer.
    listenable: minuteClock,
    builder: (context, _) {
      final theme = NushiTheme.of(context);
      final t = theme.t;
      final now = clock();
      final limits = widget.limits;
      final agents = {for (final l in limits) l.agent};
      final alert = _warning(limits, now);
      final open = _open ?? alert != null;
      final latest = limits.map((l) => l.seen.toInt()).reduce(max);
      final summary = switch (alert?.status) {
        'allowed_warning' => '${agentTitle(alert!.agent)} near limit',
        'rejected' => '${agentTitle(alert!.agent)} limit reached',
        _ when limits.every((l) => _expired(l, now)) => 'Out of date',
        _ when latest > 0 => 'Last report ${agoAt(latest, now)}',
        _ => 'Report time unknown',
      };
      final ink = switch (alert?.status) {
        'allowed_warning' => t.needs,
        'rejected' => t.crashed,
        _ => t.textMuted,
      };
      return SettingsGroup(
        key: const ValueKey('usage-limits'),
        children: [
          Semantics(
            expanded: open,
            child: Tap(
              radius: 0,
              onTap: () => setState(() => _open = !open),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 15),
              child: Row(
                spacing: 8,
                children: [
                  Icon(Icons.speed_outlined, size: 18, color: t.textSecondary),
                  Text(
                    'Account limits',
                    style: theme.ui(t.text, weight: FontWeight.w600),
                  ),
                  Expanded(
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.end,
                      spacing: 6,
                      children: [
                        if (agents.length <= 3)
                          for (final agent in agents)
                            AgentMark(agent, size: 14),
                        Flexible(
                          child: Text(
                            summary,
                            textAlign: TextAlign.right,
                            style: theme.ui(ink, size: 12),
                          ),
                        ),
                      ],
                    ),
                  ),
                  Icon(
                    open ? Icons.expand_less : Icons.expand_more,
                    size: 18,
                    color: t.textSecondary,
                  ),
                ],
              ),
            ),
          ),
          if (open)
            for (final limit in limits) _LimitRow(limit, now),
        ],
      );
    },
  );
}

/// The name of a limit's window as the agent names it ("five_hour").
String limitName(String kind) => switch (kind) {
  'five_hour' => '5-hour',
  'seven_day' => 'Weekly',
  'seven_day_opus' => 'Weekly, Opus',
  'seven_day_sonnet' => 'Weekly, Sonnet',
  'overage' => 'Extra usage',
  '' => 'Limit',
  _ => capital(kind.replaceAll('_', ' ')),
};

/// When a limit resets, seen from [now]: "Resets in 1h 05m" within a day,
/// else its date and time; "Reset Oct 29, 2026, 9:00 AM" once past, as
/// nothing newer was seen since; '' unknown.
String resetWords(int ms, DateTime now) {
  if (ms == 0) return '';
  final at = DateTime.fromMillisecondsSinceEpoch(ms);
  final left = at.difference(now);
  if (left <= Duration.zero) return 'Reset ${fullTime(at)}';
  if (left.inHours < 24) {
    final m = left.inMinutes % 60;
    return left.inHours == 0
        ? 'Resets in ${max(m, 1)}m'
        : 'Resets in ${left.inHours}h ${two(m)}m';
  }
  return 'Resets ${fullTime(at)}';
}

/// Keep the status and its age together, even for reports that omit
/// a percentage, a window name or a reset time.
class _LimitRow extends StatelessWidget {
  const new(this.limit, this.now);
  final UsageLimit limit;
  final DateTime now;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final expired = _expired(limit, now);
    final (word, ink) = switch (limit.status) {
      _ when expired => ('Out of date', t.textMuted),
      'allowed' => ('Within limit', t.textSecondary),
      'allowed_warning' => ('Near limit', t.needs),
      'rejected' => ('Limit reached', t.crashed),
      '' => ('Unknown', t.textMuted),
      final s => (capital(s.replaceAll('_', ' ')), t.textMuted),
    };
    final style = theme.ui(t.textMuted, size: 12);
    final seen = limit.seen.toInt();
    final name = '${agentTitle(limit.agent)} ${limitName(limit.kind)}';
    final title = Row(
      spacing: 8,
      children: [
        AgentMark(limit.agent, size: 15),
        Expanded(child: Text(name, style: theme.ui(t.text, size: 13))),
      ],
    );
    final reset = resetWords(limit.resetsAt.toInt(), now);
    final age = seen == 0
        ? Text('Report time unknown', style: style)
        : tooltip(
            context,
            'Reported ${fullTime(DateTime.fromMillisecondsSinceEpoch(seen))}',
            Text(agoAt(seen, now), style: style),
          );
    final status = Text(
      word,
      key: ValueKey('usage-limit-${limit.agent}-${limit.kind}'),
      style: theme.ui(ink, size: 13),
    );
    final used = !expired && limit.hasUtilization()
        ? Text(
            '${(limit.utilization * 100).round()}% used',
            textAlign: TextAlign.right,
            style: tabular(theme.ui(t.text, size: 13, weight: FontWeight.w600)),
          )
        : null;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: LayoutBuilder(
        builder: (context, box) {
          if (box.maxWidth < 640) {
            return Column(
              spacing: 6,
              children: [
                Row(
                  spacing: 10,
                  children: [
                    Expanded(child: title),
                    status,
                    ?used,
                  ],
                ),
                Row(
                  spacing: 8,
                  children: [
                    Expanded(child: Text(reset, style: style)),
                    age,
                  ],
                ),
              ],
            );
          }
          return Row(
            spacing: 10,
            children: [
              Expanded(flex: 4, child: title),
              Expanded(flex: 3, child: status),
              Expanded(flex: 5, child: Text(reset, style: style)),
              SizedBox(width: 78, child: age),
              SizedBox(width: 76, child: used),
            ],
          );
        },
      ),
    );
  }
}
