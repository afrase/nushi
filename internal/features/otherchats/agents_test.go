package otherchats

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// The fake's side of agents_list: the models it offers, and whose were asked
// for.
type offering struct {
	models    []model.ConfigValue
	modelsErr error
	modelsOf  []string // "<agent> in <folder>"
}

func (f *offering) Models(_ context.Context, agent, folder string) ([]model.ConfigValue, error) {
	f.modelsOf = append(f.modelsOf, agent+" in "+folder)
	return f.models, f.modelsErr
}

// agents_list names every agent and whether it is ready; with one, its models
// by id in the caller's folder, with the name shown where that says more.
func TestAgentsList(t *testing.T) {
	s, f := sendSet()
	text, err := callAs(t, s, caller, agentsTool, `{}`)
	testcheck.NoErr(t, err)
	if text != `{"agents":[{"name":"Claude","ready":true},{"name":"Codex","ready":true},{"name":"Ante","ready":false}]}` || len(f.modelsOf) != 0 {
		t.Errorf("the agents: %s, asked %v", text, f.modelsOf)
	}
	f.models = []model.ConfigValue{{Value: "mill/rye-3", Name: "Rye 3"}, {Value: "oat", Name: "Oat"}, {Value: "mill/rye-3", Name: "Rye 3", Group: "again"},
		{Value: "two\nlines"}, {Value: strings.Repeat("x", maxModel+1)}}
	_, text, err = grantCall(t, s, agentsTool, `{"agent":"claude"}`)
	testcheck.NoErr(t, err)
	if text != `{"agent":"Claude","models":[{"id":"mill/rye-3","name":"Rye 3"},{"id":"oat"}]}` {
		t.Errorf("its models: %s", text)
	}
	if len(f.modelsOf) != 1 || !strings.HasPrefix(f.modelsOf[0], "claude in ") || f.modelsOf[0] == "claude in " {
		t.Errorf("asked %v", f.modelsOf)
	}
	f.models = nil
	if text, err = callAs(t, s, caller, agentsTool, `{"agent":"Codex"}`); err != nil || text != `{"agent":"Codex","models":[]}` {
		t.Errorf("no choice: %s, %v", text, err)
	}
	for i := range maxModels + 3 {
		f.models = append(f.models, model.ConfigValue{Value: fmt.Sprintf("m%d", i)})
	}
	if text, err = callAs(t, s, caller, agentsTool, `{"agent":"Codex"}`); err != nil || !strings.HasSuffix(text, `{"id":"m499"}],"more":3}`) {
		t.Errorf("a long list ends %s, %v", text[len(text)-40:], err)
	}
}

// An agent that isn't ready, a folder nobody trusted, an agent that doesn't
// start and a hidden session are refused; the first two start nothing.
func TestAgentsListRefuses(t *testing.T) {
	s, f := sendSet()
	s.UseDeps(Deps{Untrusted: func(agent, _ string) bool { return agent == "codex" }})
	for _, tc := range []struct{ args, want string }{
		{`{"agent":"Ante"}`, "That agent can't start on this computer. Ready: Claude, Codex."},
		{`{"agent":"nobody"}`, "That agent can't start on this computer. Ready: Claude, Codex."},
		{`{"agent":"Codex"}`, "That folder runs its own code for Codex and nobody trusted it. Ask the user to start a Codex chat there."},
		{`{"agent":"` + strings.Repeat("x", maxAgent+1) + `"}`, errAgentsArgs.Error()},
		{`{"model":"rye"}`, errAgentsArgs.Error()},
	} {
		if _, err := callAs(t, s, caller, agentsTool, tc.args); err == nil || err.Error() != tc.want {
			t.Errorf("%s: %v", tc.args, err)
		}
	}
	if len(f.modelsOf) != 0 {
		t.Errorf("asked %v", f.modelsOf)
	}
	f.modelsErr = errors.New("couldn't start Claude: no seats")
	_, err := callAs(t, s, caller, agentsTool, `{"agent":"Claude"}`)
	var quiet tools.Logged
	if err == nil || err.Error() != "Couldn't start Claude: no seats" || !errors.As(err, &quiet) || strings.Contains(quiet.Logged(), "seats") {
		t.Errorf("one that doesn't start: %v", err)
	}
	f.modelsErr = model.ErrRestarting
	if _, err := callAs(t, s, caller, agentsTool, `{"agent":"Claude"}`); !errors.Is(err, errRestarting) {
		t.Errorf("resting: %v", err)
	}
	if _, err := callAs(t, s, tools.Grant{Chat: "caller", Hidden: true}, agentsTool, `{}`); !errors.Is(err, errTool) {
		t.Errorf("hidden: %v", err)
	}
}
