import 'dart:math';

import 'package:fixnum/fixnum.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/account_limits.dart';
import 'package:nushi/usage/usage_rows.dart';

/// A warning's identity excludes the report time and percentage: a refresh
/// of the same warning shouldn't reopen a group the user closed.
typedef _Alert = ({
  String agent,
  String id,
  String window,
  LimitStanding standing,
});

_Alert? _warning(List<AccountLimits> agents, DateTime now) {
  _Alert? warning;
  for (final agent in agents) {
    for (final l in agent.limits) {
      final standing = l.at(now);
      final alert = (
        agent: agent.agent,
        id: l.id,
        window: l.window,
        standing: standing,
      );
      if (standing == LimitStanding.reached) return alert;
      if (standing == LimitStanding.near) warning ??= alert;
    }
  }
  return warning;
}

/// Why there isn't a newer report. A login without a plan has no row.
String? _note(AccountLimits agent) {
  if (agent.refreshing) return agent.limits.isEmpty ? 'Checking…' : null;
  return switch (agent.state) {
    AccountLimitsState.ACCOUNT_LIMITS_STATE_SIGNED_OUT => 'Signed out',
    AccountLimitsState.ACCOUNT_LIMITS_STATE_NO_CHAT => 'No chat awake',
    AccountLimitsState.ACCOUNT_LIMITS_STATE_UNSUPPORTED =>
      'CLI doesn’t support limit checks',
    AccountLimitsState.ACCOUNT_LIMITS_STATE_FAILED => "Couldn't check limits",
    _ => null,
  };
}

/// The latest reports, independent of the selected date range (ADR 0183).
class UsageLimits extends StatefulWidget {
  const new(this.agents, {super.key});

  /// Before API 209 the usage report carried only a status and reset time.
  factory legacy(List<UsageLimit> limits) => UsageLimits([
    for (final agent in {for (final l in limits) l.agent})
      AccountLimits(
        agent: agent,
        limits: [
          for (final l in limits.where((l) => l.agent == agent))
            AccountLimit(
              window: l.kind,
              seen: l.seen,
              staleAt: Int64.MAX_VALUE,
              resetsAt: l.resetsAt,
              utilization: l.hasUtilization() ? l.utilization : null,
              level: switch (l.status) {
                'allowed' => AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_OK,
                'allowed_warning' => AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_NEAR,
                'rejected' => AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_REACHED,
                _ => AccountLimitLevel.ACCOUNT_LIMIT_LEVEL_UNSPECIFIED,
              },
            ),
        ],
      ),
  ]);

  final List<AccountLimits> agents;
  @override
  State<UsageLimits> createState() => _UsageLimitsState();
}

class _UsageLimitsState extends State<UsageLimits> {
  bool? _open;

  @override
  void didUpdateWidget(UsageLimits old) {
    super.didUpdateWidget(old);
    final now = clock();
    final alert = _warning(widget.agents, now);
    if (alert != null && alert != _warning(old.agents, now)) _open = true;
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: minuteClock,
    builder: (context, _) {
      final theme = NushiTheme.of(context);
      final t = theme.t;
      final now = clock();
      final agents = widget.agents
          .where((a) => a.limits.isNotEmpty || _note(a) != null)
          .toList();
      if (agents.isEmpty) return const SizedBox.shrink();
      final limits = agents.expand((a) => a.limits);
      final alert = _warning(agents, now);
      final open = _open ?? alert != null;
      final latest = limits.map((l) => l.seen.toInt()).fold(0, max);
      final summary = switch (alert?.standing) {
        LimitStanding.near => '${agentTitle(alert!.agent)} near limit',
        LimitStanding.reached => '${agentTitle(alert!.agent)} limit reached',
        _ when limits.isEmpty =>
          agents.length == 1 ? _note(agents.single)! : 'No reports',
        _ when limits.every((l) => _outdated(l.at(now))) => 'Out of date',
        _ when latest > 0 => 'Last report ${agoAt(latest, now)}',
        _ => 'Report time unknown',
      };
      final ink = switch (alert?.standing) {
        LimitStanding.near => t.needs,
        LimitStanding.reached => t.crashed,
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
                            AgentMark(agent.agent, size: 14),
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
            for (final agent in agents) ...[
              for (final limit in agent.limits)
                _LimitRow(agent.agent, limit, now),
              if (_note(agent) case final note?)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 12,
                  ),
                  child: Row(
                    spacing: 8,
                    children: [
                      AgentMark(agent.agent, size: 15),
                      Text(
                        agentTitle(agent.agent),
                        style: theme.ui(t.text, size: 13),
                      ),
                      Expanded(
                        child: Text(
                          note,
                          textAlign: TextAlign.right,
                          style: theme.ui(t.textMuted, size: 12),
                        ),
                      ),
                    ],
                  ),
                ),
            ],
        ],
      );
    },
  );
}

bool _outdated(LimitStanding standing) =>
    standing == LimitStanding.stale || standing == LimitStanding.over;

/// Prefer the actual duration over vendor labels like "primary".
String _label(AccountLimit limit) {
  final window = switch (limit.windowMinutes.toInt()) {
    10080 => 'Weekly',
    final m when m > 0 && m % 1440 == 0 => '${m ~/ 1440}-day',
    final m when m > 0 && m % 60 == 0 => '${m ~/ 60}-hour',
    final m when m > 0 => '$m-minute',
    _ => limitName(limit.window),
  };
  if (limit.name.isEmpty || window.endsWith(', ${limit.name}')) return window;
  if (limit.window.isEmpty && limit.windowMinutes == 0) return limit.name;
  return '$window, ${limit.name}';
}

/// The name of a limit's window as the agent names it ("five_hour").
String limitName(String kind) => switch (kind) {
  'five_hour' => '5-hour',
  'seven_day' => 'Weekly',
  'seven_day_opus' => 'Weekly, Opus',
  'seven_day_sonnet' => 'Weekly, Sonnet',
  'individual' => 'Spending limit',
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
  const new(this.agent, this.limit, this.now);
  final String agent;
  final AccountLimit limit;
  final DateTime now;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final standing = limit.at(now);
    final (word, ink) = switch (standing) {
      LimitStanding.stale || LimitStanding.over => ('Out of date', t.textMuted),
      LimitStanding.ok => ('Within limit', t.textSecondary),
      LimitStanding.near => ('Near limit', t.needs),
      LimitStanding.reached => ('Limit reached', t.crashed),
      LimitStanding.unknown => ('Unknown', t.textMuted),
    };
    final style = theme.ui(t.textMuted, size: 12);
    final seen = limit.seen.toInt();
    final name = '${agentTitle(agent)} ${_label(limit)}';
    final title = Row(
      spacing: 8,
      children: [
        AgentMark(agent, size: 15),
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
      key: ValueKey((agent, limit.id, limit.window)),
      style: theme.ui(ink, size: 13),
    );
    final used = !_outdated(standing) && limit.hasUtilization()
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
