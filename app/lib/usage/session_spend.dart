part of 'session_inspector.dart';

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
    final theme = NushiTheme.of(context);
    final t = theme.t;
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
        LayoutBuilder(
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
        ),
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
