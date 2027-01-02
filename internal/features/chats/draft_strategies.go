package chats

import (
	"cmp"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// SavedModelReader reads the models an agent has saved, with no session, process
// or request (Kind.Saved).
type SavedModelReader interface {
	SavedModels() (model.SavedModels, error)
}

// savedStrategy is for an agent that saves its models. They are the same in every
// folder.
type savedStrategy struct{ saved SavedModelReader }

func (f savedStrategy) models(string) (model.SavedModels, string, error) {
	offered, err := f.saved.SavedModels()
	return offered, modelPick, err
}

// awakeStrategy is for an agent that says what it offers only in a session: it
// goes by what one told a chat that is awake in the same folder, as a folder's own
// settings can change the list.
type awakeStrategy struct {
	s *Service
	k *kind
}

// models are those of the chat whose agent started last, as it has the latest
// login and settings, of those whose list is whole; with none, of those that have
// a part of one.
func (f awakeStrategy) models(folder string) (model.SavedModels, string, error) {
	if folder == "" || f.k.inProcess() { // an open chat's list there isn't a new one's
		return model.SavedModels{}, "", nil
	}
	type told struct {
		id          string
		began       time.Time
		llm, effort model.ConfigOption
	}
	var awake []told
	for _, c := range f.s.openChats() {
		c.mu.Lock()
		if c.kind == f.k && c.record.Folder == folder && c.optionsSettledLocked() {
			awake = append(awake, told{c.id, c.agentBegan, c.optionLocked(modelCategory), c.optionLocked(effortCategory)})
		}
		c.mu.Unlock()
	}
	slices.SortFunc(awake, func(a, b told) int { return cmp.Or(b.began.Compare(a.began), cmp.Compare(a.id, b.id)) })
	var partial model.SavedModels
	var option string
	for _, t := range awake {
		offered := offeredOn(t.llm, t.effort)
		switch n := len(offered.Models); {
		case t.llm.ID == "", n == 0, n == 1 && f.k.LateModels: // a lone one may be all it had at first
		case !offered.Partial:
			return offered, t.llm.ID, nil
		case partial.State == model.SavedUnsupported:
			partial, option = offered, t.llm.ID
		}
	}
	return partial, option, nil
}

// optionsSettledLocked says the chat's options are those of a session of its own
// that is open and on its picks, on an agent that still runs.
func (c *chat) optionsSettledLocked() bool {
	if c.agent == nil || c.parent != nil || c.opening || c.reapplying || c.stopping || c.halting {
		return false
	}
	select {
	case <-c.agent.Done(): // watch hasn't let go of it yet
		return false
	default:
		return true
	}
}

// offeredOn are the models of a chat's option, each once, with the efforts of the
// one the chat is on: nobody has named the others'. What the chat is on was picked
// for it, so no default is known. Its efforts are never confirmed, as an agent may
// list a guess (Ante its whole ladder) and the option doesn't say so. A value that
// is "" can't be picked. Both options are the caller's own.
func offeredOn(llm, effort model.ConfigOption) model.SavedModels {
	effort.Current = ""
	effort.Values = slices.DeleteFunc(effort.Values, func(v model.ConfigValue) bool { return v.Value == "" })
	takes := effort.ID != "" && len(effort.Values) > 0 && !llm.Assumed
	first, mixed := map[string]model.ConfigValue{}, map[string]bool{} // mixed: listed in two ways, as of two groups
	for _, v := range llm.Values {
		if was, ok := first[v.Value]; !ok {
			first[v.Value] = v
		} else if was != v {
			mixed[v.Value] = true
		}
	}
	out := model.SavedModels{State: model.SavedKnown}
	for _, v := range llm.Values {
		if v.Value == "" {
			out.Partial = true
			continue
		}
		if _, left := first[v.Value]; !left {
			continue
		}
		delete(first, v.Value)
		m := model.SavedModel{Value: v.Value, Name: shownModel(v.Value)}
		if !mixed[v.Value] { // else it is known by its value alone
			m.Name, m.Description, m.Group, m.Default = cmp.Or(v.Name, m.Name), v.Description, v.Group, v.Default
			if takes && v.Value == llm.Current {
				m.Efforts, m.Effort = model.EffortsUnconfirmed, effort
			}
		}
		out.Models = append(out.Models, m)
	}
	// Ante lists the model a chat is on by itself until its catalog is read.
	if len(out.Models) == 1 && out.Models[0].Value == llm.Current {
		out.Partial = true
	}
	return out
}
