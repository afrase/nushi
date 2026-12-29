package pi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	acp "github.com/afrase/acp-go/unstable"
)

// state is what pi's get_state says of the session it holds.
type state struct {
	SessionID   string `json:"sessionId"`
	SessionFile string `json:"sessionFile"`
	Model       *struct {
		ID       string `json:"id"`
		Provider string `json:"provider"`
	} `json:"model"`
	ThinkingLevel string `json:"thinkingLevel"`
}

// availableModel is one entry in Pi's or PiG's get_available_models reply.
type availableModel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
}

// modelChoices keeps provider/id as the value setOption expects. Only a
// catalog with several providers needs groups. Keep first-seen order.
func modelChoices(models []availableModel) acp.SessionConfigSelectOptions {
	var groups []acp.SessionConfigSelectGroup
	index := make(map[string]int)
	for _, m := range models {
		i, ok := index[m.Provider]
		if !ok {
			i = len(groups)
			index[m.Provider] = i
			groups = append(groups, acp.SessionConfigSelectGroup{Group: acp.SessionConfigGroupID(m.Provider), Name: m.Provider})
		}
		groups[i].Options = append(groups[i].Options, acp.SessionConfigSelectOption{
			Value: acp.SessionConfigValueID(m.Provider + "/" + m.ID), Name: m.Name,
		})
	}
	if len(groups) == 1 {
		return acp.SessionConfigSelectOptions{Ungrouped: groups[0].Options}
	}
	return acp.SessionConfigSelectOptions{Grouped: groups}
}

// options are the session's model (every model pi has a key for, as
// provider/id) and thinking level (the model's levels), as pi has them
// now; st is pi's state if the caller has it.
func (s *session) options(ctx context.Context, st *state) ([]acp.SessionConfigOption, error) {
	if st == nil {
		st = &state{}
		if err := s.p.call(ctx, getState, st); err != nil {
			return nil, err
		}
	}
	var models struct {
		Models []availableModel `json:"models"`
	}
	var levels struct {
		Levels []string `json:"levels"`
	}
	if err := s.p.call(ctx, getAvailableModels, &models); err != nil {
		return nil, err
	}
	if err := s.p.call(ctx, getAvailableThinkingLevels, &levels); err != nil {
		return nil, err
	}
	type value = acp.SessionConfigSelectOption
	option := func(id, name, category, current string, choices acp.SessionConfigSelectOptions) acp.SessionConfigOption {
		return acp.SessionConfigOption{ID: acp.SessionConfigID(id), Name: name, Category: acp.SessionConfigOptionCategory(category),
			Select: &acp.SessionConfigSelect{CurrentValue: acp.SessionConfigValueID(current), Options: choices}}
	}
	var out []acp.SessionConfigOption
	if len(models.Models) > 0 && st.Model != nil {
		out = append(out, option("model", "Model", "model", st.Model.Provider+"/"+st.Model.ID, modelChoices(models.Models)))
	}
	if len(levels.Levels) > 1 {
		var values []value
		for _, l := range levels.Levels {
			values = append(values, value{Value: acp.SessionConfigValueID(l), Name: l})
		}
		out = append(out, option("thinking", "Thinking", "thought_level", st.ThinkingLevel, acp.SessionConfigSelectOptions{Ungrouped: values}))
	}
	return out, nil
}

// setOption changes the model or the thinking level, which pi keeps in
// the session.
func (s *session) setOption(ctx context.Context, id, value string) ([]acp.SessionConfigOption, error) {
	switch id {
	case "model":
		provider, model, ok := strings.Cut(value, "/")
		if !ok {
			return nil, fmt.Errorf("no model %q", value)
		}
		if err := s.p.call(ctx, setModelCmd{ModelID: model, Provider: provider}, nil); err != nil {
			return nil, err
		}
	case "thinking":
		if err := s.p.call(ctx, setThinkingLevelCmd{Level: value}, nil); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("no option %q", id)
	}
	return s.options(ctx, nil)
}

// optionsChanged tells the client the session's options, which pi
// changed on its own.
//
//nolint:contextcheck // asked on the bridge's connection, after the change pi reported
func (b *bridge) optionsChanged(s *session) {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()
	if opts, err := s.options(ctx, nil); err == nil {
		b.update(s.id, acp.SessionUpdate{SessionUpdate: "config_option_update", ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: opts}})
	}
}

// usage tells the client how full the session's context is, and what it
// cost so far (pi's session stats).
//
//nolint:contextcheck // asked on the bridge's connection, after the turn that ended
func (b *bridge) usage(s *session) {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()
	var st struct {
		Cost    *float64 `json:"cost"`
		Context struct {
			Tokens *int64 `json:"tokens"`
			Window int64  `json:"contextWindow"`
		} `json:"contextUsage"`
	}
	if s.p.call(ctx, getSessionStats, &st) != nil || st.Context.Window == 0 {
		return
	}
	s.mu.Lock()
	used := s.estimate // Pi has no count right after a compaction
	s.mu.Unlock()
	if st.Context.Tokens != nil {
		used = *st.Context.Tokens
	} else if used == 0 {
		return
	}
	u := &acp.UsageUpdate{Used: uint64(max(used, 0)), Size: uint64(max(st.Context.Window, 0))}
	if st.Cost != nil { // an omitted price allows an estimate; a reported zero doesn't
		u.Cost = &acp.Cost{Amount: *st.Cost, Currency: "USD"}
	}
	b.update(s.id, acp.SessionUpdate{SessionUpdate: "usage_update", UsageUpdate: u})
}

// commands tells the client the session's slash commands: the bridge's
// own (ownCommands), then extensions', prompt templates' and skills' (the
// rest of pi's own, the terminal's, aren't commands in RPC mode).
//
//nolint:contextcheck // asked on the bridge's connection, after the session's answer
func (b *bridge) commands(s *session) {
	ctx, cancel := context.WithTimeout(b.ctx, 10*time.Second)
	defer cancel()
	var r struct {
		Commands []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"commands"`
	}
	if s.p.call(ctx, getCommands, &r) != nil {
		return
	}
	cmds := slices.Clone(ownCommands)
	for _, c := range r.Commands {
		if _, _, own := ownCommand("/" + c.Name); !own {
			cmds = append(cmds, acp.AvailableCommand{Name: c.Name, Description: c.Description})
		}
	}
	b.update(s.id, acp.SessionUpdate{SessionUpdate: "available_commands_update", AvailableCommandsUpdate: &acp.AvailableCommandsUpdate{AvailableCommands: cmds}})
}
