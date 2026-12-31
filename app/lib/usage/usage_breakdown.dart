import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/sidebar/sidebar_groups.dart' show twinParents;
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_rows.dart';

enum _Group {
  agents('Agent'),
  models('Model'),
  projects('Project'),
  chats('Chat');

  new(this.label);
  final String label;
}

/// All four views reuse the same GetUsage response. The daemon chooses
/// the shortlist of chats, so only those can be reordered here (ADR 0136).
class UsageBreakdown extends StatefulWidget {
  const new({
    required this.report,
    required this.daemon,
    required this.measure,
    super.key,
  });
  final GetUsageResponse report;
  final Daemon daemon;
  final UsageMeasure measure;
  @override
  State<UsageBreakdown> createState() => _UsageBreakdownState();
}

class _UsageBreakdownState extends State<UsageBreakdown> {
  _Group _group = _Group.agents;
  late UsageMetric? _sort = widget.measure.metric; // null sorts by name
  bool _descending = true;

  @override
  void didUpdateWidget(UsageBreakdown old) {
    super.didUpdateWidget(old);
    if (old.measure.metric != widget.measure.metric ||
        !identical(old.report, widget.report)) {
      _sort = widget.measure.metric;
      _descending = true;
    }
  }

  List<UsageEntry> _entries() {
    final r = widget.report;
    final d = widget.daemon;
    switch (_group) {
      case _Group.agents:
        return [
          for (final g in r.agents)
            UsageEntry(agentTitle(g.key), g.totals, agent: g.key),
        ];
      case _Group.models:
        return [
          for (final g in r.models)
            UsageEntry(
              g.key.isEmpty ? 'Not named' : plainName(g.key),
              g.totals,
              tip: plainName(g.key),
              muted: g.key.isEmpty,
            ),
        ];
      case _Group.projects:
        final twins = twinParents([for (final f in r.folders) f.key]);
        return [
          for (final f in r.folders)
            UsageEntry(
              f.key.isEmpty ? 'No folder' : folderParts(f.key).$1,
              f.totals,
              parent: twins[f.key] ?? '',
              tip: f.key.isEmpty ? '' : tildePath(f.key),
              muted: f.key.isEmpty,
            ),
        ];
      case _Group.chats:
        return [
          for (final c in r.chats)
            // Assistant history belongs only in its own view (ADR 0168).
            if (!d.isAssistantChat(c.chatId))
              UsageEntry(
                c.title.isEmpty ? 'Deleted chat' : plainName(c.title),
                c.totals,
                agent: c.agent,
                tip: plainName(c.title),
                muted: c.title.isEmpty,
                chatId: c.chatId,
                onOpen: d.chats.containsKey(c.chatId)
                    ? () => d.select(c.chatId)
                    : null,
              ),
        ];
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final entries = _entries();
    final measure = widget.measure.forRows(entries.map((e) => e.totals));
    final sort = _sort == null || measure.columns.contains(_sort)
        ? _sort
        : UsageMetric.tokens;
    entries.sort((a, b) {
      int order;
      if (sort == null) {
        order = a.label.toLowerCase().compareTo(b.label.toLowerCase());
      } else {
        final x = measure.amount(a.totals, by: sort);
        final y = measure.amount(b.totals, by: sort);
        // Unpriced rows always follow known amounts, including zero.
        if ((x == null) != (y == null)) return x == null ? 1 : -1;
        order = (x ?? 0).compareTo(y ?? 0);
      }
      if (order != 0) return _descending ? -order : order;
      return tokensOf(b.totals).compareTo(tokensOf(a.totals));
    });
    void order(UsageMetric? metric) => setState(() {
      _descending = metric == sort ? !_descending : metric != null;
      _sort = metric;
    });
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 8,
          runSpacing: 8,
          children: [
            Text(
              'Breakdown',
              style: theme.ui(theme.t.text, size: 15, weight: FontWeight.w600),
            ),
            Segmented(
              value: _group,
              segments: [
                for (final group in _Group.values) (group, '${group.label}s'),
              ],
              onChanged: (group) => setState(() => _group = group),
            ),
          ],
        ),
        SettingsGroup(
          empty: 'No ${_group.name} to show',
          footer: _group == _Group.chats
              ? const Text(
                  'Up to 20 chats, chosen by cost and then tokens. '
                  'Sorting reorders this list.',
                )
              : null,
          children: [
            if (entries.isNotEmpty)
              for (final entry in <UsageEntry?>[null, ...entries])
                UsageTableRow(
                  measure: measure,
                  sort: sort,
                  descending: _descending,
                  heading: _group.label,
                  onSort: order,
                  entry: entry,
                ),
          ],
        ),
      ],
    );
  }
}
