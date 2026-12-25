import 'package:nushi/agents/agent_words.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

// The assistant's home on the MCP page and in Today's card (ADR 0168,
// ADR 0021's 2026-12-13 amendment). A project server there goes in the
// home's own .mcp.json, which only the assistant's chat loads; what would
// write the agent's own config for the home (a local server, the switch
// that turns one of yours off for the home's project, a project server of
// an agent that loads them only behind its own trust) isn't offered, as
// the daemon refuses it.

/// What the MCP page says under its path bar on the assistant's home.
const homeLine =
    'In the assistant’s home, “This assistant only” limits servers to the '
    'assistant’s chat. “Yours” makes them available in every chat.';

/// What stands in a server's switch where the home can't have one: the
/// daemon's own way out of its refusal (errSwitchInHome), since turning
/// it off anywhere, a terminal too, would write the agent's own config
/// for the home.
const homeNoSwitch = 'Remove it, or keep it on.';

/// The assistant's home's rules for a list of its servers.
extension McpHome on McpServers {
  /// Whether the list is the assistant's home's.
  bool get inHome => daemon.isAssistantHome(folder);

  /// The scopes a server can be added in here: the agent's, but in the
  /// home no local one and no project one of an agent that loads them only
  /// in a folder it trusts (no approval of its own), the home's own first.
  List<String> get addScopes => !inHome
      ? shape.scopes
      : [
          if (shape.scopes.contains('project') && shape.approval) 'project',
          for (final s in shape.scopes)
            if (s != 'project' && s != 'local') s,
        ];

  /// Whether the page has an empty group for [scope] here: in the home,
  /// none for a scope it can't add in (a server already there still
  /// shows, in its group).
  bool offers(String scope) => !inHome || addScopes.contains(scope);

  /// Whether the page keeps an empty group for [scope], which only the
  /// check fills: in the home, not Claude's claude.ai connectors, which
  /// Nushi doesn't set up for the assistant (its data comes through MCP
  /// servers); one the check finds there still shows.
  bool keepsChecked(String scope) => !inHome || scope != 'claudeai';

  /// [scope]'s heading and what it means, in the home's words there.
  (String, String) groupOf(String scope) => switch (scope) {
    'project' when inHome => (
      'This assistant only',
      // One behind Nushi's trust card isn't loaded here (untrustedNote).
      agentWords(agent).mcpTrust == null
          ? 'The home’s .mcp.json: only the assistant’s chat loads it.'
          : 'The home’s .mcp.json.',
    ),
    'user' when inHome => (
      'Yours',
      'In every folder: every chat loads it, the assistant’s too.',
    ),
    _ => scopeOf(agent, scope),
  };

  /// Whether [s]'s switch would write the agent's own config for the
  /// home: a local server's, and one of yours whose switch reaches only
  /// the folder's project (Claude's disabledMcpServers in ~/.claude.json).
  bool switchHeld(McpServer s) =>
      inHome &&
      (s.scope == 'local' ||
          s.scope == 'user' &&
              shape.userSwitch == McpUserSwitch.MCP_USER_SWITCH_PROJECT);

  /// Whether [s] is a project server of the home that only a terminal
  /// asks about: the assistant's chat loads it as it is (docs/facts/
  /// claude.md), so it's ready, not waiting.
  bool ready(McpServer s) =>
      inHome &&
      shape.approval &&
      s.scope == 'project' &&
      s.state == 'pending' &&
      !s.off &&
      !s.untrusted;

  /// Why [ready] says Ready: what the chat does, not where the agent
  /// would ask, which in the home would write its own config.
  String get readyTip => 'The assistant’s chat loads it without asking.';

  /// [s]'s state in words and color, as [stateOf] but Ready for [ready].
  (String, Color) stateIn(McpServer s, Tokens t) =>
      ready(s) ? ('Ready', t.done) : stateOf(s, t);

  /// [s]'s state as a pill's tone, as [toneOf] but done for [ready].
  NoteTone toneIn(McpServer s) => ready(s) ? NoteTone.done : toneOf(s);

  /// Why [s] wasn't checked, in the home's words where the agent left it
  /// unchecked for want of trust: its own words send the user to run it
  /// in the home, which writes trust into its own config (~/.claude.json),
  /// and the assistant's chat loads it all the same.
  String detailIn(McpServer s) =>
      inHome && s.state == 'unknown' && s.detail.toLowerCase().contains('trust')
      ? '${agentTitle(agent)} checks your servers only in a folder it '
            'trusts. The assistant’s chat still loads them.'
      : s.detail;
}
