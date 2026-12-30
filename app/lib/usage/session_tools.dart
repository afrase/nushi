part of 'session_inspector.dart';

/// What the chat used, and what it could use now.
class _Tools extends StatelessWidget {
  const new(this.session, this.inventory);
  final InspectSessionResponse session;
  final Future<InspectSessionResponse> inventory;

  @override
  Widget build(BuildContext context) {
    final a = session.activity;
    final (answer, words) = _usedWords(a);
    return ListView(
      children: [
        _Answer(answer, words),
        ..._used(a, 'Used in this chat'),
        const _Heading('Ready to use'),
        FutureBuilder(
          future: inventory,
          builder: (context, got) {
            if (got.connectionState != ConnectionState.done) {
              return const _Waiting();
            }
            final data = got.data;
            return data == null ||
                    data.at != session.at ||
                    !data.hasCapabilities()
                ? const _Note("Couldn't read them. Refresh tries again.")
                : _ready(context, data.capabilities);
          },
        ),
      ],
    );
  }

  Widget _ready(BuildContext context, SessionCapabilities c) {
    final off = c.skills.where((s) => s.state != 'available').length;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (c.skills.isEmpty && c.servers.isEmpty)
          const _Note('No MCP servers or skills found.'),
        // Two may have the same name.
        for (final (i, s) in c.servers.indexed)
          _Fold(
            key: ValueKey(('ready', i, s.name)),
            title: plainName(s.name),
            note: [
              _serverState(s.state),
              if (s.tools.isNotEmpty) counted(s.tools.length, 'tool'),
            ].join(', '),
            body: (_) => s.tools.isEmpty
                ? _Note(_noTools(s.state))
                : _Lines(s.tools.length, (i) => _tool(context, s.tools[i])),
          ),
        if (c.skills.isNotEmpty)
          _Fold(
            key: const ValueKey('skills'),
            title: counted(c.skills.length, 'skill'),
            note: off == 0 ? 'All ready' : '${c.skills.length - off} ready',
            body: (_) => _Lines(c.skills.length, (i) {
              final s = c.skills[i];
              return _Line(
                plainName(s.name),
                note: plainName(s.description.isEmpty ? s.file : s.description),
                value: _skillState(s.state),
              );
            }),
          ),
        if (c.incomplete)
          const Padding(
            padding: EdgeInsets.all(8),
            child: _Note("Some files couldn't be read, so more may be there."),
          ),
      ],
    );
  }

  Widget _tool(BuildContext context, CapabilityTool t) => _Line(
    plainName(t.name),
    note: t.description.isEmpty ? null : plainName(t.description),
    onView: t.inputSchema.isEmpty
        ? null
        : () => showDialog<void>(
            context: context,
            builder: (_) => _Content(
              title: plainName(t.name),
              note: t.clipped ? 'The end is cut off.' : '',
              text: '${t.description}\n\n${t.inputSchema}',
            ),
          ),
  );
}

/// The rows' shapes while the folders and servers are read.
class _Waiting extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final width in [0.2, 0.3, 0.25])
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 2,
              children: [
                Skeleton.line(widthFactor: width),
                const Skeleton.line(widthFactor: 0.4, size: 12),
              ],
            ),
          ),
      ],
    ),
  );
}

String _serverState(String state) => switch (state) {
  'host' => 'Built in',
  'connected' => 'Connected',
  'cached' || 'not checked' => 'Not connected yet',
  'not allowed' => 'Needs trust',
  'absent' => 'No longer found',
  'off' => 'Off',
  'shadowed' => 'Replaced by another of its name',
  _ => 'Not available',
};

/// Why a server has no tools to show.
String _noTools(String state) => switch (state) {
  'host' || 'connected' => 'It has no tools.',
  'cached' ||
  'not checked' ||
  'not allowed' => 'Its tools are known once Deshi connects to it.',
  _ => "Its tools aren't known.",
};

String _skillState(String state) => switch (state) {
  'available' => 'Ready',
  'manual' => 'Only by /name',
  'model' => 'Only by the model',
  'off' => 'Off',
  'shadowed' => 'Replaced by another',
  'absent' => 'No longer found',
  _ => 'Not available',
};

/// How often tools were used, and what is to be said of it.
(String, String) _usedWords(ActivityReport a) {
  var bash = 0;
  var images = 0;
  var calls = 0;
  var failed = 0;
  for (final t in a.tools) {
    switch (t.kind) {
      case 'bash':
        bash += t.calls.toInt();
      case 'view_image':
        images += t.calls.toInt();
      case 'call':
        calls += t.calls.toInt();
      default:
        continue;
    }
    failed += t.failed.toInt();
  }
  final total = bash + images + calls;
  if (total == 0) return ('Nothing used', 'No command or tool ran.');
  final what = andList([
    if (bash > 0) counted(bash, 'command'),
    if (images > 0) counted(images, 'image read'),
    if (calls > 0) "${counted(calls, 'call')} to MCP servers",
  ]);
  return (
    counted(total, 'use'),
    '$what. ${failed == 0 ? 'None failed.' : '$failed failed.'}',
  );
}

/// A row for each native tool, server and skill. Work that was rewound counts.
List<Widget> _used(ActivityReport a, String heading) {
  final servers = <String, List<ToolActivity>>{};
  final own = <ToolActivity>[];
  for (final t in a.tools) {
    if (t.server.isEmpty) {
      own.add(t);
    } else {
      (servers[t.server] ??= []).add(t);
    }
  }
  final skills = a.skills.where((s) => s.loads > 0).toList();
  if (own.isEmpty && servers.isEmpty && skills.isEmpty) return const [];
  return [
    _Heading(heading),
    for (final t in own)
      _Fold(
        key: ValueKey(('used', t.kind, t.tool)),
        title: switch (t.kind) {
          'bash' => 'Bash',
          'view_image' => 'Image reads',
          'rejected' => 'Calls that made no sense',
          _ => 'Looking up MCP tools',
        },
        toolIcon: switch (t.kind) {
          'bash' => Icons.terminal_rounded,
          'view_image' => Icons.image_outlined,
          'rejected' => Icons.block_rounded,
          _ => Icons.search_rounded,
        },
        value: _times(t.calls),
        body: (_) => _Facts(_toolFacts(t)),
      ),
    for (final name in servers.keys.toList()..sort())
      _Fold(
        key: ValueKey(('used server', name)),
        title: plainName(name),
        toolIcon: Icons.dns_outlined,
        value: _serverUses(servers[name]!),
        body: (_) => _ServerActivity(servers[name]!),
      ),
    for (final s in skills)
      _Fold(
        key: ValueKey(('used skill', s.name, s.file)),
        title: 'Skill ${plainName(s.name)}',
        toolIcon: Icons.description_outlined,
        value: _times(s.loads),
        body: (_) => _Facts([
          ('Added to the context', _tokens(s.tokens)),
          ('File', plainName(s.file)),
        ]),
      ),
  ];
}

/// Connect the name to its count. A long name may use the whole line.
Widget _toolTitle(Widget title, IconData icon, Color color) => Row(
  spacing: 10,
  children: [
    Icon(icon, size: 16, color: color),
    Expanded(
      child: LayoutBuilder(
        builder: (_, box) => Row(
          children: [
            ConstrainedBox(constraints: box.loosen(), child: title),
            const Expanded(child: Divider(indent: 12, thickness: 1)),
          ],
        ),
      ),
    ),
  ],
);

String _serverUses(List<ToolActivity> tools) {
  final calls = tools
      .where((t) => t.kind == 'call')
      .fold(Int64.ZERO, (n, t) => n + t.calls);
  if (calls > 0) return counted(calls.toInt(), 'call');
  return tools.any((t) => t.kind != 'rejected')
      ? 'Looked up, not used'
      : 'Tried, not used';
}

List<(String, String)> _toolFacts(ToolActivity t) => [
  if (t.failed > 0) ('Failed', '${t.failed}'),
  if (t.repeated > 0) ('Same input again', _times(t.repeated)),
  if (t.truncated > 0) ('Result cut short', _times(t.truncated)),
  if (t.waitMs > 0) ('Time waited', _time(t.waitMs)),
  ('Results', _tokens(t.resultTokens)),
];
