import 'dart:async';
import 'dart:convert';

import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_ask.dart' show trustGiven;
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/widgets.dart' show errorText;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The MCP servers an agent's config gives a folder, from the daemon (API
/// 32; Ante's from API 80): read from the config at once, then checked
/// (the agent connects to each, a few seconds), which fills in their
/// states. One per agent and folder, shared by the view and the panel widget
/// while the app runs; asked for again once it is a few minutes old, since
/// servers connect, sign in and change outside Nushi too, and once the
/// daemon is back after it was lost during a refresh (a restart into an
/// update cuts a check short).
class McpServers extends ChangeNotifier {
  factory of(Daemon daemon, String folder, {required String agent}) {
    final list = _byFolder[(agent, folder)] ??= McpServers._(
      daemon,
      folder,
      agent,
    );
    final at = list._at;
    final old = at != null && DateTime.now().difference(at) > fresh;
    if (!list.checking && (list._stale || old)) {
      list._stale = false;
      unawaited(Future.microtask(list.refresh)); // not while a build asks
    }
    return list;
  }
  new _(this.daemon, this.folder, this.agent) {
    _path = knownAgents[agent]?.path;
    agentList.addListener(_agentsChanged); // userOnly is the agent's to say
    trustGiven.addListener(_trustGiven);
    unawaited(refresh());
  }

  static final Map<(String, String), McpServers> _byFolder = runMap(
    onForget: (l) => l._forget(),
  );

  /// Stops hearing the agents and the daemon's return: the list is no
  /// longer the folder's (tests start afresh).
  void _forget() {
    agentList.removeListener(_agentsChanged);
    trustGiven.removeListener(_trustGiven);
    _back.cancel();
  }

  /// The agent's CLI as last listed (`Agent.path`, '' while it isn't
  /// installed); null until the daemon has listed it.
  String? _path;

  /// The agents listed again. One installed or removed since (its CLI
  /// found, or gone) has the list asked for again, now when shown and
  /// installed, else when next asked for: what was read before (a check
  /// that said it isn't installed, or states from when it was) isn't
  /// kept. One just removed isn't checked: the check can only fail, and
  /// its views drop it.
  void _agentsChanged() {
    final was = _path;
    final now = knownAgents[agent]?.path;
    if (now != null) _path = now;
    if (was != null && now != null && was != now) {
      if (now.isNotEmpty && (checking || hasListeners)) {
        unawaited(refresh());
      } else {
        _stale = true;
      }
    }
    notifyListeners();
  }

  /// The user trusted a folder for this agent: its project's servers are
  /// used from now on, here or in a folder below or a worktree.
  void _trustGiven() {
    if (trustGiven.value.$1 == agent) _askAgain();
  }

  /// Has the list asked for again: now when it's shown or being read, else
  /// when next asked for (of).
  void _askAgain() {
    if (checking || hasListeners) {
      unawaited(refresh());
    } else {
      _stale = true;
    }
  }

  /// How long a list is taken as current.
  static const fresh = Duration(minutes: 5);

  final Daemon daemon;
  final String folder;

  /// Whose servers: an agent's name, as ListAgents gives it.
  final String agent;

  /// What the agent's MCP config has (its scopes, an off switch and where
  /// it reaches, approval, SSE, the scopes only the check fills), as the
  /// daemon says of it (API 157). An agent gone from the list (removed in
  /// Settings › Agents while its form is open) keeps the last shape seen,
  /// and one never seen has the narrowest: never Claude's whole model,
  /// which would offer what it hasn't.
  McpShape get shape => _seen = switch (knownAgents[agent]) {
    final a? => a.mcpShape,
    null => _seen ?? _yoursOnly,
  };
  McpShape? _seen; // the shape last given, for an agent gone from the list

  static final _yoursOnly = McpShape(scopes: ['user']);

  /// Its servers are only yours: one scope, the user's, and no other
  /// listed (an older daemon's Codex lists a project's, read-only: it has
  /// more).
  bool get userOnly =>
      shape.scopes.length == 1 &&
      shape.scopes.single == 'user' &&
      shape.readOnlyScopes.isEmpty;

  /// Whether [scope]'s servers are listed but changed only in their file
  /// (McpShape.read_only_scopes, API 182: an older daemon's Codex's
  /// project servers).
  bool readOnly(String scope) => shape.readOnlyScopes.contains(scope);

  /// What the Project group says under it in a folder the agent doesn't
  /// trust ([folderTrusted]), once: the agent loads its servers only once the
  /// folder is trusted in it, which only the agent itself does (Nushi has
  /// no trust card for it, ADR 0078), in its own program's words. In the
  /// assistant's home ([home]) trusting it would write the agent's own
  /// config for the home, so the note says why they stay unloaded and
  /// sends no one to a terminal (the daemon's errTrustedProjectInHome).
  /// An agent whose chats here load them anyway (Codex's) says so
  /// ([AgentWords]' mcpTerminalTrust), and one the user trusts a folder for
  /// in Nushi (Deshi) says how (mcpTrust).
  static String untrustedNote(String agent, {bool home = false}) =>
      switch (agentWords(agent).command) {
        _ when home && agentWords(agent).mcpTrust != null =>
          'Folder not trusted: ${agentTitle(agent)} doesn’t load these in '
              'the assistant’s home. Add a server under Yours instead.',
        _ when home =>
          'Folder not trusted: ${agentTitle(agent)} loads these only in a '
              'folder it trusts, and trusting the home would change its '
              'own settings.',
        _ when agentWords(agent).mcpTerminalTrust != null =>
          'Folder not trusted in ${agentTitle(agent)}: '
              '${agentWords(agent).mcpTerminalTrust!}',
        _ when agentWords(agent).mcpTrust != null =>
          'Folder not trusted: ${agentWords(agent).mcpTrust!}, then Check '
              'again.',
        final command? =>
          'Folder not trusted: run $command here in a terminal and trust '
              'it, then Check again.',
        null =>
          'Folder not trusted: trust it in ${agentTitle(agent)}, then Check '
              'again.',
      };

  List<McpServer> servers = [];

  /// Whether the agent trusts the folder, so loads its project's servers,
  /// as the daemon says (ListMcpServersResponse.folder_trusted, API 157);
  /// null for an agent with no folder trust of its own (Claude's, Ante's)
  /// and until the daemon has said.
  bool? folderTrusted;
  bool loaded = false;
  bool checking = false;
  String error = ''; // why the list or the check failed

  bool _again = false; // refresh once the running one is done
  bool _stale = false; // refresh when next asked for: another folder's changed
  DateTime? _at; // when the last refresh ended
  late final _back = LoadAgain(daemon, () => unawaited(refresh()));

  Future<void> refresh() async {
    if (checking) {
      _again = true;
      return;
    }
    checking = true;
    _back.cancel();
    notifyListeners();
    do {
      _again = false;
      try {
        _take(await _list(false));
        _take(await _list(true), checked: true);
      } on Object catch (e) {
        _unchecked();
        error = errorText(e);
        if (!_again) _back.failed(e);
      }
    } while (_again);
    checking = false;
    _at = DateTime.now();
    notifyListeners();
  }

  /// After a change here: the agent's other folders' lists may be out of
  /// date too. One shown, or being read, is asked for again now; the rest
  /// when next asked for (of). They stay the folders' lists, each only
  /// ever made once: one dropped would stay on agentList's listeners for
  /// good, and a view still holding it would never hear of a change.
  void changed() {
    // A copy: a refresh tells its listeners at once, which may ask for
    // another folder's list.
    for (final MapEntry(key: (a, _), value: l) in _byFolder.entries.toList()) {
      if (l != this && a == agent) l._askAgain();
    }
    unawaited(refresh());
  }

  Future<ListMcpServersResponse> _list(bool check) =>
      daemon.client.listMcpServers(
        ListMcpServersRequest(folder: folder, checkHealth: check, agent: agent),
      );

  /// Takes [r]'s servers. After a check ([checked]) one it left without a
  /// state wasn't checked: PiG's list leaves out a project's servers it
  /// doesn't load, and one in a folder trusted only by its
  /// defaultProjectTrust "always" (docs/facts/pig.md).
  void _take(ListMcpServersResponse r, {bool checked = false}) {
    servers = r.servers;
    folderTrusted = r.hasFolderTrusted() ? r.folderTrusted : null;
    if (checked || r.checkError.isNotEmpty) _unchecked();
    error = r.checkError;
    loaded = true;
    notifyListeners();
  }

  /// A check that failed, or a call cut short, leaves the servers
  /// unchecked, not "Checking…".
  void _unchecked() => servers = [
    for (final s in servers)
      if (s.state.isEmpty) s.deepCopy()..state = 'unknown' else s,
  ];

  /// The servers the agent uses: none hidden by one of the same name.
  Iterable<McpServer> get used => servers.where((s) => !s.shadowed);
}

/// The scopes in the order the view shows them: its heading and what it
/// means.
const scopes = {
  'user': ('User', 'Yours, in every folder.'),
  'project': (
    'Project',
    'The repository’s .mcp.json, shared with everyone on it.',
  ),
  'local': ('Local', 'Yours, in this project only.'),
  'plugin': (
    'Plugins',
    'From installed plugins: turn them on and off in Skills.',
  ),
  'claudeai': (
    'claude.ai',
    'Connectors from your claude.ai account: change them at '
        'claude.ai/customize/connectors.',
  ),
  'other': ('Other', 'From settings Nushi doesn’t read, such as managed ones.'),
};

/// [scope]'s heading and what it means for [agent]: [scopes]', but a
/// project's file where the agent keeps it elsewhere ([agentWords]'
/// mcpProjectFile: PiG's own folder's file), or its own words where it
/// reads more than one (mcpProjectAbout: Ante's).
(String, String) scopeOf(String agent, String scope) =>
    switch ((scope, agentWords(agent).mcpProjectFile)) {
      ('project', _) when agentWords(agent).mcpProjectAbout != null => (
        'Project',
        agentWords(agent).mcpProjectAbout!,
      ),
      ('project', final file?) => (
        'Project',
        '${capital(file)}, shared with everyone '
            'on it.',
      ),
      _ => scopes[scope] ?? (scope, ''),
    };

/// What a change to [file], [agent]'s for a project's servers, says beside
/// that everyone on the project shares it: Claude reads a .mcp.json too,
/// where that isn't [agent] itself. '' for another file, with a space
/// before it otherwise.
String claudesToo(String agent, String file) =>
    agentWords(agent).mcpProjectFile != null && file.endsWith('.mcp.json')
    ? ' Claude reads this file too.'
    : '';

/// A server's config, decoded; empty when it isn't a JSON object. A
/// repository's .mcp.json is anyone's, and the daemon passes its values
/// through as written, so the readers below check each one's type.
Map<String, dynamic> config(McpServer s) {
  try {
    return switch (jsonDecode(s.configJson)) {
      final Map<String, dynamic> m => m,
      _ => {},
    };
  } on FormatException {
    return {};
  }
}

/// "stdio", "http", "sse", ...: its "type", else stdio for a command and
/// http for a URL. The daemon sends every agent's in this shape.
String transport(Map<String, dynamic> c) => switch (c['type']) {
  final String t => t,
  _ => c['url'] == null ? 'stdio' : 'http',
};

/// Its command line, or its URL, as text whatever their types.
String target(Map<String, dynamic> c) => switch ((c['url'], c['args'])) {
  (final Object url, _) when transport(c) != 'stdio' => '$url',
  (_, final List<Object?> args) => [c['command'], ...args].join(' '),
  (_, final Object args) => '${c['command']} $args',
  _ => '${c['command']}',
};

/// Its env vars and headers, values masked as the daemon sends them.
String secrets(Map<String, dynamic> c) => [
  if (c['env'] case final Map<Object?, Object?> env)
    for (final k in env.keys) '$k=••••',
  if (c['headers'] case final Map<Object?, Object?> headers)
    for (final k in headers.keys) '$k: ••••',
].join('  ');

/// A server's state in words, and its color.
(String, Color) stateOf(McpServer s, Tokens t) => switch (s.state) {
  _ when s.untrusted => ('Folder not trusted', t.needs),
  _ when s.off => ('Off', t.idle),
  'connected' => ('Connected', t.done),
  'failed' => ('Failed to connect', t.crashed),
  'needs_auth' => ('Needs login', t.needs),
  'pending' when s.approved => ('Approved, folder not trusted', t.needs),
  'pending' => ('Waiting for approval', t.needs),
  'disabled' => ('Off', t.idle),
  '' => ('Checking…', t.textMuted),
  'unknown' => ('Not checked', t.textMuted),
  _ => (s.detail, t.textMuted),
};

/// Whether [s]'s state is on its way: the check is running and hasn't
/// said of it yet ([stateOf]'s "Checking…"; a server whose check ended
/// without a word is "Not checked").
bool checkingOf(McpServer s) => s.state.isEmpty && !s.untrusted && !s.off;

/// A server's state as a pill's tone, as Settings shows a state (Jira's
/// and GitHub's accounts alike): working, failed, waiting on you, or
/// quiet for off and not known yet.
NoteTone toneOf(McpServer s) => switch (s.state) {
  _ when s.untrusted => NoteTone.needs,
  _ when s.off => NoteTone.quiet,
  'connected' => NoteTone.done,
  'failed' => NoteTone.crashed,
  'needs_auth' || 'pending' => NoteTone.needs,
  _ => NoteTone.quiet,
};

/// A server's state as a dot: filled once known, a ring until then or
/// while it is off. [ready]: a project server of the assistant's home
/// that only a terminal asks about, which its chat loads (McpHome.ready).
class McpDot extends StatelessWidget {
  const new(this.server, {super.key, this.ready = false});

  final McpServer server;
  final bool ready;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final (word, color) = ready ? ('Ready', t.done) : stateOf(server, t);
    // Untrusted, it isn't used: a ring, as an off one's.
    final ring =
        server.untrusted ||
        server.off ||
        ['', 'disabled', 'unknown'].contains(server.state);
    return tooltip(
      context,
      server.detail.isEmpty || server.untrusted || ready
          ? word
          : '$word: ${server.detail}',
      Container(
        width: 7,
        height: 7,
        margin: const EdgeInsets.all(2),
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: ring ? null : color,
          border: ring ? Border.all(color: color, width: 1.5) : null,
        ),
      ),
    );
  }
}
