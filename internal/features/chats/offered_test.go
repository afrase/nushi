package chats

import (
	"slices"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

func valuesOf(models []model.ConfigValue) string {
	var out []string
	for _, v := range models {
		out = append(out, v.Value)
	}
	return strings.Join(out, " ")
}

const allLoaves = "plain wheat rye north/spelt south/spelt"

// Asked with no chat awake in the folder, a session is opened for the models
// and leaves nothing; an awake chat there answers with no second agent, one
// elsewhere doesn't.
func TestTheModelsAnAgentOffers(t *testing.T) {
	o := newOven(t, &memModes{"oven/model": "rye"}, model.HarnessInfo{}, Timing{})
	models, err := o.svc.Models(t.Context(), "oven", t.TempDir())
	testcheck.NoErr(t, err)
	if got := valuesOf(models); got != allLoaves {
		t.Errorf("offers %q", got)
	}
	o.leftNothing(t, "asked")

	o = newOven(t, &memModes{}, model.HarnessInfo{}, Timing{})
	folder := t.TempDir()
	made, err := o.start(t, model.ChatStart{Folder: folder})
	testcheck.NoErr(t, err)
	stops := func() int {
		o.fakeAgent.mu.Lock()
		defer o.fakeAgent.mu.Unlock()
		n := 0
		for _, w := range o.wire {
			if w == "stop" {
				n++
			}
		}
		return n
	}
	if models, err = o.svc.Models(t.Context(), "oven", folder); err != nil || valuesOf(models) != allLoaves || stops() != 0 {
		t.Errorf("by its awake chat: %q, %v, %d agents stopped", valuesOf(models), err, stops())
	}
	c := o.svc.opened(made.ID)
	c.mu.Lock()
	if i := categoryIndex(c.config, modelCategory); !slices.ContainsFunc(c.config[i].Values, func(v model.ConfigValue) bool { return v.Value == "north\x1fspelt" }) {
		t.Error("the chat's own values were changed")
	}
	c.mu.Unlock()
	if models, err = o.svc.Models(t.Context(), "oven", t.TempDir()); err != nil || valuesOf(models) != allLoaves || stops() != 1 {
		t.Errorf("in another folder: %q, %v, %d agents stopped", valuesOf(models), err, stops())
	}
	if len(o.svc.openChats()) != 1 {
		t.Errorf("%d chats", len(o.svc.openChats()))
	}
}

// A list that comes late is waited for; one that never does is what there is.
func TestTheModelsOfALateList(t *testing.T) {
	o := newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Minute})
	o.session.ConfigOptions = loneOption()
	o.early = []acp.SessionUpdate{{SessionUpdate: "config_option_update", ConfigOptionUpdate: &acp.ConfigOptionUpdate{ConfigOptions: ovenOptions("plain", "")}}}
	if models, err := o.svc.Models(t.Context(), "oven", t.TempDir()); err != nil || valuesOf(models) != allLoaves {
		t.Errorf("late: %q, %v", valuesOf(models), err)
	}
	o = newOven(t, &memModes{}, model.HarnessInfo{LateModels: true}, Timing{LateModels: time.Millisecond})
	o.session.ConfigOptions = loneOption()
	if models, err := o.svc.Models(t.Context(), "oven", t.TempDir()); err != nil || valuesOf(models) != "plain" {
		t.Errorf("never: %q, %v", valuesOf(models), err)
	}
	o.leftNothing(t, "never")
}
