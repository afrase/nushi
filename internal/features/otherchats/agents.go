package otherchats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/plaintext"
	"github.com/afrase/nushi/internal/tools"
)

// agents_list names the agents a chat can run and, for one of them, the
// models it offers by the ids chat_new and chats_update take, so an agent
// needn't guess one from what people call it.

const agentsTool = "agents_list"

// maxModels bounds an answer's models: a server's own list can be of any
// length.
const maxModels = 500

var errAgentsArgs = errors.New("agents_list takes optionally agent, an agent's name as it lists them")

// Offerer is what agents_list needs of the chats: chats.Service. Models may
// open a session of the agent to ask, but sends no message.
type Offerer interface {
	Models(ctx context.Context, agent, folder string) ([]model.ConfigValue, error)
}

func agentsListed() tools.Tool {
	return tools.Tool{Name: agentsTool, Description: "Lists the agents Nushi can run and whether each is ready to start here. " +
		"With agent, the models that agent offers in this chat's folder instead, by the ids chat_new and chats_update take. " +
		"That can take some seconds, as the agent may have to start to say.",
		InputSchema: tools.Schema(fmt.Sprintf(`"agent":{"type":"string","maxLength":%d,"description":"An agent's name from this list, for its models."}`, maxAgent))}
}

type (
	// agentsAnswer is agents_list's answer without an agent.
	agentsAnswer struct {
		Agents []listedAgent `json:"agents"`
	}
	listedAgent struct {
		Name  string `json:"name"`
		Ready bool   `json:"ready"`
	}
	// modelsAnswer is its answer for one. More is how many were left out.
	modelsAnswer struct {
		Agent  string        `json:"agent"`
		Models []listedModel `json:"models"`
		More   int           `json:"more,omitempty"`
	}
	// listedModel is a model by its id, with the name the agent shows it
	// under where that says more.
	listedModel struct {
		ID   string `json:"id"`
		Name string `json:"name,omitempty"`
	}
)

// agents is agents_list for the chat g names.
func (s *Set) agents(ctx context.Context, g tools.Grant, raw json.RawMessage) (string, error) {
	var args struct {
		Agent string `json:"agent"`
	}
	if err := tools.Decode(raw, &args, "agent"); err != nil || len(args.Agent) > maxAgent {
		return "", errAgentsArgs
	}
	if args.Agent == "" {
		out := agentsAnswer{Agents: []listedAgent{}}
		for _, a := range s.chats.AgentStates() {
			out.Agents = append(out.Agents, listedAgent{Name: a.Title, Ready: a.Ready})
		}
		return marshal(out), nil
	}
	records, err := s.chats.List()
	if err != nil {
		return "", errList
	}
	i := slices.IndexFunc(records, func(r model.ChatRecord) bool { return r.ID == g.Chat })
	if i < 0 {
		return "", errList
	}
	agent, err := s.agentFor(records[i], args.Agent)
	if err != nil {
		return "", err
	}
	folder := records[i].Folder
	if s.untrusted(agent.Name, folder) {
		return "", untrustedError(agent.Title)
	}
	// As chat_new's start: a session the agent made while the caller went
	// away would be one nobody deletes.
	ask, cancel := context.WithTimeout(context.WithoutCancel(ctx), startWithin)
	defer cancel()
	models, err := s.chats.Models(ask, agent.Name, folder)
	switch {
	case errors.Is(err, model.ErrRestarting):
		return "", errRestarting
	case err != nil:
		return "", startError{title: agent.Title, why: startWhy(err, agent.Title)}
	}
	return marshal(modelsOf(agent.Title, models)), nil
}

// modelsOf is the answer for an agent's models, each once, the first
// maxModels. An id chat_new wouldn't take as it stands is left out.
func modelsOf(agent string, models []model.ConfigValue) modelsAnswer {
	out := modelsAnswer{Agent: agent, Models: []listedModel{}}
	seen := map[string]bool{}
	for _, v := range models {
		if seen[v.Value] || v.Value == "" || plaintext.Line(v.Value, maxModel) != v.Value {
			continue
		}
		seen[v.Value] = true
		if len(out.Models) == maxModels {
			out.More++
			continue
		}
		m := listedModel{ID: v.Value, Name: plaintext.Line(v.Name, maxOffer)}
		if strings.EqualFold(m.Name, m.ID) {
			m.Name = ""
		}
		out.Models = append(out.Models, m)
	}
	return out
}
