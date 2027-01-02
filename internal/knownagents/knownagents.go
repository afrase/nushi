// Package knownagents is the one table of the agents Nushi runs: each
// agent's harness (capabilities.go lists what each has) and its facts, as
// every feature takes them (finding and setting it up, its skills, its
// trust, its MCP servers: Claude's, Codex's, Ante's, PiG's, Freehand's and
// Deshi's). It is wiring, as cmd/nushid is: main builds the features from it,
// and the e2e tests run its harnesses on fake agents. What each agent does is in its own packages: internal/claude*, internal/codex*,
// internal/ante* (Ante's bridge too, ADR 0030), internal/omp*,
// internal/opencode*, internal/pi (Pi's and PiG's bridge, ADR 0039, 0078),
// internal/freehand*, internal/antigravity* and internal/deshi* (a library in
// the daemon's own process, ADR 0173).
package knownagents

import (
	"log/slog"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/agentproc"
	"github.com/afrase/nushi/internal/ante"
	"github.com/afrase/nushi/internal/antemcp"
	"github.com/afrase/nushi/internal/anteskills"
	"github.com/afrase/nushi/internal/antetrust"
	"github.com/afrase/nushi/internal/antigravity"
	"github.com/afrase/nushi/internal/antigravityskills"
	"github.com/afrase/nushi/internal/antigravitytrust"
	"github.com/afrase/nushi/internal/browser"
	"github.com/afrase/nushi/internal/claude"
	"github.com/afrase/nushi/internal/claudehistory"
	"github.com/afrase/nushi/internal/claudemcp"
	"github.com/afrase/nushi/internal/claudeskills"
	"github.com/afrase/nushi/internal/claudetrust"
	"github.com/afrase/nushi/internal/codex"
	"github.com/afrase/nushi/internal/codexmcp"
	"github.com/afrase/nushi/internal/codexskills"
	"github.com/afrase/nushi/internal/codextrust"
	"github.com/afrase/nushi/internal/deshi"
	"github.com/afrase/nushi/internal/deshimcp"
	"github.com/afrase/nushi/internal/deshiskills"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/skills"
	"github.com/afrase/nushi/internal/features/trust"
	"github.com/afrase/nushi/internal/freehand"
	"github.com/afrase/nushi/internal/freehandmcp"
	"github.com/afrase/nushi/internal/freehandskills"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/omp"
	"github.com/afrase/nushi/internal/ompskills"
	"github.com/afrase/nushi/internal/omptrust"
	"github.com/afrase/nushi/internal/opencode"
	"github.com/afrase/nushi/internal/opencodeskills"
	"github.com/afrase/nushi/internal/opencodetrust"
	"github.com/afrase/nushi/internal/pi"
	"github.com/afrase/nushi/internal/pigmcp"
	"github.com/afrase/nushi/internal/piskills"
)

// Harness is what chats run of an agent, and how it starts.
//
// One in the daemon's own process has no Start (Agent.Open).
type Harness interface {
	chats.Harness
	// Start starts it for a chat, as r says, from dir (the daemon's folder).
	Start(dir string, r model.AgentRun, h acp.Client, log *slog.Logger) (*agentproc.Agent, error)
}

// Agent is one agent Nushi runs.
type Agent struct {
	// Agent is how it is found (features/agents); its Name and Title are
	// its harness's.
	Agent agents.Agent
	// Open starts it in the daemon's own process, in place of its harness's
	// Start: env is the environment its commands run in (deshi, ADR 0173);
	// nil for every agent with a CLI.
	Open func(env func() []string) chats.Open
	// Harness is what its chats do, as far as that is the agent's own:
	// nothing that reads the agent's files or processes on this Mac. It's
	// what the e2e tests run, so they never read the user's.
	Harness chats.Harness
	// Local is Harness with what reads the agent's own files and processes
	// on this Mac (its history, its sessions open elsewhere, its forks),
	// which main runs: Harness itself when there's nothing to read.
	Local  chats.Harness
	Skills skills.Reader
	Trust  trust.Agent
	// Connections are the model servers it works with, which Settings shows
	// and changes; nil for every agent that signs in by itself.
	Connections *deshi.Host
	// Completer answers a request with no session, which makes chats' titles
	// (ADR 0182); nil: it can't.
	Completer chats.Completer
	// Saved reads the models it has saved, for a chat that doesn't exist yet;
	// nil: it can't say without a session.
	Saved chats.SavedModelReader
	// MCP is its MCP servers' config, which Settings shows and changes;
	// nil: none. run is how a chat would start it, for a check that runs
	// the agent.
	MCP func(run func() (model.AgentRun, error)) mcp.Config
	// Guard wraps each agent a chat starts, for an agent whose processes
	// must wait for each other (agy's, Gated); nil: none.
	Guard func(chats.Agent) chats.Agent
	// Deleted is told each session of a deleted chat, for Guard (agy's
	// gate then forgets it); nil: none.
	Deleted func(session string)
}

// All is every agent, in the order they're listed, the default (Claude)
// first. projects is the Claude projects folder its Local reads; ""
// reads Claude's own (in claude.ConfigDir) each time, as the daemon's
// environment has it then. Claude and Codex run through Nushi's Go agents
// (ADR 0066, 0142): no adapter, Node or set-up.
func All(projects string) []Agent {
	gate, host := &antigravity.Gate{}, &deshi.Host{}
	all := []Agent{
		{
			Harness: claude.Harness{}, Local: claudehistory.Local{Projects: projects, Workflows: claudehistory.NewRuns()},
			Agent:  agents.Agent{CLI: claude.CLI, SignedIn: claude.SignedIn},
			Skills: claudeskills.Claude{}, Trust: claudetrust.Trust{},
			MCP: func(func() (model.AgentRun, error)) mcp.Config { return claudemcp.Claude{} },
		},
		{
			Harness: codex.Harness{}, Local: codex.Local{},
			Agent:  agents.Agent{CLI: codex.CLI, Tested: codex.Tested, SignIn: "codex login", NoSignIn: codex.NoSignIn},
			Skills: codexskills.Codex{}, Trust: codextrust.Trust{},
			// Its servers are read, changed and checked through its own
			// app-server (config/read, config/batchWrite on a copy,
			// mcpServerStatus/list), signed in to by `codex mcp login`.
			MCP: func(run func() (model.AgentRun, error)) mcp.Config { return codexmcp.Codex{Run: run} },
		},
		{
			Harness: ante.Harness{}, Local: ante.Local{},
			Agent:  agents.Agent{CLI: ante.CLI, Also: ante.Also(), Min: ante.Min, Tested: ante.Tested},
			Skills: anteskills.Ante{}, Trust: antetrust.Trust{},
			// Its servers are checked by a throwaway `ante serve` and signed
			// in to by `ante` itself, each run as a chat's would be.
			MCP: func(run func() (model.AgentRun, error)) mcp.Config {
				return antemcp.Ante{Run: run, Spawn: func() (ante.Spawn, error) {
					r, err := run()
					if err != nil {
						return nil, err
					}
					return ante.Server(r.CLI, r.Env, nil), nil
				}}
			},
		},
		{
			Harness: omp.Harness{}, Local: omp.Local{},
			Agent:  agents.Agent{CLI: omp.CLI, Tested: omp.Tested},
			Skills: ompskills.OMP{}, Trust: omptrust.Trust{},
		},
		{
			Harness: opencode.Harness{}, Local: opencode.Local{},
			Agent:  agents.Agent{CLI: opencode.CLI, Min: opencode.Min, Tested: opencode.Tested},
			Skills: opencodeskills.OpenCode{}, Trust: opencodetrust.Trust{},
		},
		piFlavor(pi.Pi),
		piFlavor(pi.PiG),
		{
			Harness: freehand.Harness{}, Local: freehand.Harness{},
			Agent:  agents.Agent{CLI: freehand.CLI, Min: freehand.Min, Tested: freehand.Tested, Lacks: freehand.Lacks, SignIn: "freehand login"},
			Skills: freehandskills.Freehand{}, Trust: freehand.Trust{},
			// Its servers are read from its config.json and changed and
			// checked by its own `freehand mcp`, run as a chat's would be.
			MCP: func(run func() (model.AgentRun, error)) mcp.Config { return freehandmcp.Freehand{Run: run} },
		},
		{
			// agy signs in through its own browser login, which it runs
			// for an authenticate (ADR 0145), or in its terminal. Its
			// processes wait for each other's turns before they sign in
			// (ADR 0164).
			Harness: antigravity.Harness{}, Local: antigravity.Harness{}, Guard: Gated(gate), Deleted: gate.Forget,
			Agent: agents.Agent{CLI: antigravity.CLI, Also: antigravity.Also(), Min: antigravity.Min, Tested: antigravity.Tested,
				Version: antigravity.Version, SignIn: antigravity.CLI, NoSignIn: antigravity.NoSignIn},
			Skills: antigravityskills.Antigravity{}, Trust: antigravitytrust.Trust{},
		},
		{
			// deshi is a library: its chats run in the daemon, all on one
			// harness of the library's (ADR 0173).
			Harness: deshi.Harness{}, Local: deshi.Harness{}, Open: openDeshi(host), Connections: host, Completer: host, Saved: host,
			Agent:  agents.Agent{BuiltIn: host.Ready},
			Skills: deshiskills.Deshi{Host: host}, Trust: deshi.Trust{Host: host},
			// Its skills and MCP servers are read, changed, checked and
			// signed in to by the same one harness.
			MCP: func(func() (model.AgentRun, error)) mcp.Config {
				return deshimcp.Deshi{Host: host, Open: browser.Open}
			},
		},
	}
	for i := range all {
		info := all[i].Harness.Info()
		all[i].Agent.Name, all[i].Agent.Title = info.Name, info.Title
	}
	return all
}

// piFlavor is an agent of Pi's RPC mode. PiG's MCP servers are its own
// files, checked and signed in to by its CLI as a chat would run it;
// plain Pi has no MCP of its own.
func piFlavor(f pi.Flavor) Agent {
	h := pi.Harness{Flavor: f}
	a := Agent{
		Harness: h, Local: h,
		Agent:  agents.Agent{CLI: f.CLI, Min: f.Min, Tested: f.Tested},
		Skills: piskills.Skills{Flavor: f}, Trust: pi.Trust{},
	}
	if f.Own != "" { // --version names the Pi it ports
		a.Agent.Version = func(run func(bare []string, args ...string) ([]byte, error)) string {
			v, _ := f.ReadVersion(run)
			return v
		}
	}
	if f.Name == pi.PiG.Name {
		a.MCP = func(run func() (model.AgentRun, error)) mcp.Config { return pigmcp.PiG{Flavor: f, Run: run} }
	}
	return a
}
