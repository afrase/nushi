import 'dart:convert';

import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/agents/mcp/mcp_pairs.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// Opens the form that adds a server to [list]'s folder (for its agent),
/// or edits [server] (its name and scope stay). The scopes offered, and
/// SSE, are the agent's McpShape's: Ante's are only yours, and only
/// Claude speaks SSE (the others' forms say so). In the assistant's home,
/// those it can add in there, the home's own first and picked
/// (McpHome.addScopes).
Future<void> mcpForm(
  BuildContext context,
  McpServers list, {
  McpServer? server,
}) => showDialog<void>(context: context, builder: (_) => _Form(list, server));

/// The keys the form shows; others are kept as they are.
const _known = {'type', 'command', 'args', 'env', 'url', 'headers'};

class _Form extends StatefulWidget {
  const new(this.list, this.server);

  final McpServers list;
  final McpServer? server;

  @override
  State<_Form> createState() => _FormState();
}

class _FormState extends State<_Form> {
  late final _nameCtl = TextEditingController(text: widget.server?.name);
  late String _scope =
      widget.server?.scope ??
      (widget.list.inHome
          ? widget.list.addScopes.firstOrNull ?? 'user'
          : 'user');
  String _transport = 'stdio';
  final _command = TextEditingController();
  final _args = TextEditingController(); // one per line
  final _url = TextEditingController();
  final _env = Pairs();
  final _headers = Pairs();
  Map<String, dynamic> _extra = {}; // what the form doesn't show
  bool _asJson = false;
  final _json = TextEditingController();
  String _error = '';

  /// Whether the daemon writes the server: Cancel, Esc and a click
  /// outside wait for it, since it goes on either way.
  bool _saving = false;

  bool get _editing => widget.server != null;

  /// The server's oauth block, which the form keeps without showing, has
  /// a part the daemon masked (shown as ••••).
  bool get _oauthHidden => jsonEncode(_extra['oauth'] ?? '').contains('••••');

  @override
  void initState() {
    super.initState();
    if (widget.server case final s? when !_load(config(s))) {
      _json.text = const JsonEncoder.withIndent('  ').convert(config(s));
      _asJson = true;
    }
  }

  @override
  void dispose() {
    for (final c in [_nameCtl, _command, _args, _url, _json]) {
      c.dispose();
    }
    _env.dispose();
    _headers.dispose();
    super.dispose();
  }

  /// Fills the form from a config; false when the form can't show it.
  bool _load(Map<String, dynamic> c) {
    final t = transport(c);
    final args = c['args'] ?? <Object?>[];
    // One argument a line: one that has a line break, is empty or isn't
    // text would come back changed, so the JSON shows instead.
    final lines =
        args is List &&
        args.every(
          (a) => a is String && a.trim().isNotEmpty && !a.contains('\n'),
        );
    // A value of another type would be changed by the form's fields.
    final shaped =
        [
          c['type'],
          c['command'],
          c['url'],
        ].every((v) => v == null || v is String) &&
        [c['env'], c['headers']].every((v) => v == null || v is Map);
    if (!{'stdio', 'http', 'sse'}.contains(t) || !lines || !shaped) {
      return false;
    }
    _transport = t;
    _command.text = '${c['command'] ?? ''}';
    _args.text = args.join('\n');
    _url.text = '${c['url'] ?? ''}';
    _env.load(c['env']);
    _headers.load(c['headers']);
    _extra = {
      for (final e in c.entries)
        if (!_known.contains(e.key)) e.key: e.value,
    };
    return true;
  }

  Map<String, dynamic> _config() {
    final stdio = _transport == 'stdio';
    final args = _args.text.split('\n').where((a) => a.trim().isNotEmpty);
    return {
      ..._extra,
      if (stdio) ...{
        'command': _command.text.trim(),
        if (args.isNotEmpty) 'args': args.toList(),
        if (_env.map.isNotEmpty) 'env': _env.map,
      } else ...{
        'type': _transport,
        'url': _url.text.trim(),
        if (_headers.map.isNotEmpty) 'headers': _headers.map,
      },
    };
  }

  void _toggleJson() => setState(() {
    _error = '';
    if (!_asJson) {
      _json.text = const JsonEncoder.withIndent('  ').convert(_config());
      _asJson = true;
      return;
    }
    final c = _parse();
    if (c == null) return;
    if (_load(c)) {
      _asJson = false;
    } else {
      _error = 'The form can’t show this config; edit it as JSON.';
    }
  });

  Map<String, dynamic>? _parse() {
    try {
      return (jsonDecode(_json.text) as Map).cast<String, dynamic>();
    } on Object {
      _error = 'That isn’t a JSON object.';
      return null;
    }
  }

  /// What's wrong with the form, or ''.
  String _check(Map<String, dynamic> c) {
    // Only what no agent takes: the rest is each agent's own rule, which
    // the daemon checks and says (Codex's take : @ / ., Freehand's .), as
    // the app goes by what the daemon says of an agent (ADR 0077). An edit
    // keeps the name the agent took.
    final name = _nameCtl.text;
    if (!_editing && name.trim().isEmpty) return 'A name is needed.';
    // design: the hyphen named, not a separator
    if (!_editing && name.startsWith('-')) return 'A name can’t start with -.';
    final url = '${c['url'] ?? ''}';
    if (c['url'] == null && '${c['command'] ?? ''}'.trim().isEmpty) {
      return 'A command is needed.';
    }
    if (c['url'] != null && !RegExp(r'^https?://\S+$').hasMatch(url)) {
      return 'The URL must start with http:// or https://.';
    }
    return '';
  }

  Future<void> _save() async {
    setState(() => _error = '');
    final c = _asJson ? _parse() : _config();
    if (c == null || (_error = _check(c)).isNotEmpty) {
      setState(() {});
      return;
    }
    final l = widget.list;
    final json = jsonEncode(c);
    final name = _nameCtl.text;
    setState(() => _saving = true);
    try {
      if (_editing) {
        await l.daemon.client.editMcpServer(
          EditMcpServerRequest(
            agent: l.agent,
            folder: l.folder,
            scope: _scope,
            name: name,
            configJson: json,
          ),
        );
      } else {
        await l.daemon.client.addMcpServer(
          AddMcpServerRequest(
            agent: l.agent,
            folder: l.folder,
            scope: _scope,
            name: name,
            configJson: json,
          ),
        );
      }
      l.changed();
      if (mounted) Navigator.pop(context);
    } on Object catch (e) {
      if (mounted) {
        setState(() {
          _error = errorText(e);
          _saving = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted, size: 12);
    final mono = theme.code(t.text, size: 12);
    final stdio = _transport == 'stdio';
    final list = widget.list;
    final shape = list.shape;
    final userOnly = list.userOnly;
    final title = agentTitle(list.agent);
    // An agent with folder trust of its own loads a project's servers only
    // in a folder it trusts: said where the daemon says it doesn't. One
    // whose chats here load them anyway (Codex's) says both, unless the
    // daemon says the folder is trusted.
    final words = agentWords(list.agent);
    final untrusted = switch (list.folderTrusted) {
      true => '',
      _ when words.mcpTerminalTrust != null => ' ${words.mcpTerminalTrust}',
      false => ' $title loads it once you trust this folder.',
      null => '',
    };
    final calls = switch (agentWords(list.agent).mcpCalls) {
      final c? => ' $c',
      null => '',
    };
    final offered = list.addScopes;
    final ownFile = _editing ? widget.server!.source : '';
    // An agent that keeps a project's servers in a file of its own and
    // reads a .mcp.json too (Ante) shares that one with Claude.
    final claudesToo =
        words.mcpProjectFile != null && ownFile.endsWith('/.mcp.json');
    final where = switch (_scope) {
      _ when userOnly =>
        'Yours, in every folder: $title reads no project’s MCP servers, so '
            'there’s no other scope.$calls',
      _ when list.inHome => list.groupOf(_scope).$2,
      // An older daemon's agent that lists a project's servers but changes
      // only yours (Codex) says where those go, as the Project group does.
      'user' when !_editing && list.shape.readOnlyScopes.contains('project') =>
        'Yours, in every folder. A project’s servers go in '
            '${agentWords(list.agent).mcpProjectFile ?? 'its own file'}: '
            '$title itself changes only yours.',
      'user' => 'Yours, in every folder.',
      // Editing names the server's own file: an agent may read more than
      // one (Ante's .ante/settings.json and .mcp.json, Codex's nested
      // folders').
      'project' when ownFile.isNotEmpty =>
        'In ${tildePath(ownFile)}, shared with everyone on it.'
            '${claudesToo ? ' Claude reads this file too.' : ''}$untrusted',
      'project' =>
        'In ${agentWords(list.agent).mcpProjectFile ?? 'the repository’s '
                '.mcp.json'}, shared with everyone on it.$untrusted',
      _ => 'Yours, in ${folderParts(list.folder).$1} only.',
    };
    Widget label(String text) => Padding(
      padding: const EdgeInsets.only(top: 12, bottom: 4),
      child: Text(text, style: theme.ui(t.textSecondary, size: 12)),
    );
    // Under a project server's env and headers: its file is usually
    // committed, so a token typed there goes to everyone on it.
    final committed = _scope == 'project' && !list.inHome
        ? Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              'This file is usually committed: keep tokens out of it.'
              '${switch (words.mcpTokenFromEnv) {
                final env? => ' $env',
                null => '',
              }}',
              style: muted,
            ),
          )
        : null;
    // The form's own fields, below the name and scope both views show.
    final fields = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        label('Transport'),
        Row(
          children: [
            Segmented(
              value: _transport,
              onCard: true,
              segments: [
                ('stdio', 'stdio'),
                ('http', 'HTTP'),
                if (shape.sse || _transport == 'sse') ('sse', 'SSE'),
              ],
              onChanged: (v) => setState(() => _transport = v),
            ),
            // Not offered, said why rather than left out unseen.
            if (!shape.sse && _transport != 'sse')
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.only(left: 12),
                  child: Text(
                    '$title doesn’t speak SSE, so it isn’t offered.',
                    style: muted,
                  ),
                ),
              ),
          ],
        ),
        if (stdio) ...[
          label('Command'),
          TextField(
            controller: _command,
            style: mono,
            decoration: const InputDecoration(hintText: 'npx'),
          ),
          label('Arguments, one per line'),
          TextField(
            controller: _args,
            minLines: 1,
            maxLines: 6,
            style: mono,
            // An example, as the command's; its line holds the
            // field at a regular control's height (ADR 0122).
            decoration: const InputDecoration(
              hintText: '@playwright/mcp@latest',
            ),
          ),
          label('Environment variables'),
          PairRows(_env, 'NAME', () => setState(() {})),
          ?committed,
        ] else ...[
          label('URL'),
          TextField(
            controller: _url,
            style: mono,
            decoration: const InputDecoration(
              hintText: 'https://example.com/mcp',
            ),
          ),
          // The form doesn't show oauth (kept as it is): where the
          // daemon masked part of it, an edit here is refused unless
          // that part is typed again, which only the JSON can.
          if (_oauthHidden)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                'Its OAuth settings have hidden parts: change them in '
                'Edit as JSON.',
                style: muted,
              ),
            ),
          label('Headers'),
          PairRows(_headers, 'Header', () => setState(() {})),
          ?committed,
        ],
        if (_editing)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              'Values shown as •••• stay only if nothing else '
              'changes; else type them again.',
              style: muted,
            ),
          ),
      ],
    );
    // The JSON's box fills the room the form's fields take, and 8 lines
    // at least, which the unseen box under it ([least]) holds: its text
    // never changes the dialog's height.
    final json = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        label('Config'),
        Expanded(
          child: TextField(
            controller: _json,
            expands: true,
            maxLines: null,
            textAlignVertical: TextAlignVertical.top,
            style: mono,
          ),
        ),
      ],
    );
    final least = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        label('Config'),
        TextField(minLines: 8, maxLines: 8, style: mono),
      ],
    );
    final dialog = nushiDialog(
      // Named for the agent: with several, the scopes read alike.
      _editing
          ? 'Edit $title’s ${widget.server!.name}'
          : 'Add an MCP server for $title',
      width: 520,
      SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            label('Name'),
            TextField(
              controller: _nameCtl,
              enabled: !_editing,
              autofocus: !_editing,
              style: mono,
              decoration: const InputDecoration(hintText: 'my-server'),
            ),
            label('Scope'),
            Row(
              children: [
                if (_editing || userOnly || offered.length == 1)
                  Text(list.groupOf(_scope).$1, style: theme.ui(t.text))
                else
                  Segmented(
                    value: _scope,
                    onCard: true,
                    segments: [
                      for (final scope in offered)
                        (scope, list.groupOf(scope).$1),
                    ],
                    onChanged: (v) => setState(() => _scope = v),
                  ),
              ],
            ),
            const SizedBox(height: 4),
            Text(where, style: muted),
            // Both views are laid out and one shown, so the dialog is as
            // tall as the taller in either and Edit as JSON, Cancel and Add
            // stay put as it's pressed. The one not shown keeps its fields
            // as typed, out of reach of a pointer, the focus, a screen
            // reader and a test's finders (an IndexedStack's other
            // children).
            IndexedStack(
              sizing: StackFit.passthrough,
              index: _asJson ? 2 : 0,
              children: [
                fields,
                least,
                Positioned.fill(child: json),
              ],
            ),
            if (_error.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Text(_error, style: theme.ui(t.crashed, size: 12)),
              ),
          ],
        ),
      ),
      // The switch to JSON at the left, under the fields; Cancel and Add
      // at the right.
      [
        SizedBox(
          width: 520,
          child: Row(
            children: [
              Button(
                label: _asJson ? 'Edit in the form' : 'Edit as JSON',
                // The same width either way: it stays put as it's pressed.
                roomFor: const ['Edit as JSON', 'Edit in the form'],
                onPressed: _toggleJson,
              ),
              const Spacer(),
              Button(
                label: 'Cancel',
                onPressed: _saving ? null : () => Navigator.pop(context),
              ),
              const SizedBox(width: 8),
              Button(
                label: _editing ? 'Save' : 'Add',
                // Its own verb while its call runs, a second press ignored.
                runningLabel: _editing ? 'Saving…' : 'Adding…',
                kind: ButtonKind.primary,
                onPressed: _save,
              ),
            ],
          ),
        ),
      ],
    );
    return PopScope(canPop: !_saving, child: dialog);
  }
}
