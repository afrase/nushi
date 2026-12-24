/// An agent's own names for what Nushi shows of it, where they differ by
/// agent: the command that manages its MCP servers, the one that manages
/// its plugins, the setting that turns its built-in skills off, where a
/// project's MCP servers are kept when it isn't the repository's
/// .mcp.json (and what its Project group says when it reads more than
/// that one file), how it calls its MCP servers' tools when that isn't as
/// tools of its own, what a server says that one of another scope of its
/// name hides when the agent merges the two rather than using one, what
/// a project's servers do in a folder a terminal's agent doesn't trust
/// when Nushi's chats load them anyway, how a token stays out of a
/// project's file, and its program as typed in a terminal. Wording
/// only, keyed by name as per-agent words may be (ADR 0077): nothing is
/// shown or offered by it. Null where Nushi doesn't know the agent's, and
/// the words then go without.
typedef AgentWords = ({
  String? mcpCommand,
  String? pluginCommand,
  String? builtInSetting,
  String? mcpProjectFile,
  String? mcpProjectAbout,
  String? mcpCalls,
  String Function(String scope)? mcpMerged,
  String? mcpTerminalTrust,
  String? mcpTokenFromEnv,
  String? command,
});

/// [agent]'s own names, as [AgentWords] says.
AgentWords agentWords(String agent) => switch (agent) {
  'claude' => (
    mcpCommand: '/mcp',
    pluginCommand: '/plugin',
    builtInSetting: 'disableBundledSkills',
    mcpProjectFile: null,
    mcpProjectAbout: null,
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'claude',
  ),
  'pig' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .pig/mcp.json',
    mcpProjectAbout: null,
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'pig',
  ),
  'codex' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'the project’s .codex/config.toml',
    mcpProjectAbout: null,
    mcpCalls: null,
    // docs/facts/codex.md: entries of one name are merged key by key.
    mcpMerged: _codexMerged,
    // docs/facts/codex.md: Nushi opens each thread trusted; a terminal's
    // Codex loads a project's file once your config.toml trusts it.
    mcpTerminalTrust:
        'Codex chats in Nushi use a project’s servers. Codex in a terminal '
        'uses them once you trust this folder there.',
    // Its own keys that name an environment variable rather than hold a
    // value (docs/facts/codex.md).
    mcpTokenFromEnv:
        'Codex can take one from your environment by its name: '
        'env_vars or bearer_token_env_var, in Edit as JSON.',
    command: 'codex',
  ),
  // Its MCP servers aren't listed (docs/facts/antigravity.md), so only
  // its program and where a project keeps them.
  'antigravity' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .agents/mcp_config.json',
    mcpProjectAbout: null,
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'agy',
  ),
  // From Ante 0.4.1 (docs/facts/ante.md): the nearest .ante/settings.json,
  // where Nushi adds one, and the nearest .mcp.json, Claude's too.
  'ante' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'the nearest .ante/settings.json',
    mcpProjectAbout:
        'The nearest .ante/settings.json and .mcp.json, shared with everyone '
        'on the repository. Claude reads .mcp.json too.',
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'ante',
  ),
  'freehand' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    mcpProjectAbout: null,
    // docs/facts/freehand.md: no MCP tool of its own, no prompt.
    mcpCalls: 'Freehand calls MCP tools from its bash tool, without asking.',
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'freehand',
  ),
  // It has no MCP servers yet (docs/facts/deshi.md), so only its program.
  'deshi' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    mcpProjectAbout: null,
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: 'deshi',
  ),
  _ => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    mcpProjectAbout: null,
    mcpCalls: null,
    mcpMerged: null,
    mcpTerminalTrust: null,
    mcpTokenFromEnv: null,
    command: null,
  ),
};

/// What one of Codex's servers says that a higher layer's of its name
/// (its [scope]'s group) is merged with.
String _codexMerged(String scope) =>
    'Merged into the $scope one of the same name: its keys win';
