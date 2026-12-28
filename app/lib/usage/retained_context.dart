part of 'session_inspector.dart';

/// What fills the context, now or beside a compaction.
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
    final t = theme.t;
    final s = snapshot;
    final parts = <_Part, List<int>>{};
    final counts = <_Part, Int64>{};
    for (final (i, p) in s.sections.indexed) {
      final part = _partOf(p.kind);
      (parts[part] ??= []).add(i);
      counts[part] = (counts[part] ?? Int64.ZERO) + p.tokens;
    }
    for (final all in parts.values) {
      all.sort((a, b) => s.sections[b].tokens.compareTo(s.sections[a].tokens));
    }
    final order = parts.keys.toList()
      ..sort((a, b) => counts[b]!.compareTo(counts[a]!));
    final whole = max(s.window.toDouble(), s.tokens.toDouble());
    final compacts = (s.compactAt.toDouble() / max(1, whole)).clamp(0.0, 1.0);
    final before = current.compactions.any((c) => c.record - 1 == s.at);
    return ListView(
      children: [
        if (!identical(s, current))
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Wrap(
              spacing: 12,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(
                  before ? 'Before the compaction' : 'After the compaction',
                  style: theme.ui(t.accentInk, weight: FontWeight.w600),
                ),
                Button(label: 'Back to now', onPressed: back),
              ],
            ),
          ),
        _answer(s),
        const SizedBox(height: 16),
        _Bar(
          [
            for (final p in order)
              (p.color(t), whole == 0 ? 0 : counts[p]!.toDouble() / whole),
          ],
          height: 20,
          mark: s.window > 0 && s.compactAt > 0 ? compacts : null,
        ),
        if (s.window > 0 && s.compactAt > 0)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            // Its middle under the mark.
            child: Align(
              alignment: Alignment(compacts * 2 - 1, 0),
              child: FractionalTranslation(
                translation: Offset(compacts - 0.5, 0),
                child: const _Note('compacts here'),
              ),
            ),
          ),
        const _Heading('What fills it'),
        for (final p in order)
          _Fold(
            key: ValueKey(p),
            title: p.words,
            color: p.color(t),
            value: tokens(counts[p]!.toInt()),
            body: (_) =>
                _Lines(parts[p]!.length, (i) => _source(context, parts[p]![i])),
          ),
        if (current.compactions.isNotEmpty) ...[
          const _Heading('Compacted'),
          for (final c in current.compactions.reversed)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 8),
              child: Row(
                spacing: 8,
                children: [
                  Expanded(
                    child: Text(
                      'From ${tokens(c.before.toInt())} to '
                      '${_tokens(c.after)}',
                      style: theme.ui(t.text),
                    ),
                  ),
                  Button(
                    label: 'Show before',
                    onPressed: () => load(c.record - 1),
                  ),
                  Button(label: 'Show after', onPressed: () => load(c.record)),
                ],
              ),
            ),
        ],
      ],
    );
  }

  Widget _answer(InspectSessionResponse s) {
    if (s.window == 0) {
      return _Answer(_tokens(s.tokens), "The model's limit isn't known.");
    }
    final share = s.tokens.toDouble() / s.window.toDouble();
    final compacts = s.compactAt > 0
        ? ' Deshi compacts the chat at ${tokens(s.compactAt.toInt())}.'
        : '';
    return _Answer(
      '${(share * 100).round()}% full',
      '${tokens(s.tokens.toInt())} of ${_tokens(s.window)}.$compacts',
    );
  }

  Widget _source(BuildContext context, int i) {
    final p = snapshot.sections[i];
    // A call's own source is only its number.
    final call = p.kind == 'Tool results' || p.kind == 'Tool calls';
    final name = p.title.isNotEmpty
        ? p.title
        : p.source.isNotEmpty && !call
        ? p.source
        : p.kind;
    return _Line(
      plainName(name),
      value: tokens(p.tokens.toInt()),
      onView: !p.hasContent
          ? null
          : () async {
              final at = snapshot.at;
              final first = await read(at: at, section: i + 1);
              if (!context.mounted) return;
              await showDialog<void>(
                context: context,
                builder: (_) => _Content(
                  title: p.kind,
                  note: name == p.kind ? '' : name,
                  text: first.text,
                  next: first.nextOffset,
                  more: (offset) =>
                      read(at: at, section: i + 1, offset: offset),
                ),
              );
            },
    );
  }
}

/// The kinds of the library, as a reader knows them.
enum _Part {
  results('Results of commands and tools'),
  replies('Replies'),
  messages('Your messages'),
  instructions('Instructions'),
  tools('Tools and skills'),
  summary('Summary of earlier messages'),
  images('Images'),
  other('Other notes');

  new(this.words);
  final String words;

  Color color(Tokens t) => switch (this) {
    results => t.accent,
    replies => t.toolAccent,
    messages => t.claude,
    instructions => t.gold,
    tools => t.done,
    summary => t.subagentAccent,
    images => t.crashed,
    other => t.textMuted,
  };
}

_Part _partOf(String kind) => switch (kind) {
  'Tool results' => .results,
  'Assistant messages' || 'Tool calls' => .replies,
  'User messages' => .messages,
  'System prompt' || 'Project instructions' => .instructions,
  'Tool definitions' ||
  'Skill descriptions' ||
  'Loaded skills' ||
  'MCP descriptions' => .tools,
  'Summary' => .summary,
  'Images' => .images,
  _ => .other,
};

/// Raw text only, with no Markdown images or active links.
class _Content extends StatefulWidget {
  const new({
    required this.title,
    required this.text,
    this.note = '',
    this.next = Int64.ZERO,
    this.more,
  });
  final String title;
  final String note;
  final String text;
  final Int64 next;
  final Future<InspectSessionResponse> Function(Int64)? more;

  @override
  State<_Content> createState() => _ContentState();
}

class _ContentState extends State<_Content> {
  late final List<String> _pages = [widget.text];
  late Int64 _next = widget.next;

  Future<void> _more() async {
    final next = await widget.more!(_next);
    if (!mounted) return;
    setState(() {
      _pages.add(next.text);
      _next = next.nextOffset;
    });
  }

  @override
  Widget build(BuildContext context) {
    void close() => Navigator.pop(context);
    final theme = NushiTheme.of(context);
    return nushiDialog(
      widget.title,
      SizedBox(
        height: 440,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 10,
          children: [
            if (widget.note.isNotEmpty) _Note(plainName(widget.note)),
            Expanded(
              child: ListView.builder(
                itemCount: _pages.length,
                itemBuilder: (_, i) => SelectableText(
                  _pages[i],
                  style: theme.code(theme.t.text, size: 12),
                ),
              ),
            ),
          ],
        ),
      ),
      [
        if (_next > 0) Button(label: 'Load more', onPressed: _more),
        Button(label: 'Done', kind: ButtonKind.primary, onPressed: close),
      ],
      width: 760,
      onClose: close,
    );
  }
}
