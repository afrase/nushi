package daemon

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/database"
	"github.com/afrase/nushi/internal/features/agents"
	"github.com/afrase/nushi/internal/features/chats"
	"github.com/afrase/nushi/internal/features/mcp"
	"github.com/afrase/nushi/internal/features/remote"
	"github.com/afrase/nushi/internal/features/servers"
	"github.com/afrase/nushi/internal/features/skills"
	"github.com/afrase/nushi/internal/features/trust"
	"github.com/afrase/nushi/internal/features/updates"
	"github.com/afrase/nushi/internal/features/usage"
	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/launchwatch"
	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/skillfile"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/terminal"
	"github.com/afrase/nushi/internal/tools"
	"github.com/afrase/nushi/internal/usersettings"
	"github.com/afrase/nushi/internal/webpush"
)

// MCPTools gives a chat's sessions the MCP server of Nushi's tools for it
// (ADR 0043), when it has any: exe (nushid) as `tools-mcp`, with the
// daemon's socket and the chat's key in its environment.
func MCPTools(t *tools.Service, exe, socket string) chats.Tools {
	return func(chat, agent string, issue *model.ChatIssue) []acp.MCPServer {
		g := tools.Grant{Chat: chat, Agent: agent, Issue: issue}
		if !t.HasTools(g) {
			return nil
		}
		return []acp.MCPServer{{Stdio: &acp.MCPServerStdio{Name: chats.ToolsServer, Command: exe, Args: []string{mcpserver.Command},
			Env: []acp.EnvVariable{{Name: mcpserver.SocketEnv, Value: socket}, {Name: mcpserver.KeyEnv, Value: t.Key(g)}}}}}
	}
}

// owned is a setting of the file that a service keeps in a file of its
// own too (remote access's relay, in remote.json; ADR 0166's 2026-12-15
// amendment): the file's value is given to it (use) as it changes and at
// start, and its own (have, as the file writes it) is moved into a file
// that has no such key.
type owned struct {
	id   string
	have func() json.RawMessage
	use  func(v json.RawMessage)
}

// ownedRelay is remote access's relay as an owned setting; Set writes a
// change of it into the file first (UseSettings), which then comes back
// through use.
func ownedRelay(set *usersettings.File, r *remote.Service) owned {
	r.UseSettings(func(relayURL string) error {
		var v json.RawMessage // none: the key taken out
		if relayURL != "" {
			v, _ = json.Marshal(relayURL)
		}
		_, err := set.Edit([]usersettings.Change{{ID: usersettings.Relay, Value: v}})
		return err
	})
	return owned{
		id: usersettings.Relay,
		have: func() json.RawMessage {
			if relayURL := r.Get().Relay; relayURL != "" {
				v, _ := json.Marshal(relayURL)
				return v
			}
			return json.RawMessage("null")
		},
		use: func(v json.RawMessage) {
			r.UseRelay(usersettings.Str(map[string]json.RawMessage{usersettings.Relay: v}, usersettings.Relay))
		},
	}
}

// takeOwned gives each owned setting's service the file's value at
// start, a value it can't take as its default; where the file has no
// such key, a value of the service's own that isn't the default is moved
// in, only where the file has none, as ADR 0166's move. A file that has
// never read leaves each service on its own value: the move waits for
// the next start.
func takeOwned(set *usersettings.File, settings []owned) {
	st, _ := set.State()
	if !st.Read {
		return
	}
	var moves []usersettings.Change
	for _, o := range settings {
		if st.Text.Has(o.id) {
			o.use(usersettings.Value(st.Values, o.id))
			continue
		}
		if s, _ := usersettings.Lookup(o.id); !s.IsDefault(o.have()) {
			moves = append(moves, usersettings.Change{ID: o.id, Value: o.have(), IfMissing: true})
		}
	}
	if len(moves) == 0 {
		return
	}
	if _, err := set.Edit(moves); err != nil {
		slog.Warn("moving a service's setting into settings.json", "err", err)
	}
}

// settingsChanged does what a change of the settings file's values calls
// for, however it came (a row, a hand edit, an older app's SetSettings):
// the log's level follows the debug lines (through Leaves.Debug, which
// sets it at startup too, so the level is set in one place), the update
// checks start or forget what they found, and an owned setting's service
// gets its new value. The rest are read where they're used. It runs
// under the file's lock: what it calls never edits the file.
func settingsChanged(debug func(on bool), up *updates.Service, settings []owned) func(was, now map[string]json.RawMessage) {
	return func(was, now map[string]json.RawMessage) {
		for _, o := range settings {
			if usersettings.Changed(was, now, o.id) {
				o.use(usersettings.Value(now, o.id))
			}
		}
		if on := usersettings.Bool(now, usersettings.DebugLines); on != usersettings.Bool(was, usersettings.DebugLines) {
			slog.Info("debug lines", "on", on)
			debug(on)
		}
		if keep := usersettings.Bool(now, usersettings.KeepTranscripts); keep != usersettings.Bool(was, usersettings.KeepTranscripts) {
			slog.Info("transcript copies", "keep", keep)
		}
		if on := usersettings.Bool(now, usersettings.CheckForUpdates); on != usersettings.Bool(was, usersettings.CheckForUpdates) {
			up.Turned(on)
		}
	}
}

// newMCP is the MCP servers of each agent whose config Nushi knows
// (knownagents.Agent.MCP), each checked by running the agent as a chat's
// would be.
func newMCP(known []knownagents.Agent, agentSvc *agents.Service, changed mcp.Changed) map[string]*mcp.Service {
	services := map[string]*mcp.Service{}
	for _, a := range known {
		if a.MCP == nil {
			continue
		}
		name := a.Agent.Name
		services[name] = mcp.New(name, a.MCP(func() (model.AgentRun, error) { return agentSvc.Run(name) }), changed)
	}
	return services
}

// newSkills is the Skills view's service: each agent's reader, in the
// order the agents are listed.
func newSkills(known []knownagents.Agent) *skills.Service {
	var order []string
	readers := map[string]skills.Reader{}
	for _, a := range known {
		order = append(order, a.Agent.Name)
		readers[a.Agent.Name] = a.Skills
	}
	return skills.New(order, readers, skillfile.CanTrash, skillfile.Trash)
}

// newTrust is the trust card's service: what a folder brings each agent.
func newTrust(known []knownagents.Agent, st trust.Store) *trust.Service {
	byName := map[string]trust.Agent{}
	for _, a := range known {
		byName[a.Agent.Name] = a.Trust
	}
	return trust.New(byName, st)
}

// openUsage keeps usage in the database at path (ADR 0136), and returns
// what closes them both, usage first. A database that won't open is
// logged and the daemon goes on without usage: chats never depend on it.
func openUsage(path string, st *store.Store) (*usage.Service, func()) {
	db, err := database.Open(path)
	if err != nil {
		slog.Error("usage isn't kept: opening the database", "err", err)
		u := usage.New(nil, st)
		return u, u.Close
	}
	u := usage.New(db, st)
	return u, func() {
		u.Close()
		if err := db.Close(); err != nil {
			slog.Warn("closing the database", "err", err)
		}
	}
}

// newServers is the dev servers feature (ADR 0098): each server on a
// terminal of the daemon's, with the login shell's environment (env, the
// agents'), its processes in record, the launch files of the folders
// listed watched (a change publishes the folder's servers_changed).
func newServers(record servers.Record, chats servers.Chats, env servers.Env, procs servers.Procs, publish func(model.Event)) *servers.Service {
	watch := launchwatch.New(func(folder string) { publish(model.Event{Servers: folder}) })
	return servers.New(servers.Options{Chats: chats, Procs: procs, Env: env, Publish: publish,
		Record: record, Spawn: startServer, LaunchFiles: watch})
}

// startServer starts a dev server's program on a terminal, whose
// foreground nothing follows.
func startServer(argv []string, dir string, env []string) (servers.Process, error) {
	return terminal.Start(argv, dir, env, 120, 40, nil)
}

// usePush gives remote access Web Push (ADR 0054): the daemon's VAPID key,
// made once and kept in vapid.json (0600), and who acted in each chat
// (pushTitle);
// a push goes through transport (the system's proxy, as the relay link
// goes, on a company network).
func usePush(st *store.Store, r *remote.Service, chatSvc *chats.Service, kinds []chats.Kind, transport http.RoundTripper) error {
	k, ok, err := st.VAPIDKey()
	if err != nil {
		return err
	}
	fresh := !ok || len(k.Private) != 32 || len(k.Public) != 65
	if fresh {
		keys, err := webpush.NewKeys()
		if err != nil {
			return err
		}
		k = model.VAPIDKey{Private: keys.Private, Public: keys.Public}
		if err := st.SaveVAPIDKey(k); err != nil {
			return err
		}
	}
	r.UsePush(remote.Push{
		Keys: webpush.Keys{Private: k.Private, Public: k.Public},
		Send: func(ctx context.Context, keys webpush.Keys, subject string, s webpush.Subscription, m webpush.Message) error {
			return (&webpush.Sender{Keys: keys, Subject: subject, Transport: transport}).Send(ctx, s, m)
		},
		Agent: pushTitle(chatSvc, kinds),
	}, fresh)
	return nil
}

// assistantTitle names the assistant's chat in pushes, whichever agent
// it runs on (ADR 0168), as the Mac's notices name it.
const assistantTitle = "Assistant"

// sessions are the chats' records, by id, and which chats the clients
// don't hear of now (chats.Service).
type sessions interface {
	Session(id string) (model.ChatRecord, error)
	Hides(id string) bool
}

// pushTitle is who a push says acted in a chat: its agent's title, or
// "Assistant" in the assistant's chat; none for a side chat, one that's
// gone, or one the clients don't hear of now (the assistant's while it
// is off, ADR 0168), so nothing is pushed for it. It is asked as the
// push goes, so a turn's end that waited while the assistant was turned
// off pushes nothing either.
func pushTitle(recs sessions, kinds []chats.Kind) func(chatID string) (string, bool) {
	titles := map[string]string{}
	for _, kind := range kinds {
		info := kind.Info()
		titles[info.Name] = info.Title
	}
	return func(chatID string) (string, bool) {
		if recs.Hides(chatID) {
			return "", false
		}
		sess, err := recs.Session(chatID)
		if err != nil {
			return "", false
		}
		if sess.Assistant {
			return assistantTitle, true
		}
		return titles[sess.Agent], titles[sess.Agent] != ""
	}
}
