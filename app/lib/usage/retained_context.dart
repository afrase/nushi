part of 'session_inspector.dart';

/// Browse the retained context, or the snapshots bracketing a summary.
class _Retained extends StatelessWidget {
  const new({
    required this.snapshot,
    required this.current,
    required this.read,
    required this.load,
    required this.back,
    super.key,
  });
  final InspectSessionResponse snapshot;
  final InspectSessionResponse current;
  final _Read read;
  final Future<void> Function(Int64) load;
  final VoidCallback back;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final s = snapshot;
    final parts = <String, List<int>>{};
    final counts = <String, Int64>{};
    for (final (i, p) in s.sections.indexed) {
      (parts[p.kind] ??= []).add(i);
      counts[p.kind] = (counts[p.kind] ?? Int64.ZERO) + p.tokens;
    }
    final kinds = parts.keys.toList()
      ..sort((a, b) => counts[b]!.compareTo(counts[a]!));
    final remaining = s.compactAt - s.tokens;
    final room = remaining >= 0
        ? '${_number(remaining)} remaining.'
        : 'Above threshold.';
    final window = s.window > 0 ? ' of ${_number(s.window)}' : '';
    final before = current.compactions
        .where((c) => c.record - 1 == s.at)
        .isNotEmpty;
    final past = !identical(s, current);
    return ListView(
      children: [
        _Summary([
          if (past)
            Row(
              children: [
                Expanded(
                  child: Text(
                    before ? 'Before compaction' : 'After compaction',
                    style: theme.ui(theme.t.accentInk, weight: FontWeight.w600),
                  ),
                ),
                Button(label: 'Current context', onPressed: back),
              ],
            ),
          Text(
            '${_number(s.tokens)}$window tokens',
            style: theme.ui(theme.t.text, size: 15, weight: FontWeight.w600),
          ),
          if (s.window > 0) _Bar(s.tokens.toDouble() / s.window.toDouble()),
          if (s.compactAt > 0)
            _Note(
              'Auto-compact after ${_number(s.compactAt)} tokens. '
              '$room',
            )
          else
            const _Note('Window and auto-compact threshold unknown.'),
          const _Note(
            'Section counts are estimates. Open a section '
            'to see its sources and retained text.',
          ),
        ]),
        if (current.compactions.isNotEmpty)
          _Fold(
            title: 'Compactions',
            trailing: '${current.compactions.length}',
            body: (_) => Column(
              children: [
                for (final c in current.compactions.reversed)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: Row(
                      spacing: 8,
                      children: [
                        Expanded(
                          child: Text(
                            'Record ${c.record}, ${_number(c.before)} to '
                            '${_number(c.after)} tokens',
                            style: theme.ui(theme.t.textSecondary, size: 12),
                          ),
                        ),
                        Button(
                          label: 'Before',
                          onPressed: () => load(c.record - 1),
                        ),
                        Button(label: 'After', onPressed: () => load(c.record)),
                      ],
                    ),
                  ),
              ],
            ),
          ),
        for (final k in kinds)
          _Fold(
            title: k,
            trailing: '${_number(counts[k]!)} tokens',
            share: s.tokens > 0
                ? counts[k]!.toDouble() / s.tokens.toDouble()
                : 0,
            body: (_) => Column(
              children: [
                for (final i in parts[k]!)
                  _Source(
                    part: s.sections[i],
                    index: i + 1,
                    at: s.at,
                    read: read,
                  ),
              ],
            ),
          ),
      ],
    );
  }
}

class _Source extends StatelessWidget {
  const new({
    required this.part,
    required this.index,
    required this.at,
    required this.read,
  });
  final ContextSection part;
  final int index;
  final Int64 at;
  final _Read read;

  Future<void> _show(BuildContext context) async {
    final first = await read(at: at, section: index);
    if (!context.mounted) return;
    await showDialog<void>(
      context: context,
      builder: (_) => _Content(
        part: part,
        initial: first,
        more: (offset) => read(at: at, section: index, offset: offset),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final source = plainName(part.source);
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        spacing: 10,
        children: [
          Expanded(
            child: Text(
              [
                if (source.isNotEmpty) source,
                'Record ${part.record}',
              ].join(', '),
              style: theme.ui(theme.t.textSecondary, size: 12),
            ),
          ),
          _Note('${_number(part.tokens)} tokens'),
          if (part.hasContent)
            Button(label: 'View text', onPressed: () => _show(context)),
        ],
      ),
    );
  }
}

/// Raw text only, with no Markdown images or active links.
class _Content extends StatefulWidget {
  const new({required this.part, required this.initial, required this.more});
  final ContextSection part;
  final InspectSessionResponse initial;
  final Future<InspectSessionResponse> Function(Int64) more;

  @override
  State<_Content> createState() => _ContentState();
}

class _ContentState extends State<_Content> {
  late final List<InspectSessionResponse> _pages = [widget.initial];
  Future<void> _next() async {
    final next = await widget.more(_pages.last.nextOffset);
    if (mounted) setState(() => _pages.add(next));
  }

  @override
  Widget build(BuildContext context) {
    void close() => Navigator.pop(context);
    final theme = NushiTheme.of(context);
    return nushiDialog(
      widget.part.kind,
      SizedBox(
        height: 440,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 10,
          children: [
            _Note(
              [
                if (widget.part.source.isNotEmpty)
                  plainName(widget.part.source),
                'Record ${widget.part.record}',
              ].join(', '),
            ),
            Expanded(
              child: ListView.builder(
                itemCount: _pages.length,
                itemBuilder: (_, i) => SelectableText(
                  _pages[i].text,
                  style: theme.code(theme.t.text, size: 12),
                ),
              ),
            ),
          ],
        ),
      ),
      [
        if (_pages.last.nextOffset > 0)
          Button(label: 'Load more', onPressed: _next),
        Button(label: 'Done', kind: ButtonKind.primary, onPressed: close),
      ],
      width: 680,
      onClose: close,
    );
  }
}
