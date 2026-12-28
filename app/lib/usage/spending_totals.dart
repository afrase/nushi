part of 'session_inspector.dart';

/// The time range on Usage belongs to the database. This report reads
/// Deshi's own sessions, including ones started outside Nushi.
class DeshiSpendingSettings extends StatelessWidget {
  const new({required this.daemon, super.key});
  final Daemon daemon;

  Future<void> _open(BuildContext context) async {
    final sums = await daemon.client.getDeshiSpending(
      GetDeshiSpendingRequest(),
    );
    if (!context.mounted) return;
    await showDialog<void>(
      context: context,
      builder: (context) {
        void close() => Navigator.pop(context);
        return nushiDialog(
          'Deshi spending',
          _AllSessions(sums),
          [Button(label: 'Done', kind: ButtonKind.primary, onPressed: close)],
          width: 680,
          onClose: close,
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) => SettingsGroup(
    title: 'Deshi',
    children: [
      SettingsRow(
        'All saved sessions',
        description:
            'Includes command-line sessions and estimates, across all dates.',
        control: Button(
          label: 'View spending',
          onPressed: () => _open(context),
        ),
      ),
    ],
  );
}

class _AllSessions extends StatelessWidget {
  const new(this.sums);
  final GetDeshiSpendingResponse sums;

  @override
  Widget build(BuildContext context) {
    final total = sums.total;
    final theme = NushiTheme.of(context);
    final groups = [
      if (sums.hasActivity())
        _Fold(
          title: 'Skill and tool activity',
          trailing: 'All sessions',
          body: (_) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: _activityRows(sums.activity),
          ),
        ),
      for (final (label, rows) in [
        ('Model providers', sums.providers),
        ('Working folders', sums.folders),
      ])
        if (rows.isNotEmpty) ...[
          Padding(
            padding: const EdgeInsets.only(top: 8, bottom: 4),
            child: Text(label, style: theme.ui(theme.t.textMuted, size: 12)),
          ),
          ..._rows(rows),
        ],
    ];
    return SizedBox(
      height: 540,
      child: ListView.builder(
        itemCount: groups.length + 1,
        itemBuilder: (_, i) => i == 0
            ? _Summary([
                Text(
                  counted(total.requests.toInt(), 'request'),
                  style: theme.ui(theme.t.text, weight: FontWeight.w600),
                ),
                _Figures(total),
                _Note(_timing(total)),
                const _Note(
                  'All dates, including the command line. Each worktree '
                  'has its own folder. Deleted sessions are excluded.',
                ),
              ])
            : groups[i - 1],
      ),
    );
  }

  Iterable<Widget> _rows(Map<String, SessionSpend> rows) {
    double amount(SessionSpend s) => s.reported + s.estimated;
    final sorted = rows.entries.toList()
      ..sort((a, b) {
        final byCost = amount(b.value).compareTo(amount(a.value));
        return byCost != 0 ? byCost : a.key.compareTo(b.key);
      });
    return sorted.map((row) {
      final name = plainName(row.key);
      final total = row.value;
      return _Fold(
        title: name.isEmpty ? 'Unknown' : name,
        trailing: _cost(total),
        note: counted(total.requests.toInt(), 'request'),
        body: (_) => _Summary([
          if (name.isNotEmpty) _Note(name),
          _Figures(total),
          _Note(_timing(total)),
        ]),
      );
    });
  }
}
