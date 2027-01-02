package chats

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
)

// legacyMode is the option made from an agent's legacy ACP modes.
const legacyMode = "legacy:mode"

// Remembered keeps what the user last picked for each agent: the mode, and
// the other options (the model, the effort, ...) by option ID.
type Remembered interface {
	Mode(agent string) string
	SetMode(agent, mode string) error
	Picks(agent string) map[string]string
	// ReadPicks is Picks with no repair of what it reads. It fails when it can't
	// give them all.
	ReadPicks(agent string) (map[string]string, error)
	SetPick(agent, id, value string) error
	Commands(agent string) []model.Command
	SetCommands(agent string, commands []model.Command) error
}

// configFrom turns the agent's config options and legacy modes into options.
// An agent that publishes its mode both ways (claudeacp does) gets one
// mode option: the config option.
func (c *chat) configFrom(opts []acp.SessionConfigOption, modes *acp.SessionModeState) []model.ConfigOption {
	out := []model.ConfigOption{}
	for _, o := range opts {
		co := configOption(o)
		for i, v := range co.Values {
			co.Values[i].Default = c.kind.defaultReader != nil && c.kind.defaultReader.Default(co, v)
		}
		out = append(out, co)
	}
	if c.kind.UltracodeMeta != nil && c.parent == nil { // a side chat has its chat's
		out = append(out, c.ultracodeOption())
	}
	if modes != nil && modeIndex(out) < 0 {
		m := model.ConfigOption{ID: legacyMode, Name: "Mode", Category: "mode", Type: "select", Current: string(modes.CurrentModeID)}
		for _, v := range modes.AvailableModes {
			m.Values = append(m.Values, model.ConfigValue{Value: string(v.ID), Name: v.Name, Description: v.Description})
		}
		out = append(out, m)
	}
	return out
}

func configOption(o acp.SessionConfigOption) model.ConfigOption {
	co := model.ConfigOption{ID: string(o.ID), Name: o.Name, Description: o.Description, Category: string(o.Category), Type: o.Type,
		Note: model.NoteOfOption(o.Meta)}
	switch {
	case o.Select != nil: // its values are a list, or groups of them
		co.Current = string(o.Select.CurrentValue)
		for _, v := range o.Select.Options.Ungrouped {
			co.Values = append(co.Values, configValue(v, ""))
		}
		for _, g := range o.Select.Options.Grouped {
			for _, v := range g.Options {
				co.Values = append(co.Values, configValue(v, g.Name))
			}
		}
	case o.Boolean != nil:
		co.Current = strconv.FormatBool(o.Boolean.CurrentValue)
	}
	return co
}

func configValue(v acp.SessionConfigSelectOption, group string) model.ConfigValue {
	return model.ConfigValue{Value: string(v.Value), Name: v.Name, Description: v.Description, Group: group}
}

// listedModel is the model in force, not a queued change or the one the
// last turn used. The sidebar needs just this choice, not the whole catalog.
// Before the session opens we may only have a saved pick, as in Service.Model.
func listedModel(opts []model.ConfigOption, saved string) model.ConfigValue {
	i := categoryIndex(opts, modelCategory)
	if i < 0 {
		return model.ConfigValue{Value: saved}
	}
	o := opts[i]
	for _, v := range o.Values {
		if v.Value == o.Current {
			return model.ConfigValue{Value: v.Value, Name: v.Name, Group: v.Group}
		}
	}
	return model.ConfigValue{Value: o.Current}
}

// configIndex is the index of option id in opts, or -1.
func configIndex(opts []model.ConfigOption, id string) int {
	return slices.IndexFunc(opts, func(o model.ConfigOption) bool { return o.ID == id })
}

// modeIndex is the index of the mode option in opts, or -1.
func modeIndex(opts []model.ConfigOption) int {
	return slices.IndexFunc(opts, func(o model.ConfigOption) bool { return o.Category == "mode" })
}

// SetConfig sets one of a chat's options. When the user picks a mode the
// agent accepts, new chats with this agent start in it; any other option
// is one of the chat's picks, and new chats with this agent start on it too.
// A side chat's change is its own session's: an aside, it changes neither
// its chat nor what new chats start on. One the chat can't take while its
// agent works waits for it, shown as the option's Pending (pending.go).
func (s *Service) SetConfig(ctx context.Context, chatID, id, value string) error {
	return s.setConfig(ctx, chatID, id, value, true)
}

// setConfig is SetConfig; without wait, a change the chat can't take now
// is refused, as a terminal command's is (it says it changed the option).
func (s *Service) setConfig(ctx context.Context, chatID, id, value string, wait bool) error {
	c, err := s.reopened(chatID)
	if err == nil && wait && c.rewaited(id, value) {
		return nil
	}
	if err == nil && id == ultracodeID {
		return s.setUltracode(ctx, c, value == "true", wait)
	}
	if err == nil {
		err = s.awake(ctx, c)
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	agent, sid, worked := c.agent, c.sid, c.op == opTurn || c.ownTurn
	var settling error
	if c.sessionOpLocked() {
		settling = c.sessionOpErrLocked()
	}
	switch {
	case settling != nil && wait && configIndex(c.config, id) >= 0:
		c.waitLocked(id, pendingChange{value: value}, settling)
		c.mu.Unlock()
		return nil
	case settling != nil:
		c.mu.Unlock()
		return settling
	case agent == nil:
		c.mu.Unlock()
		return errors.New("the agent isn't running")
	}
	c.mu.Unlock()
	if err := c.setConfig(ctx, agent, sid, id, value); err != nil {
		if wait && c.waitsOnRefusal(id, pendingChange{value: value}, worked, err) {
			return nil
		}
		return err
	}
	return s.configSet(c, id, value)
}

// configSet keeps the option the agent just set: the chat's pick, or the
// mode new chats with its agent start in.
func (s *Service) configSet(c *chat, id, value string) error {
	c.mu.Lock()
	isMode := modeIndex(c.config) >= 0 && c.config[modeIndex(c.config)].ID == id
	side := c.parent != nil
	if !isMode {
		c.saveLocked(func(s *model.ChatRecord) { s.Picks = withPick(s.Picks, id, value) })
	}
	c.mu.Unlock()
	switch {
	case side:
		return nil
	case isMode:
		return s.remembered.SetMode(c.kind.Name, value)
	}
	return s.remembered.SetPick(c.kind.Name, id, value)
}

// withPick is picks with id set to value, made when picks is nil.
func withPick(picks map[string]string, id, value string) map[string]string {
	if picks == nil {
		picks = map[string]string{}
	}
	picks[id] = value
	return picks
}

// setConfig asks agent to change an option of session sid. The lock isn't
// held while the agent answers, since its updates need it; an answer for a
// session the chat no longer has is dropped.
func (c *chat) setConfig(ctx context.Context, agent Agent, sid, id, value string) error {
	c.mu.Lock()
	i := configIndex(c.config, id)
	var opt model.ConfigOption
	if i >= 0 {
		opt = c.config[i]
	}
	c.mu.Unlock()
	if i < 0 {
		return fmt.Errorf("the agent has no option %q", id)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute) // an agent alive but silent
	defer cancel()

	updated, err := setOption(ctx, agent, sid, opt, value)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.agent != agent || c.sid != sid {
		return nil
	}
	if updated != nil {
		c.config = c.optionsLocked(updated)
	} else if i := configIndex(c.config, id); i >= 0 {
		c.config[i].Current, c.config[i].Assumed = value, true
	}
	c.configChangedLocked()
	return nil
}

// setOption asks agent to set option opt of session sid to value, and
// returns the options it then has: none for the legacy mode, set through
// session/set_mode.
func setOption(ctx context.Context, agent Agent, sid string, opt model.ConfigOption, value string) ([]acp.SessionConfigOption, error) {
	req := &acp.SetSessionConfigOptionRequest{SessionID: acp.SessionID(sid), ConfigID: acp.SessionConfigID(opt.ID)}
	switch {
	case opt.ID == legacyMode:
		_, err := agent.SetSessionMode(ctx, &acp.SetSessionModeRequest{SessionID: acp.SessionID(sid), ModeID: acp.SessionModeID(value)})
		return nil, err
	case opt.Type == "boolean":
		req.Boolean = &acp.SetSessionConfigOptionRequestBoolean{Value: value == "true"}
	default:
		req.ValueID = &acp.SetSessionConfigOptionRequestValueID{Value: acp.SessionConfigValueID(value)}
	}
	resp, err := agent.SetSessionConfigOption(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.ConfigOptions, nil
}

// configChangedLocked publishes the chat's options, and stores its mode once
// the chat is stored. Only a change the agent reports or the user makes is
// the chat's mode: a new session's default isn't, so the mode isn't taken
// while the chat's mode and picks are being put back on a session (a new
// chat, a fork and an opened one store theirs after). The picks follow
// what the agent says an option they have is on (its own /model, a
// fallback it made for the session), but not then either.
func (c *chat) configChangedLocked() {
	c.emitLocked(model.Event{ChatID: c.id, Config: c.configShownLocked()})
	if c.record.ID != "" {
		c.saveLocked(func(s *model.ChatRecord) {
			if c.reapplying {
				return
			}
			c.modeLocked(s)
			if c.agent != nil { // not a replay's
				c.followLocked(s.Picks)
			}
		})
	}
}

// followLocked sets each of picks the agent still has to its current value.
func (c *chat) followLocked(picks map[string]string) {
	for id, value := range picks {
		if i := configIndex(c.config, id); i >= 0 && c.config[i].Current != value {
			picks[id] = c.config[i].Current
		}
	}
}

// modeLocked sets a session's mode to the chat's mode option's.
func (c *chat) modeLocked(s *model.ChatRecord) {
	if i := modeIndex(c.config); i >= 0 {
		s.Mode = c.config[i].Current
	}
}

// optionsLocked is a new set of config options from the agent, with
// the legacy mode kept unless a mode option came with them.
func (c *chat) optionsLocked(opts []acp.SessionConfigOption) []model.ConfigOption {
	out := c.configFrom(opts, nil)
	if i := modeIndex(c.config); i >= 0 && c.config[i].ID == legacyMode && modeIndex(out) < 0 {
		out = append(out, c.config[i])
	}
	return out
}

// reapply puts session sid, just opened on agent, back on picks (the
// chat's, or for a new chat those last picked for its agent), then on mode
// (see startMode); the chat keeps the picks the agent still offers. Until
// then (from useLocked on) what the agent reports doesn't move the picks
// or the stored mode.
func (c *chat) reapply(ctx context.Context, agent Agent, sid, mode string, picks map[string]string) error {
	err, _ := c.restore(ctx, agent, sid, mode, picks)
	return err
}

// restore is reapply that also reports, as closed, that the agent quit during
// one of the changes. Done may close only after such a change has failed.
func (c *chat) restore(ctx context.Context, agent Agent, sid, mode string, picks map[string]string) (modeErr, closed error) {
	kept, closed := c.applyPicks(ctx, agent, sid, picks)
	c.mu.Lock()
	c.saveLocked(func(s *model.ChatRecord) { s.Picks = kept })
	c.mu.Unlock()
	modeErr = c.startMode(ctx, agent, sid, mode)
	c.mu.Lock()
	c.reapplying = false
	c.mu.Unlock()
	if closed == nil && errors.Is(modeErr, acp.ErrClosed) {
		closed = modeErr
	}
	return modeErr, closed
}

// applyPicks sets each of picks the agent offers on session sid, the model
// first, since the effort's values depend on it, then the others in the
// agent's order. A value set already isn't set again (an agent that keeps
// them in its sessions is left alone). One the agent no longer offers (a
// retired model) is left out of what it returns, and logged; one it fails
// to set is kept for the next time. closed is the error of one it failed to
// set because the agent quit.
func (c *chat) applyPicks(ctx context.Context, agent Agent, sid string, picks map[string]string) (kept map[string]string, closed error) {
	c.mu.Lock()
	rank := func(id string) int {
		i := configIndex(c.config, id)
		switch {
		case i < 0:
			return len(c.config)
		case c.config[i].Category == "model":
			return -1
		}
		return i
	}
	ids := slices.Sorted(maps.Keys(picks))
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	c.mu.Unlock()
	for _, id := range ids {
		value := picks[id]
		c.mu.Lock()
		i := configIndex(c.config, id)
		offered := i >= 0 && (c.config[i].Type == "boolean" || slices.ContainsFunc(c.config[i].Values, func(v model.ConfigValue) bool { return v.Value == value }))
		set := offered && c.config[i].Current != value
		c.mu.Unlock()
		if !offered {
			c.log().Info("a picked option dropped: the agent doesn't offer it", "option", id, "value", value)
			continue
		}
		if set {
			if err := c.setConfig(ctx, agent, sid, id, value); err != nil {
				c.log().Warn("putting a picked option back", "option", id, "value", value, "err", err)
				if errors.Is(err, acp.ErrClosed) {
					closed = err
				}
			}
		}
		kept = withPick(kept, id, value)
	}
	return kept, closed
}

// startMode switches session sid, just opened on agent, to mode (the one
// last picked for its agent, or the chat's), if the agent offers it.
func (c *chat) startMode(ctx context.Context, agent Agent, sid, mode string) error {
	c.mu.Lock()
	i := modeIndex(c.config)
	ok := i >= 0 && c.config[i].Current != mode &&
		slices.ContainsFunc(c.config[i].Values, func(v model.ConfigValue) bool { return v.Value == mode })
	var id string
	if ok {
		id = c.config[i].ID
	}
	c.mu.Unlock()
	if !ok {
		return nil
	}
	return c.setConfig(ctx, agent, sid, id, mode)
}
