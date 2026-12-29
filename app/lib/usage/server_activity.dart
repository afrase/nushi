part of 'session_inspector.dart';

/// Only calls count toward a server's total. Keep the other activity
/// separate but compare result sizes on the same scale throughout.
class _ServerActivity extends StatelessWidget {
  const new(this.tools);
  final List<ToolActivity> tools;

  @override
  Widget build(BuildContext context) {
    final calls = <ToolActivity>[];
    final lookups = <ToolActivity>[];
    final refused = <ToolActivity>[];
    var largest = 0;
    for (final tool in tools) {
      (switch (tool.kind) {
        'list' || 'explain' => lookups,
        'rejected' => refused,
        _ => calls,
      }).add(tool);
      largest = max(largest, tool.resultTokens.toInt());
    }
    return LayoutBuilder(
      builder: (context, box) {
        final wide =
            box.maxWidth >= 40 * MediaQuery.textScalerOf(context).scale(13);
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 18,
          children: [
            for (final (title, icon, group) in [
              ('Tool calls', Icons.build_outlined, calls),
              ('Lookups', Icons.search_rounded, lookups),
              ('Refused attempts', Icons.block_rounded, refused),
            ])
              if (group.isNotEmpty)
                _ActivityGroup(title, icon, group, largest, wide: wide),
          ],
        );
      },
    );
  }
}

/// One row per operation, with its figures below the name at small widths.
class _ActivityGroup extends StatelessWidget {
  const new(
    this.title,
    this.icon,
    this.tools,
    this.largest, {
    required this.wide,
  });

  final String title;
  final IconData icon;
  final List<ToolActivity> tools;
  final int largest;
  final bool wide;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final label = theme.ui(t.textSecondary, size: 12, weight: FontWeight.w600);
    final heading = Row(
      spacing: 8,
      children: [
        Icon(icon, size: 16, color: t.accentInk),
        Expanded(
          child: Text(
            title,
            style: theme.ui(t.text, size: 14, weight: FontWeight.w600),
          ),
        ),
      ],
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 8,
      children: [
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
          decoration: BoxDecoration(
            color: t.raised,
            borderRadius: BorderRadius.circular(NushiTheme.tag),
          ),
          child: wide
              ? _columns(heading, 'Count', 'Total wait', 'Result tokens', label)
              : heading,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10),
          child: _ruled([for (final tool in tools) _row(theme, tool)]),
        ),
      ],
    );
  }

  Widget _columns(
    Widget name,
    String count,
    String wait,
    String results,
    TextStyle style, {
    Widget? bar,
  }) {
    Widget value(String s) => Text(s, textAlign: TextAlign.end, style: style);
    return Row(
      spacing: 16,
      children: [
        Expanded(flex: 4, child: name),
        Expanded(child: value(count)),
        Expanded(flex: 2, child: value(wait)),
        Expanded(
          flex: 3,
          child: bar == null
              ? value(results)
              : Row(
                  spacing: 8,
                  children: [
                    Expanded(child: bar),
                    Expanded(child: value(results)),
                  ],
                ),
        ),
      ],
    );
  }

  Widget _row(NushiTheme theme, ToolActivity tool) {
    final t = theme.t;
    final figure = tabular(theme.ui(t.text));
    final name = plainName(tool.tool);
    final action = Text(switch (tool.kind) {
      'list' => 'Listed tools',
      'explain' => 'Read about $name',
      _ => name.isEmpty ? 'Unknown tool' : name,
    }, style: theme.ui(t.text, weight: FontWeight.w600));
    final results = tokens(tool.resultTokens.toInt());
    final wait = switch (tool.waitMs.toInt()) {
      <= 0 => '',
      < 1000 => '${tool.waitMs} ms',
      _ => _time(tool.waitMs),
    };
    final bar = largest == 0
        ? null
        : _Bar([(t.accent, tool.resultTokens.toInt() / largest)]);
    final notes = [
      if (tool.failed > 0)
        NotePill('${tool.failed} failed', tone: NoteTone.crashed),
      if (tool.repeated > 0)
        NotePill(counted(tool.repeated.toInt(), 'repeated input')),
      if (tool.truncated > 0)
        NotePill(
          "${counted(tool.truncated.toInt(), 'result')} cut short",
          tone: NoteTone.needs,
        ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        if (wide)
          _columns(action, '${tool.calls}', wait, results, figure, bar: bar)
        else ...[
          action,
          Text(
            [
              _times(tool.calls),
              if (wait.isNotEmpty) 'waited $wait',
              if (tool.resultTokens == 1)
                '1 result token'
              else
                '$results result tokens',
            ].join(', '),
            style: figure,
          ),
          ?bar,
        ],
        if (notes.isNotEmpty) Wrap(spacing: 6, runSpacing: 4, children: notes),
      ],
    );
  }
}
