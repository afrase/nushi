import 'dart:math';

import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_home.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';

/// What can be done to a server, on its row: its on/off switch for the
/// project (a project server's Approve and Reject while it waits for
/// approval, for an agent whose shape has approval), "Log in" when it
/// needs a sign-in, and a menu with Edit…, Remove… (off, saying where it
/// changes, for a scope an older daemon changes only in its file) and,
/// for a server with a URL, Log out (off, saying why, for such a scope:
/// that Codex's logout read only your config). A project's server with a
/// URL the check didn't reach (Codex checks a project's only in a chat)
/// has Log in there too; in a folder the agent in a terminal doesn't
/// trust, both are off, saying so, since it signs in to a project's only
/// where it trusts the folder. An agent whose shape has no off switch has
/// no switch. Whether the agent can sign in or out is the daemon's to
/// say: needs_auth offers Log in, and a Log out it can't do fails with
/// its error.
class McpActions extends StatefulWidget {
  const new(this.list, this.server, {super.key});

  final McpServers list;
  final McpServer server;

  @override
  State<McpActions> createState() => _McpActionsState();
}

class _McpActionsState extends State<McpActions> {
  bool _working = false; // a change or a sign-in is under way

  McpServers get list => widget.list;
  McpServer get server => widget.server;

  Future<void> _do(Future<void> Function() call) async {
    setState(() => _working = true);
    await tryOrShow(context, () async {
      await call();
      list.changed();
    });
    if (mounted) setState(() => _working = false);
  }

  /// Why a read-only scope's server isn't changed here, and where it is.
  String get _ownFile {
    final file = server.source.isEmpty ? 'its file' : tildePath(server.source);
    return 'Change it in $file: ${agentTitle(list.agent)} itself changes '
        'only your servers.';
  }

  /// Why this row of a project's isn't changed here, or '' when it is: the
  /// project has the name in two files (Ante's .ante/settings.json and
  /// .mcp.json), and a change, asked for by name, goes to the one in use.
  String get _otherFile {
    if (server.scope != 'project' || !server.shadowed) return '';
    final used = list.servers
        .where(
          (s) => s.scope == 'project' && !s.shadowed && s.name == server.name,
        )
        .firstOrNull;
    if (used == null) return '';
    return 'Change it in ${tildePath(server.source)}: from here, '
        '${server.name} is changed in ${tildePath(used.source)}, '
        'the one in use.';
  }

  Future<void> _setOn(bool on) => _do(() => setServerOn(list, server, on: on));

  /// Why a project's server can't be signed in to or out of here, or ''
  /// when it can: the agent finds it only in a folder it trusts, which
  /// only it does (Codex's, where the daemon says its terminal doesn't);
  /// or, for an agent with neither a folder trust Nushi knows nor
  /// approvals (Ante's), only when run in the project's folder, which the
  /// daemon doesn't do (antemcp's projectOnly).
  String get _signInHeld {
    if (server.scope != 'project' || server.untrusted) return '';
    final title = agentTitle(list.agent);
    final command = agentWords(list.agent).command;
    if (list.folderTrusted == false) {
      final how = agentWords(list.agent).mcpTrust != null
          ? agentWords(list.agent).mcpTrust!
          : command == null
          ? 'trust it in $title first'
          : 'run $command here in a terminal and trust it first';
      return '$title signs in to a project’s server only in a folder it '
          'trusts: $how.';
    }
    if (list.folderTrusted == null && !list.shape.approval) {
      final where = command == null ? '' : ': run $command there in a terminal';
      return '$title signs in to a project’s server only when run in its '
          'folder, which Nushi doesn’t do$where.';
    }
    return '';
  }

  /// Why Log out can't act on this row, or '' when it can. Deshi's goes by
  /// name to the server in use in the folder (`Agent.builtIn`), so from
  /// another row of the name it would sign out of that one. What the other
  /// agents' own commands do then isn't known (docs/facts).
  String get _signOutHeld {
    if (!(knownAgents[list.agent]?.builtIn ?? false)) return '';
    if (server.untrusted) {
      return '${agentTitle(list.agent)} logs out of a project’s server only '
          'in a folder it trusts.';
    }
    // A project's that can't be used gives way to yours without hiding it.
    final broken = server.scope == 'project' && server.state == 'failed';
    if (!server.shadowed && !broken) return '';
    final used = list.used
        .where(
          (s) =>
              s.name == server.name && s.scope != server.scope && !s.untrusted,
        )
        .firstOrNull;
    if (used == null) return '';
    return 'Log out acts on the ${list.groupOf(used.scope).$1} one of the '
        'same name, which is in use here.';
  }

  /// What a removal says of the sign-in to it, or '': nothing where a
  /// server of the other scope has the same name and address, which keeps
  /// it.
  String get _signInGoes {
    final said = agentWords(list.agent).mcpRemoved;
    final url = config(server)['url'];
    if (said == null || transport(config(server)) == 'stdio') return '';
    final kept = list.servers.any(
      (s) =>
          s.name == server.name &&
          s.scope != server.scope &&
          !s.untrusted &&
          config(s)['url'] == url,
    );
    return kept ? '' : ' $said';
  }

  Future<void> _login() => _do(
    () => list.daemon.client.loginMcpServer(
      LoginMcpServerRequest(
        agent: list.agent,
        folder: list.folder,
        name: server.name,
      ),
    ),
  );

  Future<void> _remove() async {
    final (scope, about) = list.groupOf(server.scope);
    final words = list.userOnly
        ? 'It goes from your ${agentTitle(list.agent)} settings '
              '(${tildePath(server.source)}).'
        // A project's file named: an agent may read more than one
        // (Ante's .ante/settings.json and Claude's .mcp.json).
        : server.scope == 'project' &&
              !list.inHome &&
              server.source.startsWith('/')
        ? 'It goes from ${tildePath(server.source)}, shared with everyone '
              'on the project.${claudesToo(list.agent, server.source)}'
        : 'It goes from the $scope scope: ${about[0].toLowerCase()}'
              '${about.substring(1)}';
    final ok = await confirm(
      context,
      'Remove ${server.name}?',
      '$words$_signInGoes',
      'Remove',
      destructive: true,
    );
    if (!ok || !mounted) return;
    await _do(
      () => list.daemon.client.removeMcpServer(
        RemoveMcpServerRequest(
          agent: list.agent,
          folder: list.folder,
          scope: server.scope,
          name: server.name,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final daemon = list.daemon;
    final project = server.scope == 'project';
    // A URL's server may have a sign-in to forget, unless the agent has
    // none (Freehand's send static headers).
    final remote = transport(config(server)) != 'stdio' && !list.shape.noSignIn;
    // A project's server the agent signs in to only where Nushi doesn't
    // run it: signing in is held, saying why.
    final held = _signInHeld;
    final signInHeld = held.isNotEmpty;
    final readOnly = list.readOnly(server.scope) ? _ownFile : _otherFile;
    // A project's server the check didn't reach has its Log in here.
    final unchecked =
        remote &&
        project &&
        !server.untrusted &&
        server.state == 'unknown' &&
        !list.readOnly(server.scope);
    final menu = [
      // A scope the agent lists but changes only in its file (Codex's
      // project): Edit… and Remove… stay in their places, off, saying
      // where it changes; so do an unused row's whose name the project's
      // other file has too.
      if (readOnly.isNotEmpty)
        for (final label in ['Edit…', 'Remove…'])
          MenuEntry(label, tooltip: readOnly)
      else if ({'user', 'project', 'local'}.contains(server.scope)) ...[
        // A local server's edit in the home writes the agent's own config
        // for it; removing it is the way out ([homeNoSwitch]).
        if (!(list.inHome && server.scope == 'local'))
          MenuEntry(
            'Edit…',
            onPick: () => mcpForm(context, list, server: server),
            running: '',
          ),
        MenuEntry(
          'Remove…',
          onPick: _remove,
          guard: ('mcp', list.agent, list.folder, server.name),
          running: 'Removing ${server.name}…',
        ),
      ],
      if (unchecked && signInHeld)
        MenuEntry('Log in', tooltip: held)
      else if (unchecked)
        MenuEntry(
          'Log in',
          tooltip: 'Sign in through the browser',
          guard: ('mcp', list.agent, list.folder, server.name),
          running: 'Finish signing in to ${server.name} in the browser…',
          onPick: _login,
        ),
      if (remote && list.readOnly(server.scope))
        MenuEntry(
          'Log out',
          tooltip:
              '${agentTitle(list.agent)} can’t sign out of a project’s server '
              'from here: its logout reads only your servers.',
        )
      else if (remote && signInHeld)
        MenuEntry('Log out', tooltip: held)
      else if (remote && _signOutHeld.isNotEmpty)
        MenuEntry('Log out', tooltip: _signOutHeld)
      else if (remote)
        MenuEntry(
          'Log out',
          tooltip: 'Forget its sign-in',
          guard: ('mcp', list.agent, list.folder, server.name),
          running: 'Logging out of ${server.name}…',
          onPick: () => _do(
            () => daemon.client.logoutMcpServer(
              LogoutMcpServerRequest(
                agent: list.agent,
                folder: list.folder,
                name: server.name,
              ),
            ),
          ),
        ),
    ];
    Widget button(String label, VoidCallback onPressed, {String tip = ''}) =>
        tooltip(
          context,
          tip,
          Button(label: label, onPressed: _working ? null : onPressed),
        );
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_working && server.state == 'needs_auth')
          const BusyWords('Finish in the browser…')
        else if (server.state == 'needs_auth')
          button('Log in', _login),
        if (project &&
            !list.inHome &&
            list.shape.approval &&
            server.state == 'pending' &&
            !server.off &&
            !server.approved) ...[
          button(
            'Approve',
            () => _setOn(true),
            tip:
                'Chats here use it either way; ${agentTitle(list.agent)} in '
                'a terminal, once you trust the folder there.',
          ),
          button('Reject', () => _setOn(false)),
        ] else
          McpSwitch(list, server),
        if (menu.isNotEmpty)
          MenuIcon.line(
            LineIcon.more,
            size: 15,
            tooltip: 'More',
            entries: menu,
          ),
      ],
    );
  }
}

/// Turns [server] on or off for the folder's project.
Future<void> setServerOn(
  McpServers list,
  McpServer server, {
  required bool on,
}) => list.daemon.client.setMcpServerOn(
  SetMcpServerOnRequest(
    agent: list.agent,
    folder: list.folder,
    scope: server.scope,
    name: server.name,
    on: on,
  ),
);

/// The scopes whose servers Nushi turns on and off: a project server's
/// approval, a user or local one as /mcp does (ADR 0050).
const switchable = {'project', 'user', 'local'};

/// What turns a server on or off, and for where: a switch, with where it
/// reaches beside it ([label]): "in this project", or "in every folder"
/// for one of yours whose agent's switch is its own flag in your file
/// (McpShape.user_switch, PiG's), for the scopes Nushi can; otherwise a
/// note that only the agent in a terminal does (its own command, as
/// [agentWords] names it), or only where it's set for one the daemon
/// holds (Codex's Other); nothing for an agent whose shape has no off
/// switch, and an empty place for a server the agent doesn't load
/// (untrusted). A switch set in another file (off_by) is drawn off with
/// the reason as its tooltip; one the daemon says can't act here (held)
/// too, with no words of where it reaches (its row says why). On the
/// page the words sit in a slot of the longest's width, so the switches,
/// and the state pills before them, line up down the page whatever the
/// words or the agent. A change reaches a chat when it restarts, unless
/// the agent's words say otherwise ([AgentWords]' mcpApplies).
class McpSwitch extends StatelessWidget {
  const new(this.list, this.server, {super.key, this.label = true});

  final McpServers list;
  final McpServer server;
  final bool label;

  /// The words a switch's slot is as wide as the longest of; the
  /// assistant's home's too there.
  static const _words = ['in this project', 'in every folder'];
  static const List<String> _homeWords = [..._words, 'for the assistant'];

  Future<void> _set({required bool on}) async {
    await setServerOn(list, server, on: on);
    list.changed();
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final muted = theme.ui(theme.t.textMuted, size: 11);
    final title = agentTitle(list.agent);
    if (!list.shape.offSwitch) return const SizedBox.shrink();
    final slot = label ? _slot(context, muted, home: list.inHome) : 0.0;
    // One the agent doesn't load: its row says why, and there's nothing to
    // turn off until the folder is trusted. Its place stays.
    if (server.untrusted) {
      return SizedBox(width: label ? 14 + slot + Toggle.size.width : 0);
    }
    // In the assistant's home, a switch that would write the agent's own
    // config (McpHome.switchHeld): its room kept, so the states line up
    // down the page, and [homeNoSwitch] on hover (the page's row says it
    // under the server too).
    if (list.switchHeld(server)) {
      return tooltip(
        context,
        homeNoSwitch,
        SizedBox(
          width: label ? 14 + slot + Toggle.size.width : Toggle.size.width,
          height: Toggle.size.height,
        ),
      );
    }
    // In the home, the agent's own switch (/mcp) would write its config
    // for the home too, so the words keep to what's left: its whole
    // plugin, or keeping it on.
    if (!switchable.contains(server.scope) && list.inHome) {
      final plugin = server.scope == 'plugin';
      final or = plugin ? ', or turn off its whole plugin' : '';
      return tooltip(
        context,
        'In the assistant’s home turning it off would change $title’s own '
        'settings. Keep it on$or.',
        Padding(
          padding: const EdgeInsets.only(left: 6),
          child: Text(
            plugin ? 'Off only with its plugin' : 'Always on here',
            style: muted,
          ),
        ),
      );
    }
    // Set in a file the daemon says Nushi doesn't change (Codex's profile,
    // system or managed servers, held): off only there, wherever it is.
    if (!switchable.contains(server.scope) && server.held.isNotEmpty) {
      final where = server.source.startsWith('/')
          ? ': ${tildePath(server.source)}'
          : '';
      return tooltip(
        context,
        '$title turns this off only where it’s set$where.',
        Padding(
          padding: const EdgeInsets.only(left: 6),
          child: Text(
            label ? 'Off only where it’s set' : 'Set elsewhere',
            style: muted,
          ),
        ),
      );
    }
    if (!switchable.contains(server.scope)) {
      final command = agentWords(list.agent).mcpCommand;
      final withIt = command == null ? '' : ' with $command';
      return tooltip(
        context,
        '$title only lets you turn this off$withIt in a terminal'
        '${server.scope == 'plugin' ? ', or with its whole plugin' : ''}.',
        Padding(
          padding: const EdgeInsets.only(left: 6),
          child: Text(
            label
                ? 'Off only$withIt in a terminal'
                : '${command ?? 'Terminal'} only',
            style: muted,
          ),
        ),
      );
    }
    final held = server.held.isNotEmpty;
    final elsewhere = server.offBy.isNotEmpty;
    final everywhere =
        server.scope == 'user' &&
        list.shape.userSwitch == McpUserSwitch.MCP_USER_SWITCH_EVERYWHERE;
    final now = server.off ? 'Off' : 'On';
    final applies =
        agentWords(list.agent).mcpApplies ??
        'Chats pick up a change when they restart.';
    final file = server.source.isEmpty ? 'its file' : tildePath(server.source);
    final tip = held
        ? server.held
        : elsewhere
        ? 'Turned off in ${tildePath(server.offBy)}; turn it on there.'
        : everywhere
        ? '$now in every folder, for you only: set in $file. $applies'
        // A project server's switch whose file everyone on the
        // repository shares (McpShape.project_switch_shared, PiG's).
        : server.scope == 'project' && list.shape.projectSwitchShared
        ? '$now in this project, for everyone on it: set in $file. $applies'
        : server.scope == 'project' &&
              server.state == 'pending' &&
              !server.off &&
              !list.ready(server)
        ? 'Approved. $title in a terminal uses it once you trust the folder '
              'there.'
        : list.inHome
        ? '$now for the assistant. $applies'
        // A project server's switch that is kept beside its file, not in
        // it, for an agent with no approvals (Deshi's).
        : server.scope == 'project' && !list.shape.approval
        ? '$now in this project, for you only: $file stays as it is. $applies'
        : '$now in this project. $applies';
    return tooltip(
      context,
      tip,
      Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (label)
            Padding(
              padding: const EdgeInsets.only(left: 6, right: 8),
              child: SizedBox(
                width: slot,
                child: Text(
                  held
                      ? ''
                      : everywhere
                      ? 'in every folder'
                      : list.inHome
                      ? 'for the assistant'
                      : 'in this project',
                  textAlign: TextAlign.end,
                  maxLines: 1,
                  style: muted,
                ),
              ),
            ),
          SettingsSwitch(
            value: !server.off,
            run: held || elsewhere ? null : _set,
          ),
        ],
      ),
    );
  }

  /// The slot's width: the longest of [_words] in [style], as a Text
  /// draws it here (over the inherited style, as Text merges it).
  static double _slot(
    BuildContext context,
    TextStyle style, {
    required bool home,
  }) => (home ? _homeWords : _words)
      .map((w) => textWidth(context, w, style))
      .fold(0.0, max)
      .ceilToDouble();
}
