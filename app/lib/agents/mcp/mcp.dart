import 'dart:async';
import 'dart:math';

import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_actions.dart';
import 'package:nushi/agents/mcp/mcp_agent.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/agents/scope_bar.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// Settings › MCP servers: the folder's path bar, then the servers of
/// each installed agent the daemon says Nushi reads them for (Agent.mcp;
/// one whose CLI is gone has no part, though its config stays), in the
/// groups its McpShape offers (Claude's user, project and local; Ante's
/// yours only; PiG's yours and the folder's own; Codex's yours and a
/// project's, read-only from an older daemon), each with its state,
/// transport and command or URL (secrets masked). "Reading…" until the
/// daemon has said who is installed as the page opens (from what it
/// remembers of each CLI, so at once: API 185); Check again has it ask
/// every CLI again before it checks. One installed or removed while the
/// app ran shows as it is now, as the New chat dialog's agents do, and
/// one removed never shows a check that failed for want of its CLI.
class McpView extends StatefulWidget {
  const new({required this.daemon, required this.folder, super.key});

  final Daemon daemon;
  final String folder;

  /// What the group of an agent with yours only says: it also has no off
  /// switch.
  static String userOnlyAbout(String title) =>
      'Yours, in every folder: $title reads no project’s MCP servers. It has '
      'no off switch (remove a server instead), and a change applies to new '
      '$title sessions.';

  @override
  State<McpView> createState() => _McpViewState();
}

class _McpViewState extends State<McpView> {
  /// Whether the page's own ListAgents has answered (or failed, leaving
  /// the agents as the app last heard): until then no list is made nor
  /// checked, since the check of one removed meanwhile fails at once,
  /// drawing its part in red before it goes.
  bool _listed = false;

  /// Whether Check again is listing the agents, before it checks those
  /// still installed.
  bool _relisting = false;

  @override
  void initState() {
    super.initState();
    unawaited(
      _listAgents(remembered: true).then((_) {
        if (mounted) setState(() => _listed = true);
      }),
    );
  }

  /// The agents as they are now; failing, as they were.
  Future<void> _listAgents({bool remembered = false}) => listAgents(
    widget.daemon.client,
    remembered: remembered,
  ).onError((_, _) {});

  /// Check again: the agents listed first (one removed goes, one installed
  /// comes, its list read as it's made), then the lists of the others
  /// checked, but one that's at it already.
  Future<void> _checkAgain() async {
    setState(() => _relisting = true);
    await _listAgents();
    if (!mounted) return;
    setState(() => _relisting = false);
    final d = widget.daemon;
    await Future.wait([
      for (final a in mcpAgents)
        if (McpServers.of(d, widget.folder, agent: a.name) case final l
            when !l.checking)
          l.refresh(),
    ]);
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: agentList,
    builder: (context, known, _) {
      final theme = NushiTheme.of(context);
      final muted = theme.ui(theme.t.textMuted, size: 12);
      final agents = [for (final a in mcpAgents) a.name];
      if (!_listed || agents.isEmpty) {
        return SettingsPage(
          title: 'MCP servers',
          children: [
            if (!_listed || known.isEmpty)
              const BusyWords('Reading…')
            else
              Text(
                'No installed agents support MCP setup in Nushi',
                style: muted,
              ),
          ],
        );
      }
      final d = widget.daemon;
      return _Lists(
        d,
        widget.folder,
        [for (final a in agents) McpServers.of(d, widget.folder, agent: a)],
        relisting: _relisting,
        onCheck: () => unawaited(_checkAgain()),
      );
    },
  );
}

/// The page of [lists], one per agent with MCP.
class _Lists extends StatelessWidget {
  const new(
    this.daemon,
    this.folder,
    this.lists, {
    required this.relisting,
    required this.onCheck,
  });

  final Daemon daemon;
  final String folder;
  final List<McpServers> lists;

  /// Whether Check again is listing the agents: busy as a check is.
  final bool relisting;
  final VoidCallback onCheck;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ListenableBuilder(
      listenable: Listenable.merge(lists),
      builder: (context, _) {
        final checking = relisting || lists.any((l) => l.checking);
        return SettingsPage(
          title: 'MCP servers',
          actions: [
            if (checking) const BusyWords('Checking…'),
            Button(label: 'Check again', onPressed: checking ? null : onCheck),
            if (lists.length == 1)
              Button(
                label: 'Add server',
                icon: Icons.add,
                onPressed: () => mcpForm(context, lists.single),
              )
            else
              MenuButton(
                label: 'Add server',
                icon: Icons.add,
                entries: [
                  for (final l in lists)
                    MenuEntry(
                      'For ${agentTitle(l.agent)}…',
                      onPick: () => mcpForm(context, l),
                      running: '',
                    ),
                ],
              ),
          ],
          children: [
            ScopeBar(daemon: daemon, folder: folder, onFolder: daemon.showMcp),
            // The assistant's home: whom its servers reach.
            if (daemon.isAssistantHome(folder))
              Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Text(
                  homeLine,
                  style: theme.ui(t.textSecondary, size: 12),
                ),
              ),
            const SizedBox(height: 8),
            // Each agent's part, even one alone: whose servers these
            // are. One alone doesn't fold: it's all the page holds.
            for (final (i, list) in lists.indexed)
              McpAgent(
                key: ValueKey(list.agent),
                list: list,
                first: i == 0,
                foldable: lists.length > 1,
                body: [
                  if (list.error.isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(left: 2, bottom: 12),
                      child: Text(
                        list.error,
                        style: theme.ui(t.crashed, size: 12),
                      ),
                    ),
                  ..._groups(list),
                ],
              ),
          ],
        );
      },
    );
  }
}

/// [list]'s groups: Yours alone for an agent with no project's servers,
/// else each scope [_shows] in its shape's order; in the assistant's home
/// in its words (McpHome.groupOf).
List<Widget> _groups(McpServers list) => [
  if (list.userOnly)
    _Group(
      list,
      'user',
      list.inHome ? 'Yours' : 'User',
      _withCalls(McpView.userOnlyAbout(agentTitle(list.agent)), list.agent),
    )
  else
    for (final scope in scopes.keys)
      if (_shows(list, scope))
        switch (list.groupOf(scope)) {
          (final title, final about) => _Group(
            list,
            scope,
            title,
            switch (scope) {
              'plugin' => _withPluginCommand(about, list.agent),
              'user' => _withCalls(about, list.agent),
              _ when list.readOnly(scope) => _withOwnFile(about, list.agent),
              _ => about,
            },
          ),
        },
];

/// Whether [list]'s page has a group for [scope]: each scope its agent's
/// shape offers, one it lists servers in, and one only the check fills
/// (McpShape.checked_scopes: Claude's plugins' servers and claude.ai
/// connectors), which keeps its place while empty, not to move the page
/// when the check ends. In the assistant's home, not one it can't add in
/// and not claude.ai, unless a server is there (McpHome.offers and
/// keepsChecked).
bool _shows(McpServers list, String scope) =>
    list.shape.scopes.contains(scope) && list.offers(scope) ||
    list.servers.any((s) => s.scope == scope) ||
    list.shape.checkedScopes.contains(scope) && list.keepsChecked(scope);

/// [about] with how [agent]'s plugins are added, in its own command's
/// words ([agentWords]), as the Skills view's Plugins group says it.
String _withPluginCommand(String about, String agent) => switch (agentWords(
  agent,
).pluginCommand) {
  final command? => '$about Add them with $command in ${agentTitle(agent)}.',
  null => about,
};

/// [about] with where a read-only scope's servers change
/// (McpServers.readOnly, an older daemon's Codex's project): in their
/// file, since that daemon changed only yours.
String _withOwnFile(String about, String agent) =>
    '$about Change them in that file: ${agentTitle(agent)} itself changes '
    'only yours.';

/// [about] with how [agent] calls its servers' tools, where that isn't as
/// tools of its own ([agentWords]' mcpCalls: Freehand's bash tool).
String _withCalls(String about, String agent) =>
    switch (agentWords(agent).mcpCalls) {
      final calls? => '$about $calls',
      null => about,
    };

/// One scope's servers, under its heading.
class _Group extends StatelessWidget {
  const new(this.list, this.scope, this.title, this.about);

  final McpServers list;
  final String scope;
  final String title;
  final String about;

  @override
  Widget build(BuildContext context) {
    // A scope only the check fills (plugins' servers, connectors) is
    // "Checking…" while it runs.
    final later = list.shape.checkedScopes.contains(scope) || !list.loaded;
    final theme = NushiTheme.of(context);
    // Once for the project's group, not on each row (each keeps only its
    // pill), by the daemon's word: also before the folder has a server.
    final untrusted = scope == 'project' && list.folderTrusted == false;
    // An agent with no server at all says how to add the first, once.
    final first = scope == 'user' && list.loaded && list.servers.isEmpty
        ? 'None yet. Choose Add server at the top to add one.'
        : 'None';
    return SettingsGroup(
      title: title,
      about: about,
      footer: untrusted
          ? Text(
              McpServers.untrustedNote(list.agent, home: list.inHome),
              style: theme.ui(theme.t.textSecondary, size: 12),
            )
          : null,
      empty: later && list.checking ? 'Checking…' : first,
      busy: later && list.checking,
      children: [
        for (final s in list.servers)
          if (s.scope == scope) _Row(list, s, shadowedBy: _winner(s)),
      ],
    );
  }

  /// The scope of the server that hides [s], if one does.
  String? _winner(McpServer s) => !s.shadowed
      ? null
      : list.used
            .where((u) => u.name == s.name)
            .map((u) => list.groupOf(u.scope).$1)
            .firstOrNull;
}

/// A server: its state, name, transport and command or URL, why it
/// failed or wasn't checked, and its masked env vars and headers.
class _Row extends StatelessWidget {
  const new(this.list, this.server, {this.shadowedBy});

  final McpServers list;
  final McpServer server;
  final String? shadowedBy;

  /// The row's width from which it's one line: the name, transport, command
  /// or URL, state, switch and ⋯ side by side. Narrower, it's two lines,
  /// the state and the switch under the name.
  static const oneLine = 600.0;

  /// Under [oneLine], the width from which the state and the switch share
  /// the second line; narrower, each has a line of its own.
  static const twoLines = 300.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final c = config(server);
    final hidden = secrets(c);
    final shadowed = shadowedBy != null;
    final untrusted = server.untrusted;
    final off = !untrusted && (server.off || server.state == 'disabled');
    final failed = server.state == 'failed' && server.detail.isNotEmpty;
    // What to know before signing in: that its key was refused, or what the
    // server says (Deshi's).
    final login = server.state == 'needs_auth' && server.detail.isNotEmpty;
    // Why it wasn't checked (Freehand's persistent server), when the
    // daemon says: else "Not checked" looks like a check that broke.
    final unchecked = server.state == 'unknown' && server.detail.isNotEmpty;
    final (word, _) = list.stateIn(server, t);
    // The home's Ready says why on hover.
    final tip = list.ready(server) ? list.readyTip : '';
    final dim = shadowed || off ? 0.5 : 1.0;
    final dot = shadowed
        ? const SizedBox(width: 11)
        : McpDot(server, ready: list.ready(server));
    final name = Text(
      server.name,
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(t.text, weight: FontWeight.w500),
    );
    final kind = Text(
      transport(c),
      maxLines: 1,
      softWrap: false,
      overflow: TextOverflow.ellipsis,
      style: theme.code(t.textMuted, size: 11),
    );
    final where = tooltip(
      context,
      server.source,
      Text(
        target(c),
        maxLines: 1,
        softWrap: false,
        overflow: TextOverflow.ellipsis,
        style: theme.code(t.textSecondary, size: 11.5),
      ),
    );
    final pill = NotePill(
      word,
      tone: list.toneIn(server),
      busy: checkingOf(server),
      tip: tip,
    );
    // Two lines, a long state ("Approved, folder not trusted") can be cut
    // to leave the switch its room: its words whole on hover.
    final narrowPill = NotePill(
      word,
      tone: list.toneIn(server),
      busy: checkingOf(server),
      tip: tip.isEmpty ? word : tip,
    );
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          LayoutBuilder(
            builder: (context, box) => box.maxWidth >= _Row.oneLine
                ? Row(
                    children: [
                      Expanded(
                        child: Opacity(
                          opacity: dim,
                          child: Row(
                            children: [
                              dot,
                              const SizedBox(width: 8),
                              name,
                              const SizedBox(width: 8),
                              kind,
                              const SizedBox(width: 10),
                              Expanded(child: where),
                              if (!shadowed) ...[
                                const SizedBox(width: 12),
                                pill,
                              ],
                            ],
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      McpActions(list, server),
                    ],
                  )
                // Too narrow for one line: the name, transport and command
                // or URL on the first (the name kept whole as long as it
                // fits the line, the rest giving way), the state and the
                // switch under the name, the switch and ⋯ at the right
                // edge whatever the state, so nothing moves as a check ends.
                : Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: 6,
                    children: [
                      Opacity(
                        opacity: dim,
                        child: Row(
                          children: [
                            dot,
                            const SizedBox(width: 8),
                            ConstrainedBox(
                              constraints: BoxConstraints(
                                maxWidth: max(0, box.maxWidth - 19),
                              ),
                              child: name,
                            ),
                            Flexible(
                              child: Padding(
                                padding: const EdgeInsets.only(left: 8),
                                child: kind,
                              ),
                            ),
                            Expanded(
                              flex: 4,
                              child: Padding(
                                padding: const EdgeInsets.only(left: 10),
                                child: where,
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (box.maxWidth >= _Row.twoLines)
                        Padding(
                          padding: const EdgeInsets.only(left: 19),
                          child: Row(
                            children: [
                              Expanded(
                                child: Opacity(
                                  opacity: dim,
                                  child: Align(
                                    alignment: Alignment.centerLeft,
                                    child: shadowed ? null : narrowPill,
                                  ),
                                ),
                              ),
                              const SizedBox(width: 6),
                              McpActions(list, server),
                            ],
                          ),
                        )
                      else ...[
                        // Narrower still: the state on a line of its own,
                        // the switch and ⋯ under it at the right edge.
                        Padding(
                          padding: const EdgeInsets.only(left: 19),
                          child: Opacity(
                            opacity: dim,
                            child: Align(
                              alignment: Alignment.centerLeft,
                              child: shadowed
                                  ? const SizedBox(height: NotePill.height)
                                  : narrowPill,
                            ),
                          ),
                        ),
                        Align(
                          alignment: Alignment.centerRight,
                          child: McpActions(list, server),
                        ),
                      ],
                    ],
                  ),
          ),
          // Each on its own line: why it isn't used, why its switch can't
          // act here (the daemon's words, or the assistant's home's), why
          // it failed (its own words, which can run to several lines) or
          // wasn't checked, its masked env vars and headers.
          for (final line in [
            // An agent that merges the two (Codex) says so ([AgentWords]).
            if (shadowed)
              Text(
                agentWords(list.agent).mcpMerged?.call(shadowedBy!) ??
                    'Not used: the $shadowedBy one has the same name',
                style: theme.ui(t.textMuted, size: 11.5),
              ),
            if (server.held.isNotEmpty)
              Text(server.held, style: theme.ui(t.textMuted, size: 11.5))
            else if (list.switchHeld(server))
              Text(homeNoSwitch, style: theme.ui(t.textMuted, size: 11.5)),
            if (failed)
              Text(server.detail, style: theme.ui(t.crashed, size: 11.5)),
            if (login)
              Text(server.detail, style: theme.ui(t.textSecondary, size: 11.5)),
            if (unchecked)
              Text(
                list.detailIn(server),
                style: theme.ui(t.textMuted, size: 11.5),
              ),
            if (hidden.isNotEmpty)
              Text(hidden, style: theme.code(t.textMuted, size: 11)),
          ])
            Opacity(
              opacity: shadowed || off ? 0.5 : 1,
              child: Padding(
                padding: const EdgeInsets.only(left: 19, top: 3),
                child: line,
              ),
            ),
        ],
      ),
    );
  }
}
