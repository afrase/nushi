part of 'session_inspector.dart';

enum _Order { newest, dearest }

/// What the chat cost, and which messages it went on.
class _Cost extends StatefulWidget {
  const new(this.report, {super.key});
  final InspectSessionResponse report;

  @override
  State<_Cost> createState() => _CostState();
}

class _CostState extends State<_Cost> {
  _Order _order = _Order.newest;

  @override
  Widget build(BuildContext context) {
    final report = widget.report;
    final turns = report.turns.reversed.toList();
    final most = turns.fold(0.0, (n, t) => max(n, _usd(t.total)));
    if (_order == _Order.dearest) {
      final at = {for (final (i, t) in turns.indexed) t: i};
      turns.sort((a, b) {
        final by = _usd(b.total).compareTo(_usd(a.total));
        return by != 0 ? by : at[a]!.compareTo(at[b]!);
      });
    }
    return ListView.builder(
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
                      value: _order,
                      segments: const [
                        (_Order.newest, 'Newest'),
                        (_Order.dearest, 'Most expensive'),
                      ],
                      onChanged: (v) => setState(() => _order = v),
                    ),
                  ),
              ],
            )
          : _turn(turns[i - 1], most),
    );
  }

  Widget _total(InspectSessionResponse report) {
    if (report.turns.isEmpty) {
      return const _Answer('Nothing yet', 'This chat has sent no messages.');
    }
    final sources = {for (final t in report.turns) ..._sources(t)};
    final first = msTime(report.turns.first.startedMs.toInt());
    return _Answer(
      _amount(report.total),
      [
        if (first != null) 'Since ${fullTime(first)}.',
        ?_sourceWords(sources),
        ?_unpriced(report.total),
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
          ? 'Message without text'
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
          ?_sourceWords(sources),
          ?_unpriced(t),
          if (turn.rewound) 'You rewound this, but it was paid for.',
        ].join(' '),
      ),
    );
  }
}

Set<String> _sources(TurnSpend turn) => {
  for (final r in turn.attempts)
    if (r.priceSource.isNotEmpty) r.priceSource,
};

/// Where the sum comes from; null if there is none.
String? _sourceWords(Set<String> sources) => switch (sources.toList()) {
  [] => null,
  ['server'] => 'Reported by the provider.',
  ['listed'] => "Estimated from the provider's prices.",
  ['user'] => 'Estimated from the prices you set.',
  ['catalog'] => 'Estimated from public prices.',
  final all when all.contains('server') =>
    'Partly reported by the provider, partly estimated.',
  _ => 'Estimated from more than one price list.',
};

double _usd(SessionSpend s) => s.reported + s.estimated;

bool _priced(SessionSpend s) => s.requests > s.unpriced;

/// What is missing from a sum; null if nothing is.
String? _unpriced(SessionSpend s) => s.unpriced == 0
    ? null
    : _priced(s)
    ? '${counted(s.unpriced.toInt(), 'request')} had no known price and '
          "${s.unpriced == 1 ? "isn't" : "aren't"} counted."
    : 'No price was known when it was sent.';

String _short(SessionSpend s) => s.requests == 0
    ? ''
    : _priced(s)
    ? money(_usd(s), 'USD')
    : 'No price';

String _amount(SessionSpend s) => !_priced(s)
    ? 'Cost unknown'
    : _usd(s) > 0 && _usd(s) < 0.01
    ? r'Less than $0.01'
    : s.estimated > 0 || s.unpriced > 0
    ? 'About ${money(_usd(s), 'USD')}'
    : money(_usd(s), 'USD');

/// The three things that are paid for. Input is without the cache, and
/// output with the thinking.
List<(String, String)> _figures(SessionSpend s) => s.requests == s.missing
    ? [('Tokens', 'Not reported')]
    : [
        ('Read again from the cache', _tokens(s.cacheRead)),
        ('New to the model', _tokens(s.input + s.cacheWrite)),
        ('Written by the model', _tokens(s.output)),
      ];
