package otherchats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/tools"
)

// The fake's side of changing chats: what it was asked, and what it answers.
type changing struct {
	did     []string // "<what> <id> …"
	stopErr error
	was     model.ChatPicks
	pickErr error
}

func (f *changing) StopBy(_ context.Context, id string, by model.FromChat) error {
	f.did = append(f.did, "stop "+id+" by "+by.Title)
	return f.stopErr
}

func (f *changing) PinOne(id string, on bool) error {
	f.did = append(f.did, map[bool]string{true: "pin ", false: "unpin "}[on]+id)
	return nil
}

func (f *changing) SetColor(id, color string) error {
	f.did = append(f.did, "color "+id+" "+color)
	return nil
}

func (f *changing) PickFor(_ context.Context, id, modelName, effort string) (model.ChatPicks, error) {
	f.did = append(f.did, "pick "+id+" "+modelName+"/"+effort)
	return f.was, f.pickErr
}

// chats_update makes every change it is asked for, the stop first, and says
// what each chat was. Those it can't change are left with why.
func TestChatsUpdate(t *testing.T) {
	s, f := sendSet()
	i := slices.IndexFunc(f.records, func(r model.ChatRecord) bool { return r.ID == "review" })
	f.records[i].Pin, f.records[i].Color = 2, "teal"
	f.was = model.ChatPicks{Model: "sonnet", Effort: "low"}
	text, err := callAs(t, s, caller, updateTool, `{"ids":["review","old","gone","helper","nobody"],"stop":true,"pinned":false,"color":"none","model":" opus ","effort":"high"}`)
	testcheck.NoErr(t, err)
	want := `{"changed":[{"id":"review","title":"Cart review","was":{"pinned":true,"color":"teal","model":"sonnet","effort":"low"}},` +
		`{"id":"old","title":"Fix the footer","was":{"pinned":false,"color":"none","model":"sonnet","effort":"low"}}],` +
		`"left":[{"id":"gone","title":"Archived work","why":"it is archived: bring it back first with chats_archive, archived false"},` +
		`{"id":"helper","title":"Assistant","why":"the assistant's chat stays as it is"},{"id":"nobody","why":"no chat has this id: chats_list lists them"}]}`
	if text != want {
		t.Errorf("answered\n%s\nwant\n%s", text, want)
	}
	if want := []string{"stop review by Plan the release", "unpin review", "color review ", "pick review opus/high"}; !slices.Equal(f.did[:4], want) || len(f.did) != 8 {
		t.Errorf("did %q", f.did)
	}
}

// A model that waits for the turn's end is a change, marked as later.
func TestChatsUpdateLater(t *testing.T) {
	s, f := sendSet()
	f.was = model.ChatPicks{Model: "sonnet", Later: true}
	text, err := callAs(t, s, caller, updateTool, `{"model":"opus"}`)
	if want := `{"changed":[{"id":"caller","title":"Plan the release","was":{"model":"sonnet"},"later":true}]}`; err != nil || text != want {
		t.Errorf("answered\n%s, %v\nwant\n%s", text, err, want)
	}
}

// A change that fails doesn't keep the others from being made: the chat is
// among the changed ones, and among those left alone with what failed.
func TestChatsUpdateInPart(t *testing.T) {
	s, f := sendSet()
	f.stopErr = &model.ChatHeldError{Why: "no turn runs there"}
	f.pickErr = &model.PickError{Offered: []model.ConfigValue{{Value: "opus", Name: "Opus 5.5"}, {Value: "haiku", Name: "Haiku"}}}
	text, err := callAs(t, s, caller, updateTool, `{"ids":["old"],"stop":true,"pinned":true,"model":"rye"}`)
	testcheck.NoErr(t, err)
	if want := `{"changed":[{"id":"old","title":"Fix the footer","was":{"pinned":false}}],` +
		`"left":[{"id":"old","title":"Fix the footer","why":"no turn runs there; Claude doesn't offer that model. It offers: opus (Opus 5.5); haiku"}]}`; text != want {
		t.Errorf("answered\n%s\nwant\n%s", text, want)
	}
	// The model changed before its effort was refused.
	f.was, f.pickErr = model.ChatPicks{Model: "opus"}, &model.PickError{Effort: true, Why: model.PickNoOption, Model: "haiku"}
	text, err = callAs(t, s, caller, updateTool, `{"ids":["old"],"model":"haiku","effort":"max"}`)
	if want := `{"changed":[{"id":"old","title":"Fix the footer","was":{"model":"opus"}}],` +
		`"left":[{"id":"old","title":"Fix the footer","why":"Claude on haiku offers no choice of effort. Leave effort out"}]}`; err != nil || text != want {
		t.Errorf("answered\n%s, %v\nwant\n%s", text, err, want)
	}
	// With nothing changed the call fails, and the log has none of it.
	f.was = model.ChatPicks{}
	_, err = callAs(t, s, caller, updateTool, `{"ids":["old"],"effort":"max"}`)
	logged, ok := err.(tools.Logged) //nolint:errorlint // as tools.Service takes it, unwrapped
	if !ok || err.Error() != "Nothing was changed. “Fix the footer”: Claude on haiku offers no choice of effort. Leave effort out." || logged.Logged() != "nothing was changed" {
		t.Errorf("failed with %v", err)
	}
	for _, tc := range []struct {
		err  error
		want string
	}{{errors.New("disk full: /work/blog"), "Nushi couldn't change its model or effort"}, {context.DeadlineExceeded, "not reached in time: call again"}} {
		f.pickErr = tc.err
		if _, err := callAs(t, s, caller, updateTool, `{"ids":["old"],"effort":"max"}`); err == nil || err.Error() != "Nothing was changed. “Fix the footer”: "+tc.want+"." {
			t.Errorf("failed with %v", err)
		}
	}
}

// Left out, ids is the calling chat, a side chat's own too, which can change
// all but its own running turn.
func TestChatsUpdateThisChat(t *testing.T) {
	for _, g := range []tools.Grant{caller, {Chat: "caller", Side: true}} {
		s, f := sendSet()
		text, err := callAs(t, s, g, updateTool, `{"color":"amber"}`)
		if err != nil || text != `{"changed":[{"id":"caller","title":"Plan the release","was":{"color":"none"}}]}` {
			t.Errorf("%+v: %s, %v", g, text, err)
		}
		if _, err := callAs(t, s, g, updateTool, `{"stop":true}`); err == nil || err.Error() != "Nothing was changed. “Plan the release”: that is this chat." {
			t.Errorf("%+v, stop: %v", g, err)
		}
		if !slices.Equal(f.did, []string{"color caller amber"}) {
			t.Errorf("%+v: did %q", g, f.did)
		}
	}
}

func TestChatsUpdateArguments(t *testing.T) {
	s, f := sendSet()
	for _, args := range []string{`{}`, `{"ids":["old"]}`, `{"ids":["old"],"stop":false}`, `{"ids":[],"pinned":true}`, `{"ids":["old"],"color":"mauve"}`,
		`{"ids":["old"],"color":""}`, `{"ids":["old"],"model":" "}`, `{"ids":["old"],"effort":"` + strings.Repeat("x", maxEffort+1) + `"}`, `{"ids":["old"],"mode":"plan"}`} {
		if _, err := callAs(t, s, caller, updateTool, args); !errors.Is(err, errUpdateArgs) {
			t.Errorf("%.80s: %v", args, err)
		}
	}
	if len(f.did) > 0 {
		t.Errorf("did %q", f.did)
	}
}

// The schema offers every color there is, and a chat that waits is given no
// longer than the call has.
func TestChatsUpdateIsBounded(t *testing.T) {
	var schema struct {
		Properties struct{ Color struct{ Enum []string } }
	}
	testcheck.NoErr(t, json.Unmarshal(updateListed().InputSchema, &schema))
	if want := append(slices.Clone(model.ChatColors), "none"); !slices.Equal(schema.Properties.Color.Enum, want) {
		t.Errorf("colors %q", schema.Properties.Color.Enum)
	}
	s, f := sendSet()
	s.chats = deadlined{fakeChats: f, t: t}
	_, err := callAs(t, s, caller, updateTool, `{"ids":["old"],"model":"opus"}`)
	testcheck.NoErr(t, err)
}

// deadlined checks the time PickFor is given.
type deadlined struct {
	*fakeChats
	t *testing.T
}

func (d deadlined) PickFor(ctx context.Context, _, _, _ string) (model.ChatPicks, error) {
	if at, ok := ctx.Deadline(); !ok || time.Until(at) > callTime {
		d.t.Errorf("it has until %v", at)
	}
	return model.ChatPicks{Model: "haiku"}, nil
}
