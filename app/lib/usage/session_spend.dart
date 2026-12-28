part of 'session_inspector.dart';

/// Session, provider, turn and request figures use the same conventions.
/// Unpriced attempts are counted even when other costs are known.
class _Spending extends StatelessWidget {
  const new(this.report, {super.key});
  final InspectSessionResponse report;

  @override
  Widget build(BuildContext context) {
    final total = report.total;
    final turns = report.turns.reversed.toList();
    final providers = report.providers.keys.toList()..sort();
    final theme = NushiTheme.of(context);
    return ListView.builder(
      itemCount: turns.length + 1,
      itemBuilder: (context, index) {
        if (index == 0) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _Summary([
                Text(
                  '${counted(turns.length, "turn")}, '
                  '${counted(total.requests.toInt(), "request")}',
                  style: theme.ui(theme.t.text, weight: FontWeight.w600),
                ),
                _Figures(total),
                _Note(_timing(total)),
              ]),
              if (providers.isNotEmpty) ...[
                Text(
                  'Model providers',
                  style: theme.ui(theme.t.textMuted, size: 12),
                ),
                for (final name in providers)
                  _Fold(
                    title: plainName(name),
                    trailing: _cost(report.providers[name]!),
                    note: counted(
                      report.providers[name]!.requests.toInt(),
                      'request',
                    ),
                    body: (_) => _Figures(report.providers[name]!),
                  ),
                const SizedBox(height: 12),
              ],
              if (turns.isEmpty)
                const _Note('No turns in this session yet.')
              else
                Text(
                  'Turns, newest first',
                  style: theme.ui(theme.t.textMuted, size: 12),
                ),
            ],
          );
        }
        final turn = turns[index - 1];
        final at = msTime(turn.startedMs.toInt());
        final label = [
          'Turn ${turn.turn}',
          if (turn.cause == 'compact')
            'compaction'
          else if (turn.cause.isNotEmpty)
            'background',
          if (turn.rewound) 'rewound',
          if (turn.how != 'done') plainName(turn.how),
        ].join(', ');
        return _Fold(
          title: label,
          trailing: _cost(turn.total),
          note: [
            if (at != null) dateTime(at),
            plainName('${turn.connection}/${turn.model}'),
            counted(turn.attempts.length, 'request'),
            if (turn.elapsedMs > 0) _duration(turn.elapsedMs),
          ].join(', '),
          body: (_) => _Summary([
            _Figures(turn.total),
            _Note(_timing(turn.total)),
            if (turn.rewound)
              const _Note('Rewinding kept the cost of this turn.'),
            for (final request in turn.attempts) _Request(request),
          ]),
        );
      },
    );
  }
}

class _Request extends StatelessWidget {
  const new(this.request);
  final RequestSpend request;

  @override
  Widget build(BuildContext context) {
    final r = request;
    final t = r.total;
    final status = switch (r.status) {
      'reply' || 'compact' => '',
      'void' => 'no reply',
      'cut' => 'interrupted',
      _ => plainName(r.status),
    };
    final source = switch (r.priceSource) {
      'catalog' => 'Estimated from catalog rates',
      'user' => 'Estimated from configured rates',
      'server' => 'Reported by provider',
      _ => 'No price available',
    };
    return _Fold(
      title: [
        'Request ${r.request}',
        if (r.retry) 'retry',
        if (r.rewound) 'rewound',
        if (r.purpose == 'compact') 'compaction',
        if (status.isNotEmpty) status,
      ].join(', '),
      note: '${_duration(t.modelMs)}, ${_number(r.bytes)} bytes sent',
      trailing: _cost(t),
      body: (_) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 8,
        children: [
          _Note(source),
          if (t.missing > 0)
            const _Note('No token counts reported.')
          else
            _Figures(t),
        ],
      ),
    );
  }
}

String _duration(Int64 ms) =>
    ms < 1000 ? '${ms}ms' : '${(ms.toInt() / 1000).toStringAsFixed(2)}s';

String _timing(SessionSpend s) =>
    'Model ${_duration(s.modelMs)}, Bash ${_duration(s.shellMs)}, '
    'MCP ${_duration(s.mcpMs)}';

String _usd(double n) =>
    n > 0 && n < 0.0001 ? r'<$0.0001' : '\$${n.toStringAsFixed(4)}';

String _cost(SessionSpend s) {
  if (s.requests == 0 || s.requests == s.unpriced) return 'Cost unknown';
  return [
    if (s.requests > s.unpriced + s.estimatedRequests) _usd(s.reported),
    if (s.estimatedRequests > 0) '${_usd(s.estimated)} est.',
    if (s.unpriced > 0) 'partial',
  ].join(', ');
}

/// Input excludes the cache. Reasoning already contributes to output.
class _Figures extends StatelessWidget {
  const new(this.total);
  final SessionSpend total;
  @override
  Widget build(BuildContext context) {
    final s = total;
    final hit = cachedShare(
      UsageTotals(
        inputTokens: s.input,
        cacheReadTokens: s.cacheRead,
        cacheWriteTokens: s.cacheWrite,
      ),
    );
    final cells = [
      ('Input', _number(s.input)),
      ('Output', _number(s.output)),
      ('Cache read', _number(s.cacheRead)),
      ('Cache write', _number(s.cacheWrite)),
      ('Reasoning', s.reasoning > 0 ? _number(s.reasoning) : 'Unknown'),
      (
        'Cache hit rate',
        s.input + s.cacheRead + s.cacheWrite > 0 ? hit : 'Unknown',
      ),
      (
        'Reported',
        s.requests > s.unpriced + s.estimatedRequests
            ? _usd(s.reported)
            : 'Unknown',
      ),
      ('Estimated', s.estimatedRequests > 0 ? _usd(s.estimated) : 'None'),
    ];
    if (s.requests == 0) return const _Note('No model requests.');
    if (s.requests == s.missing) {
      return const _Note('No token counts reported.');
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 10,
      children: [
        _Metrics(cells),
        const _Note(
          'Input excludes cache reads and writes. Output includes reasoning.',
        ),
        if (s.missing > 0)
          _Note('No counts for ${counted(s.missing.toInt(), "request")}.'),
        if (s.unpriced > 0 && s.unpriced < s.requests)
          _Note('${counted(s.unpriced.toInt(), "request")} without a price.'),
      ],
    );
  }
}

class _Metrics extends StatelessWidget {
  const new(this.cells);
  final List<(String, String)> cells;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return LayoutBuilder(
      builder: (context, box) {
        final across = box.maxWidth >= 460 ? 4 : 2;
        return Wrap(
          runSpacing: 12,
          children: [
            for (final (name, value) in cells)
              SizedBox(
                width: box.maxWidth / across,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 2,
                  children: [
                    Text(name, style: theme.ui(t.textMuted, size: 12)),
                    Text(
                      value,
                      style: theme.ui(
                        t.text,
                        size: 14,
                        weight: FontWeight.w600,
                      ),
                    ),
                  ],
                ),
              ),
          ],
        );
      },
    );
  }
}
