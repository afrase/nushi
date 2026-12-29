part of 'session_inspector.dart';

enum _Order { newest, dearest }

/// What the chat cost, and which messages it went on.
class _Cost extends StatelessWidget {
  const new(this.report, {required this.order, required this.onOrder});
  final InspectSessionResponse report;
  final _Order order;
  final ValueChanged<_Order> onOrder;

  @override
  Widget build(BuildContext context) {
    final turns = report.turns.reversed.toList();
    final most = turns.fold(0.0, (n, t) => max(n, _usd(t.total)));
    if (order == _Order.dearest) {
      final at = {for (final (i, t) in turns.indexed) t: i};
      turns.sort((a, b) {
        final by = _usd(b.total).compareTo(_usd(a.total));
        return by != 0 ? by : at[a]!.compareTo(at[b]!);
      });
    }
    return ListView.builder(
      key: const PageStorageKey('cost'),
      itemCount: turns.length + 1,
      itemBuilder: (_, i) => i == 0
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _total(report),
                if (turns.isNotEmpty)
                  _Heading(
                    'Cost of each message',
                    end: Segmented<_Order>(
                      value: order,
                      segments: const [
                        (_Order.newest, 'Newest'),
                        (_Order.dearest, 'Most expensive'),
                      ],
                      onChanged: onOrder,
                    ),
                  ),
              ],
            )
          : _turn(turns[i - 1], most),
    );
  }

  Widget _total(InspectSessionResponse report) {
    if (report.total.requests == 0) {
      return const _Answer(
        'Nothing yet',
        'Nothing was sent from this chat. What was copied from another chat '
            'counts there.',
      );
    }
    final sources = {for (final t in report.turns) ..._sources(t)};
    final first = msTime(report.turns.first.startedMs.toInt());
    return _Answer(
      _amount(report.total),
      [
        if (first != null) 'Since ${fullTime(first)}.',
        ?_costNote(report.total, sources),
      ].join(' '),
    );
  }

  Widget _turn(TurnSpend turn, double most) {
    final at = msTime(turn.startedMs.toInt());
    final t = turn.total;
    final again = turn.attempts.where((r) => r.retry).length;
    final sources = _sources(turn);
    final compacted = turn.cause == 'compact';
    return _Fold(
      key: ValueKey(turn.turn),
      title: compacted
          ? 'Compacted the chat'
          : turn.title.isNotEmpty
          ? plainName(turn.title)
          : turn.cause.isEmpty
          ? 'Turn ${turn.turn}' // no words, or an older daemon's
          : 'Went on by itself',
      note: [
        if (at != null) fullTime(at),
        if (turn.how != 'done') plainName(turn.how),
        if (turn.rewound) 'rewound',
      ].join(', '),
      share: most > 0 ? _usd(t) / most : null,
      value: _short(t),
      body: (_) => _Facts(
        [
          ..._figures(t),
          if (turn.elapsedMs > 0) ('Time', _time(turn.elapsedMs)),
          ('Model', plainName('${turn.connection}/${turn.model}')),
          (
            'Requests to the model',
            again == 0 ? '${t.requests}' : '${t.requests}, $again tried again',
          ),
        ],
        note: [
          ?_costNote(t, sources),
          if (turn.rewound && _usd(t) > 0)
            'This turn still counts after a rewind.',
        ].join(' '),
      ),
    );
  }
}

Set<String> _sources(TurnSpend turn) => {
  for (final r in turn.attempts)
    if (r.priceSource.isNotEmpty) r.priceSource,
};

/// The counts distinguish estimates and reported costs even at zero.
bool _estimated(SessionSpend s) => s.estimatedRequests > 0 || s.estimated > 0;

/// What the cost includes and which requests it leaves out.
String? _costNote(SessionSpend s, [Set<String> sources = const {}]) {
  final parts = [?_sourceWords(s, sources), ?_unpriced(s)];
  return parts.isEmpty ? null : parts.join(' ');
}

/// A mixed total shows both amounts. The all-sessions report doesn't
/// include the individual price sources.
String? _sourceWords(SessionSpend s, Set<String> sources) {
  if (!_estimated(s)) {
    return sources.contains('server') ? 'Reported by the provider.' : null;
  }
  if (s.reported > 0 ||
      s.estimatedRequests > 0 &&
          s.requests > s.estimatedRequests + s.unpriced) {
    return '${costBreakdown(money(s.reported, 'USD'), s.estimated)}.';
  }
  return switch (sources.toList()) {
    [] => '$estimatedApiCost.',
    ['listed'] => "$estimatedApiCost from the provider's prices.",
    ['user'] => '$estimatedApiCost from the prices you set.',
    ['catalog'] => '$estimatedApiCost from public prices.',
    _ => '$estimatedApiCost from more than one price list.',
  };
}

double _usd(SessionSpend s) => s.reported + s.estimated;

bool _priced(SessionSpend s) => s.requests > s.unpriced;

/// The requests without a price. Those that failed or still run are missing
/// their tokens instead, and count as unpriced too.
int _noPrice(SessionSpend s) => max(0, (s.unpriced - s.missing).toInt());

/// What is missing from a sum; null if nothing is.
String? _unpriced(SessionSpend s) {
  if (s.unpriced == 0) return null;
  final noPrice = _noPrice(s);
  if (!_priced(s)) {
    return noPrice > 0
        ? 'No price was known when it was sent.'
        : 'The provider reported no tokens.';
  }
  final missing = s.missing.toInt();
  return [
    if (noPrice > 0) '${counted(noPrice, 'request')} had no known price.',
    if (missing > 0) '${counted(missing, 'request')} reported no tokens.',
  ].join(' ');
}

String _short(SessionSpend s) => s.requests == 0
    ? ''
    : _priced(s)
    ? money(_usd(s), 'USD', estimated: _estimated(s))
    : _noPrice(s) > 0
    ? 'No price'
    : 'Unknown';

String _amount(SessionSpend s) => !_priced(s)
    ? 'Cost unknown'
    : _estimated(s)
    ? _short(s)
    : _usd(s) > 0 && _usd(s) < 0.01
    ? r'Less than $0.01'
    : _noPrice(s) > 0
    ? 'About ${money(_usd(s), 'USD')}'
    : money(_usd(s), 'USD');

/// Token counts. Input is without the cache, output with the thinking.
List<(String, String)> _figures(SessionSpend s) => s.requests == 0
    ? const []
    : s.requests == s.missing
    ? [('Tokens', 'Not reported')]
    : [
        ('Read again from the cache', _tokens(s.cacheRead)),
        ('New to the model', _tokens(s.input + s.cacheWrite)),
        ('Written by the model', _tokens(s.output)),
      ];
