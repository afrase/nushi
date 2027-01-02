//go:build unix

package deshi

import (
	"cmp"
	"errors"
	"log/slog"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// errNoID is a listed model that has no id, so nothing can pick it.
var errNoID = errors.New("deshi's models can't be read")

// SavedModels are the models a new chat can be on: what each connection's server
// last listed, and what the user typed (chats.SavedModelReader). It reads deshi's
// files alone, and can't say before something else has made the harness. Unlike a
// chat's options they never have one that only the chat is on. It fails when nothing
// could be read, as that doesn't say that nothing is set up.
func (h *Host) SavedModels() (model.SavedModels, error) {
	lib := h.made()
	if lib == nil {
		return model.SavedModels{}, nil
	}
	connections, unread := lib.Connections()
	out := model.SavedModels{State: model.SavedNeedsSetup}
	for _, c := range connections {
		out.Providers = append(out.Providers, c.Name)
		listed, err := lib.Models(c.Name)
		unread = errors.Join(unread, err)
		seen := map[string]bool{} // a server may list one twice, and the library goes by the first
		for _, m := range listed {
			if seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			if m.ID == "" {
				unread = errors.Join(unread, errNoID)
				continue
			}
			out.Models = append(out.Models, savedModel(c.Name, m))
		}
	}
	if len(out.Models) > 0 {
		out.State = model.SavedKnown
	} else if unread != nil {
		return model.SavedModels{}, unread
	}
	if unread != nil {
		slog.Warn("deshi's models can't be read", "agent", "deshi") // unread names files, and may quote one
		out.Partial = true
	}
	return out, nil
}

func savedModel(connection string, m harness.Model) model.SavedModel {
	out := model.SavedModel{Value: connection + "/" + m.ID, Provider: connection, ID: m.ID, Name: cmp.Or(m.Name, m.ID)}
	switch {
	case m.Efforts == nil:
		return out
	case len(m.Efforts) == 0:
		out.Efforts = model.EffortsNone
		return out
	case m.EffortsFrom == harness.FromOthers:
		out.Efforts = model.EffortsUnconfirmed
	default:
		out.Efforts = model.EffortsConfirmed
	}
	out.Effort = effortChoice("", m.Efforts, m.EffortsFrom)
	return out
}
