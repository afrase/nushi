part of 'session_inspector.dart';

/// These are delivery counts, so context changes don't erase earlier work.
class _Activity extends StatelessWidget {
  const new(this.activity, {super.key});
  final ActivityReport activity;

  @override
  Widget build(BuildContext context) {
    final rows = _activityRows(activity);
    return ListView.builder(
      itemCount: rows.length,
      itemBuilder: (_, i) => rows[i],
    );
  }
}

String _skillCounts(SkillActivity s) => [
  counted(s.loads.toInt(), 'load'),
  counted(s.reads.toInt(), 'verified read'),
].join(', ');

List<Widget> _activityRows(ActivityReport a) {
  final groups = <String, List<ToolActivity>>{};
  for (final t in a.tools) {
    groups.putIfAbsent(t.server, () => []).add(t);
  }
  final skills = a.skills.toList()
    ..sort((a, b) => b.tokens.compareTo(a.tokens));
  Int64 sum(String kind) => a.tools
      .where((t) => t.kind == kind)
      .fold(Int64.ZERO, (n, t) => n + t.calls);
  final results = a.tools.fold(Int64.ZERO, (n, t) => n + t.resultTokens);
  return [
    _Summary([
      _Metrics([
        ('Bash commands', _number(sum('bash'))),
        ('MCP lookups', _number(sum('list') + sum('explain'))),
        ('MCP calls', _number(sum('call'))),
        ('Result tokens', _number(results)),
      ]),
      _Note(
        'Skill lists used ${_number(a.skillTokens)} tokens and '
        'MCP lists used ${_number(a.mcpTokens)}. '
        'Token estimates include work later rewound.',
      ),
    ]),
    if (skills.isNotEmpty) ...[
      const _Note('Skills'),
      for (final s in skills)
        _Fold(
          title: plainName(s.name),
          note: _skillCounts(s),
          trailing: '${_number(s.tokens)} tokens',
          body: (_) => _Summary([
            _Path(s.file),
            const _Note(
              'Loads come from /name. A verified read is a direct cat '
              'command whose output matched the skill. Reads also count '
              'in Bash results.',
            ),
          ]),
        ),
      const SizedBox(height: 12),
    ] else
      const _Note('No skill loads or verified reads recorded.'),
    if (groups.isEmpty) const _Note('No tool results recorded.'),
    for (final server in groups.keys.toList()..sort()) ...[
      if (server.isNotEmpty) _Note(_serverTotals(server, groups[server]!)),
      for (final t in groups[server]!) _toolRow(t, results),
      const SizedBox(height: 12),
    ],
    if (groups.isNotEmpty)
      const _Note('Older sessions may lack read, clipping and startup counts.'),
  ];
}

String _serverTotals(String server, List<ToolActivity> rows) {
  var calls = 0;
  var lookups = 0;
  var rejected = 0;
  var tokens = Int64.ZERO;
  for (final t in rows) {
    switch (t.kind) {
      case 'call':
        calls += t.calls.toInt();
      case 'list' || 'explain':
        lookups += t.calls.toInt();
      default:
        rejected += t.calls.toInt();
    }
    tokens += t.resultTokens;
  }
  return [
    'MCP server ${plainName(server)}',
    if (calls > 0) counted(calls, 'call'),
    if (lookups > 0) counted(lookups, 'lookup'),
    if (rejected > 0) '$rejected rejected',
    '${_number(tokens)} tokens',
  ].join(', ');
}

Widget _toolRow(ToolActivity t, Int64 results) {
  final name = plainName(t.tool);
  final label = switch (t.kind) {
    'bash' => 'Bash',
    'list' => 'List tools',
    'explain' => 'Explain $name',
    'call' => name,
    _ => name.isEmpty ? 'Rejected attempt' : 'Rejected $name',
  };
  return _Fold(
    title: label,
    trailing: '${_number(t.resultTokens)} tokens',
    note: [
      counted(t.calls.toInt(), t.kind == 'rejected' ? 'attempt' : 'call'),
      if (t.failed > 0) '${t.failed} failed',
      if (t.repeated > 0) '${t.repeated} repeated',
      if (t.truncated > 0) '${t.truncated} clipped',
      _duration(t.waitMs),
    ].join(', '),
    share: results > 0 ? t.resultTokens.toDouble() / results.toDouble() : null,
    body: (_) => _Summary([
      _Metrics([
        ('Failed', _number(t.failed)),
        ('Repeated', _number(t.repeated)),
        ('Clipped', _number(t.truncated)),
        ('Output bytes', _number(t.bytes)),
        ('Wait', _duration(t.waitMs)),
        if (t.starts > 0) ...[
          ('Starts', _number(t.starts)),
          ('Startup', _duration(t.startupMs)),
        ],
      ]),
      _Note(
        [
          if (t.starts > 0) 'Wait includes startup.',
          'Repeats use identical input within a session.',
          'Bars show each share of result tokens.',
        ].join(' '),
      ),
    ]),
  );
}
