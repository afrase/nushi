//go:build unix

package deshi

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// The ids of the options of a chat, and the effort that leaves it to the
// server.
const (
	modelOption  = "model"
	effortOption = "effort"
	noEffort     = "default"
)

// options are the chat's: the models of every connection as its server last
// listed them, those the user typed and the chat's own, and the efforts that are
// known of the picked one. If it takes none or nobody knows any, there is no such
// option. No server is asked.
func (s *session) options() []model.ConfigOption {
	return options(s.lib, s.log, s.chat.Options())
}

func options(lib *harness.Harness, log *slog.Logger, now harness.Options) []model.ConfigOption {
	models := model.ConfigOption{ID: modelOption, Name: "Model", Category: "model", Type: "select"}
	if now.Model != "" {
		models.Current = now.Connection + "/" + now.Model
	}
	connections, err := lib.Connections()
	if err != nil {
		log.Warn("deshi's connections can't all be read", "err", err)
	}
	var efforts []string
	var from harness.Source
	for _, c := range connections {
		if c.Name == now.Connection {
			models.Note = planNote(c)
		}
		listed, err := lib.Models(c.Name)
		if err != nil {
			log.Warn("deshi's models can't be read", "connection", c.Name, "err", err)
		}
		for _, m := range listed {
			v := model.ConfigValue{Value: c.Name + "/" + m.ID, Name: cmp.Or(m.Name, m.ID), Group: c.Name}
			if v.Value == models.Current {
				efforts, from = m.Efforts, m.EffortsFrom
			}
			models.Values = append(models.Values, v)
		}
	}
	if now.Model != "" && !slices.ContainsFunc(models.Values, func(v model.ConfigValue) bool { return v.Value == models.Current }) {
		models.Values = append(models.Values, model.ConfigValue{Value: models.Current, Name: now.Model, Group: now.Connection})
	}
	out := []model.ConfigOption{models}
	if now.Effort != "" && !slices.Contains(efforts, now.Effort) {
		efforts = append(slices.Clone(efforts), now.Effort)
	}
	if len(efforts) > 0 {
		out = append(out, effortChoice(now.Effort, efforts, from))
	}
	return out
}

// effortChoice is the option of these efforts, which this source named, on now;
// "" is the server's default.
func effortChoice(now string, efforts []string, from harness.Source) model.ConfigOption {
	effort := model.ConfigOption{ID: effortOption, Name: "Effort", Category: "thought_level", Type: "select", Current: cmp.Or(now, noEffort), Note: noteOn(from),
		Values: []model.ConfigValue{{Value: noEffort, Name: "Server’s default"}}}
	for _, e := range efforts {
		if name := effortName(e); name != "" { // a server's list may hold anything
			effort.Values = append(effort.Values, model.ConfigValue{Value: e, Name: name})
		}
	}
	return effort
}

// noteOn is what the menu says of efforts that this source named.
func noteOn(from harness.Source) model.OptionNote {
	if from == harness.FromOthers {
		return model.OptionNote{Text: "Not confirmed for this model.", More: "Deshi tries lower levels before using the server’s default."}
	}
	return model.OptionNote{}
}

// effortName is an effort as the user reads it, "" for one without a name.
func effortName(effort string) string {
	first, n := utf8.DecodeRuneInString(effort)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + effort[n:]
}

// set puts one option on value. An effort that the newly picked model isn't
// offered with goes back to the server's default.
func (s *session) set(ctx context.Context, id, value string) error {
	o := s.chat.Options()
	switch id {
	case modelOption:
		connection, name, ok := strings.Cut(value, "/")
		if !ok {
			return fmt.Errorf("%q names no connection and model", value)
		}
		o.Connection, o.Model = connection, name
		listed, _ := s.lib.Models(connection) // SetOptions says what is wrong with it
		for _, m := range listed {
			if m.ID == name && !slices.Contains(m.Efforts, o.Effort) {
				o.Effort = ""
			}
		}
	case effortOption:
		if o.Effort = value; value == noEffort {
			o.Effort = ""
		}
	default:
		return fmt.Errorf("deshi has no option %q", id)
	}
	return s.chat.SetOptions(ctx, o)
}

// asACP is options as an answer over ACP has them, which the chats feature
// reads.
func asACP(options []model.ConfigOption) []acp.SessionConfigOption {
	out := make([]acp.SessionConfigOption, len(options))
	for i, o := range options {
		sel := &acp.SessionConfigSelect{CurrentValue: acp.SessionConfigValueID(o.Current)}
		for _, v := range o.Values {
			value := acp.SessionConfigSelectOption{Value: acp.SessionConfigValueID(v.Value), Name: v.Name}
			if v.Group == "" {
				sel.Options.Ungrouped = append(sel.Options.Ungrouped, value)
				continue
			}
			groups := sel.Options.Grouped
			if n := len(groups); n == 0 || groups[n-1].Name != v.Group {
				groups = append(groups, acp.SessionConfigSelectGroup{Group: acp.SessionConfigGroupID(v.Group), Name: v.Group})
			}
			last := &groups[len(groups)-1]
			last.Options = append(last.Options, value)
			sel.Options.Grouped = groups
		}
		out[i] = acp.SessionConfigOption{ID: acp.SessionConfigID(o.ID), Name: o.Name, Category: acp.SessionConfigOptionCategory(o.Category), Type: o.Type, Select: sel, Meta: model.OptionNoteMeta(o.Note)}
	}
	return out
}
