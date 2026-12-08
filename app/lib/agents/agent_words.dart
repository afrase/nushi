/// An agent's own names for what Nushi shows of it, where they differ by
/// agent: the command that manages its MCP servers, the one that manages
/// its plugins, the setting that turns its built-in skills off, where a
/// project's MCP servers are kept when it isn't the repository's
/// .mcp.json, how it calls its MCP servers' tools when that isn't as
/// tools of its own, and its program as typed in a terminal. Wording
/// only, keyed by name as per-agent words may be (ADR 0077): nothing is
/// shown or offered by it. Null where Nushi doesn't know the agent's, and
/// the words then go without.
typedef AgentWords = ({
  String? mcpCommand,
  String? pluginCommand,
  String? builtInSetting,
  String? mcpProjectFile,
  String? mcpCalls,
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
    command: 'claude',
  ),
  'pig' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .pig/mcp.json',
    mcpCalls: null,
    command: 'pig',
  ),
  // Its MCP servers aren't listed (docs/facts/antigravity.md), so only
  // its program and where a project keeps them.
  'antigravity' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: 'this folder’s .agents/mcp_config.json',
    mcpCalls: null,
    command: 'agy',
  ),
  'freehand' => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    // docs/facts/freehand.md: no MCP tool of its own, no prompt.
    mcpCalls: 'Freehand calls MCP tools from its bash tool, without asking.',
    command: 'freehand',
  ),
  _ => (
    mcpCommand: null,
    pluginCommand: null,
    builtInSetting: null,
    mcpProjectFile: null,
    mcpCalls: null,
    command: null,
  ),
};
