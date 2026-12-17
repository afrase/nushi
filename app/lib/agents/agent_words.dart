/// An agent's own names for what Nushi shows of it, where they differ by
/// agent: the command that manages its MCP servers, the one that manages
/// its plugins, the setting that turns its built-in skills off, where a
/// project's MCP servers are kept when it isn't the repository's
/// .mcp.json, how it calls its MCP servers' tools when that isn't as
/// tools of its own, what a server says that one of another scope of its
/// name hides when the agent merges the two rather than using one, and
/// its program as typed in a terminal. Wording
/// only, keyed by name as per-agent words may be (ADR 0077): nothing is
/// shown or offered by it. Null where Nushi doesn't know the agent's, and
/// the words then go without.
typedef AgentWords = ({
  String? mcpCommand,
  String? pluginCommand,
  String? builtInSetting,
  String? mcpProjectFile,
  String? mcpCalls,
  String Function(String scope)? mcpMerged,
  String? command,
});

/// [agent]'s own names, as [AgentWords] says.
AgentWords agentWords(String agent) => switch (agent) {
  'claude' => (
    mcpCommand: '/mcp',
    pluginCommand: '/plugin',
    builtInSetting: 'disableBundledSkills',
    mcpProjectFile: null,
    mcpCalls: null,
    mcpMerged: null,
    command: 'claude',
  ),
  'pig' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .pig/mcp.json',
    mcpCalls: null,
    mcpMerged: null,
    command: 'pig',
  ),
  // A project's servers are listed read-only (docs/facts/codex.md).
  'codex' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'the project’s .codex/config.toml',
    mcpCalls: null,
    // docs/facts/codex.md: entries of one name are merged key by key.
    mcpMerged: _codexMerged,
    command: 'codex',
  ),
  // Its MCP servers aren't listed (docs/facts/antigravity.md), so only
  // its program and where a project keeps them.
  'antigravity' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .agents/mcp_config.json',
    mcpCalls: null,
    mcpMerged: null,
    command: 'agy',
  ),
  'freehand' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    // docs/facts/freehand.md: no MCP tool of its own, no prompt.
    mcpCalls: 'Freehand calls MCP tools from its bash tool, without asking.',
    mcpMerged: null,
    command: 'freehand',
  ),
  _ => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    mcpCalls: null,
    mcpMerged: null,
    command: null,
  ),
};

/// What one of Codex's servers says that a higher layer's of its name
/// (its [scope]'s group) is merged with.
String _codexMerged(String scope) =>
    'Merged into the $scope one of the same name: its keys win';
