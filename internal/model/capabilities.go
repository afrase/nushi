package model

// Capabilities is an inventory for the local session inspector.
type Capabilities struct {
	Native     []string
	Skills     []SkillCapability
	Servers    []ServerCapability
	Incomplete bool
}

// SkillCapability includes the effective search precedence and disclosure.
type SkillCapability struct {
	Name, File, Description, Scope, State, HiddenBy, Display string
}

// ServerCapability omits connection settings and credentials.
type ServerCapability struct {
	Name, Scope, Transport, State, Auth, Display string
	Tools                                        []CapabilityTool
}

// CapabilityTool is a definition supplied by a host or MCP server.
type CapabilityTool struct {
	Name, Description, Schema string
	Clipped                   bool
}

// Activity counts results at delivery, including work later rewound.
type Activity struct {
	SkillTokens, MCPTokens int64
	Skills                 []SkillActivity
	Tools                  []ToolActivity
}

// SkillActivity distinguishes explicit loads and verified file reads.
type SkillActivity struct {
	Name, File           string
	Loads, Reads, Tokens int64
}

// ToolActivity groups Bash, discovery and MCP calls separately.
type ToolActivity struct {
	Kind, Server, Tool                                                                 string
	Calls, Failed, Repeated, Truncated, ResultTokens, Bytes, WaitMS, Starts, StartupMS int64
}
