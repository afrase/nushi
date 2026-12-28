part of 'session_inspector.dart';

/// The inventory is current. Descriptions and token counts come from the
/// retained context at the record shown in the inspector.
class _Capabilities extends StatelessWidget {
  const new(this.session, this.request);
  final InspectSessionResponse session;
  final Future<InspectSessionResponse> request;

  @override
  Widget build(BuildContext context) => FutureBuilder(
    future: request,
    builder: (context, snapshot) {
      if (snapshot.connectionState != ConnectionState.done) {
        return const _Note('Reading skills and tool definitions…');
      }
      final data = snapshot.data;
      if (data == null || data.at != session.at || !data.hasCapabilities()) {
        return const _Note(
          'Couldn’t read capabilities. Use Refresh to try again.',
        );
      }
      return _inventory(data.capabilities);
    },
  );

  Widget _inventory(SessionCapabilities c) {
    Int64 retained(String kind) => session.sections
        .where((s) => s.kind == kind)
        .fold(Int64.ZERO, (sum, s) => sum + s.tokens);
    final usage = {
      for (final s in session.activity.skills)
        if (s.loads > 0) s.file: s,
    };
    final tools = c.servers.fold(0, (sum, s) => sum + s.tools.length);
    final rows = <Widget>[
      _Summary([
        _Metrics([
          ('Built-in tools', c.nativeTools.map(plainName).join(', ')),
          ('Skill list', _number(retained('Skill descriptions'))),
          ('Loaded skills', _number(retained('Loaded skills'))),
          ('MCP list', _number(retained('MCP descriptions'))),
        ]),
        const _Note(
          'Counts estimate tokens in the current context. '
          'Expand a skill or server to see what Deshi can use now.',
        ),
        if (c.incomplete)
          const _Note(
            'Some sources couldn’t be read. The inventory may be incomplete.',
          ),
      ]),
      _Note('${counted(c.skills.length, "skill")} in search order'),
      if (c.skills.isEmpty) const _Note('No skills found.'),
      for (final skill in c.skills) _skill(skill, usage[skill.file]),
      const SizedBox(height: 12),
      _Note(
        '${counted(c.servers.length, "MCP server")}, '
        '${counted(tools, "known tool")}',
      ),
      if (c.servers.isEmpty) const _Note('No servers found.'),
      for (final server in c.servers) _server(server),
    ];
    return ListView.builder(
      itemCount: rows.length,
      itemBuilder: (_, i) => rows[i],
    );
  }

  Widget _skill(SkillCapability s, SkillActivity? used) {
    final state = switch (s.state) {
      'manual' => 'Only by /name',
      'model' => 'Model only',
      'off' => 'Off',
      'shadowed' => 'Shadowed',
      'unavailable' => 'Unavailable',
      'absent' => 'No longer found',
      _ => 'Available',
    };
    final source = s.scope == 'project' ? 'Project' : 'Personal';
    return _Fold(
      title: plainName(s.name),
      trailing: s.state == 'available' ? _display(s.display) : state,
      note: [
        if (s.scope.isNotEmpty) source,
        if (s.state != 'available') _display(s.display),
        if (used != null) _skillLoads(used),
      ].join(', '),
      body: (context) => _Summary([
        if (s.state == 'absent')
          const _Note('The current search found no file for this listing.'),
        if (s.description.isNotEmpty) _Note(plainName(s.description)),
        if (s.file.isNotEmpty) _Path(s.file),
        if (s.hiddenBy.isNotEmpty) ...[
          const _Note('This file takes precedence'),
          _Path(s.hiddenBy),
        ],
        if (s.display == 'omitted')
          const _Note(
            'This skill would exceed the space available for the list.',
          ),
        if (used == null && s.file.isNotEmpty)
          const _Note('No explicit loads recorded.'),
      ]),
    );
  }

  Widget _server(ServerCapability s) => _Fold(
    title: plainName(s.name),
    trailing: switch (s.state) {
      'host' => 'Built in',
      'not checked' => 'Not connected',
      'connected' => 'Connected',
      'cached' => 'Cached list',
      'not allowed' => 'Needs trust',
      'absent' => 'No longer found',
      'off' => 'Off',
      'shadowed' => 'Shadowed',
      _ => 'Unavailable',
    },
    note: [
      if (s.scope.isNotEmpty)
        switch (s.scope) {
          'project' => 'Project',
          'host' => 'Host',
          _ => 'Personal',
        },
      if (s.transport == 'http')
        'HTTP'
      else if (s.transport.isNotEmpty)
        'stdio',
      counted(s.tools.length, 'tool'),
      _display(s.display),
    ].join(', '),
    body: (_) => Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (s.auth.isNotEmpty)
          _Note(switch (s.auth) {
            'saved sign-in' =>
              'Sign-in saved. The server may ask you to sign in again.',
            'sign-in available' => 'Browser sign-in available.',
            _ => 'Authorization header configured.',
          }),
        if (s.state == 'cached')
          const _Note(
            'These tools were saved when the server was last reached.',
          ),
        if (s.tools.isEmpty)
          const _Note('No known tools. Inspection never starts a server.'),
        for (final t in s.tools)
          _Fold(
            title: plainName(t.name),
            trailing: t.inputSchema.isNotEmpty ? 'Input schema' : '',
            note: t.description.isEmpty ? null : plainName(t.description),
            body: (context) {
              final theme = NushiTheme.of(context);
              return _Summary([
                if (t.description.isNotEmpty) _Note(plainName(t.description)),
                if (t.inputSchema.isNotEmpty)
                  SelectableText(
                    plainName(t.inputSchema),
                    style: theme.code(theme.t.text, size: 12),
                  ),
                if (t.clipped)
                  const _Note('Schema preview limited by size.')
                else if (t.inputSchema.isEmpty)
                  const _Note('No input schema.'),
              ]);
            },
          ),
      ],
    ),
  );
}

String _display(String value) => switch (value) {
  'whole' => 'Full description',
  'short' => 'Short description',
  'name' => 'Name only',
  'server' => 'Server only',
  'signatures' => 'Tool signatures',
  'names' => 'Tool names',
  'partial' => 'Partial list',
  'listed' => 'Listed',
  'omitted' => 'No room',
  'changed' => 'Definition changed',
  _ => 'Not listed',
};

class _Path extends StatelessWidget {
  const new(this.path);
  final String path;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return SelectableText(
      plainName(path),
      style: theme.code(theme.t.text, size: 12),
    );
  }
}
