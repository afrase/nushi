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
      builder: (context) => _dialog(context, 'Usage of all Deshi chats', [
        Expanded(child: _AllSessions(sums)),
      ]),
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

  static const _whose =
      'In all chats on this computer, those from the command line too. '
      "Deleted chats aren't counted.";

  @override
  Widget build(BuildContext context) {
    final total = sums.total;
    final rows = [
      _Answer(
        total.requests == 0 ? 'Nothing yet' : _amount(total),
        [_whose, ?_unpriced(total)].join(' '),
      ),
      ..._groups('By folder', sums.folders),
      ..._groups('By provider', sums.providers),
      if (sums.hasActivity()) ..._used(sums.activity, 'Tools used'),
    ];
    return ListView.builder(
      itemCount: rows.length,
      itemBuilder: (_, i) => rows[i],
    );
  }

  List<Widget> _groups(String heading, Map<String, SessionSpend> groups) {
    if (groups.isEmpty) return const [];
    final sorted = groups.entries.toList()
      ..sort((a, b) {
        final by = _usd(b.value).compareTo(_usd(a.value));
        return by != 0 ? by : a.key.compareTo(b.key);
      });
    final most = _usd(sorted.first.value);
    return [
      _Heading(heading),
      for (final MapEntry(key: name, value: s) in sorted)
        _Fold(
          key: ValueKey((heading, name)),
          title: name.isEmpty ? 'Unknown' : plainName(name),
          share: most > 0 ? _usd(s) / most : null,
          value: _short(s),
          body: (_) => _Facts([
            ..._figures(s),
            ('Requests to the model', '${s.requests}'),
          ], note: _unpriced(s)),
        ),
    ];
  }
}
