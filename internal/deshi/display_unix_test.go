//go:build unix

package deshi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// Output may look like what the library tells the model beside it. The row
// shows all of the command's own, live and read, and nothing of the library's.
func TestOutputThatLooksLikeTheLibrarys(t *testing.T) {
	const job = `<job id="c1" status="running" pid="7">` + "\nsow\n</job>"
	for name, c := range map[string]struct{ command, status, want string }{
		"an exit line":  {"echo '[exit 0, 0.1 s]'", "completed", "```\n[exit 0, 0.1 s]\n```"},
		"only a job":    {"printf '" + job + "'", "completed", "```\n" + job + "\n```"},
		"a failed one":  {"echo '[exit 0, 0.1 s]'; exit 3", "failed", "Exit code 3\n\n```\n[exit 0, 0.1 s]\n```"},
		"no output":     {"true", "completed", ""},
		"a failed mute": {"exit 3", "failed", "Exit code 3"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGarden(t, fake.Reply{fake.Command{Command: c.command}}, fake.Reply{fake.Text("Done.")})
			sid := g.chat()
			_, err := g.ask(sid, "m-1", "Sow")
			testcheck.NoErr(t, err)
			row := g.items()[0]
			if row.Status != c.status || row.Text != c.want {
				t.Errorf("the row is %s, %q", row.Status, row.Text)
			}
			g.readAgain(sid, row)
		})
	}
}

func TestBackgroundOutputThatLooksLikeAJob(t *testing.T) {
	const job = `<job id="c1" status="running" pid="7">` + "\nsow\n</job>"
	g := newGarden(t, fake.Reply{fake.Command{Command: "printf '" + job + "'; sleep 50", Wait: 1}}, fake.Reply{fake.Text("It goes on.")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Sow")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if want := "```\n" + job + "\n```"; row.Text != want || row.BackgroundCommand == nil || row.BackgroundCommand.Output != job {
		t.Errorf("the row is %+v", row)
	}
	testcheck.NoErr(t, Harness{}.EndTask(t.Context(), g.Call, string(sid), "c1"))
	g.until("its end", func(e model.AgentEvent) bool {
		bg := call(e).BackgroundCommand
		return bg != nil && bg.State == model.RunStopped
	})
	g.clear()
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	if read := g.items()[1]; read.Text != row.Text {
		t.Errorf("read again it is %q", read.Text)
	}
}

// A long output has its start and its end, with Nushi's mark between them
// instead of what the model is told of the file.
func TestALongOutput(t *testing.T) {
	g := newGarden(t, fake.Reply{fake.Command{Command: "seq 20000"}}, fake.Reply{fake.Text("Many.")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Count the seeds")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if !strings.HasPrefix(row.Text, "```\n1\n2\n") || !strings.HasSuffix(row.Text, "\n20000\n```") ||
		strings.Count(row.Text, "\n"+notShown+"\n") != 1 || strings.Contains(row.Text, "DESHI_CHAT") {
		t.Errorf("the row is %.60q … %q", row.Text, row.Text[max(0, len(row.Text)-60):])
	}
	g.readAgain(sid, row)
}

func TestWhatCameOfACommand(t *testing.T) {
	code := func(n int) *int { return &n }
	const sown = "```\nsown\n```"
	for name, c := range map[string]struct {
		gives        harness.CommandResult
		status, want string
	}{
		"cut between lines": {harness.CommandResult{How: "ended", Exit: code(0), Written: []string{"a\n", "z"}}, "completed", "```\na\n" + notShown + "\nz\n```"},
		"cut in a line":     {harness.CommandResult{How: "ended", Exit: code(0), Written: []string{"a", "z"}}, "completed", "```\na" + notShown + "z\n```"},
		"no start, no end":  {harness.CommandResult{How: "ended", Exit: code(0), Written: []string{"", "m\n", ""}}, "completed", "```\n" + notShown + "\nm\n" + notShown + "\n```"},
		"a blank line":      {harness.CommandResult{How: "ended", Exit: code(0), Written: []string{"\n"}}, "completed", ""},
		"some not kept":     {harness.CommandResult{How: "ended", Exit: code(2), Written: []string{"sown"}, Reason: "the disk is full"}, "failed", "Exit code 2\n\nThe disk is full\n\n" + sown},
		"by the user":       {harness.CommandResult{How: "stopped", Written: []string{"sown"}}, "failed", "Stopped\n\n" + sown},
		"with its turn":     {harness.CommandResult{How: "stopped", Reason: "the turn failed"}, "failed", "Stopped: the turn failed"},
		"not run":           {harness.CommandResult{How: "not run", Reason: "no *such* folder"}, "failed", `Not run: no \*such\* folder`},
		"nobody knows":      {harness.CommandResult{How: "unknown", Written: []string{"sown"}}, "failed", "Outcome unknown\n\n" + sown},
		"the model's text":  {harness.CommandResult{How: "ended", Exit: code(0), Text: "sown\n[exit 0, 0.1 s]"}, "completed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			var row model.Item
			v := newView(func(e model.AgentEvent) { row = call(e) })
			v.command(harness.Call{Call: "c1", Command: "sow"}, time.Time{})
			c.gives.Call = "c1"
			v.result(c.gives, time.Time{})
			if row.Status != c.status || row.Text != c.want {
				t.Errorf("the row is %s, %q", row.Status, row.Text)
			}
		})
	}
}

// A failed call always says something, and one that was stopped that its server
// may have done it.
func TestWhatCameOfAToolCall(t *testing.T) {
	const seeds, lookup = `{"server":"shelf","tool":"seeds","arguments":{}}`, `{"server":"shelf","tool":"seeds"}`
	for name, c := range map[string]struct {
		tool, input  string
		gives        harness.CommandResult
		status, want string
	}{
		"by the user":     {toolServers, seeds, harness.CommandResult{How: "stopped"}, "failed", "Stopped. " + maybeDone},
		"no answer":       {toolServers, seeds, harness.CommandResult{How: "stopped", Reason: "no answer after 2 min."}, "failed", "Stopped: no answer after 2 min. " + maybeDone},
		"nothing to do":   {toolServers, lookup, harness.CommandResult{How: "stopped"}, "failed", "Stopped"},
		"a mute failure":  {toolServers, seeds, harness.CommandResult{How: "ended", Failed: true}, "failed", noReason},
		"a lost picture":  {"view_image", `{"path":"sprouts.png"}`, harness.CommandResult{How: "ended", Failed: true, Reason: "an image could not be kept"}, "failed", "An image could not be kept"},
		"done without it": {toolServers, seeds, harness.CommandResult{How: "ended", Written: []string{"Rye."}, Reason: "an image could not be kept"}, "completed", "An image could not be kept\n\nRye."},
		"some not shown": {toolServers, seeds, harness.CommandResult{How: "ended", Written: []string{"Rye."}, Reason: "2 images were not shown", Files: []string{"img/a.png", "img/b.png"}},
			"completed", "2 images were not shown\n\nRye.\n\nNot shown to the agent: `img/a.png`, `img/b.png`"},
		"why it failed":   {toolServers, seeds, harness.CommandResult{How: "ended", Failed: true, Written: []string{"No rye."}}, "failed", "```\nNo rye.\n```"},
		"nothing to say":  {toolServers, seeds, harness.CommandResult{How: "ended"}, "completed", ""},
		"JSON stays JSON": {toolServers, seeds, harness.CommandResult{How: "ended", Written: []string{`{"rye":3}`}}, "completed", `{"rye":3}`},
	} {
		t.Run(name, func(t *testing.T) {
			var row model.Item
			v := newView(func(e model.AgentEvent) { row = call(e) })
			v.toolCall(harness.Call{Call: "c1", Tool: c.tool, Input: []byte(c.input)}, time.Time{})
			c.gives.Call = "c1"
			v.result(c.gives, time.Time{})
			if row.Status != c.status || row.Text != c.want {
				t.Errorf("the row is %s, %q", row.Status, row.Text)
			}
		})
	}
}

// The agent gets only some of many pictures. The call is done all the same, and
// the row says that some are missing and which.
func TestMorePicturesThanTheAgentGets(t *testing.T) {
	g := newGarden(t, asks(`{"server":"shelf","tool":"seeds","arguments":{"of":"rye"}}`), fake.Reply{fake.Text("Pretty.")})
	sid := g.chat()
	var pictures []harness.Image
	for i := range 10 {
		pictures = append(pictures, harness.Image{Data: picture(t, 40+i)})
	}
	g.serve(sid, shelf(func() (harness.ToolResult, error) { return harness.ToolResult{Text: "Ten.", Images: pictures}, nil }))
	_, err := g.ask(sid, "m-1", "Show me seeds")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	why, names, _ := strings.Cut(row.Text, "\n\nTen.\n\nNot shown to the agent: ")
	if row.Status != "completed" || len(row.Images) != 8 || why == "" || strings.Count(names, "`") != 4 {
		t.Errorf("the row is %s, %q with %d images", row.Status, row.Text, len(row.Images))
	}
	g.readAgain(sid, row)
}

// A picture that can't be saved fails the call that was only for it, and no
// other. Both say so.
func TestAPictureThatCannotBeSaved(t *testing.T) {
	for name, c := range map[string]struct {
		call         fake.Reply
		status, said string
	}{
		"of a tool":  {asks(`{"server":"shelf","tool":"seeds","arguments":{"of":"rye"}}`), "completed", "\n\nRye."},
		"view_image": {fake.Reply{fake.Call{Tool: "view_image", Arguments: `{"path":"sprouts.png"}`}}, "failed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGarden(t, c.call, fake.Reply{fake.Text("Oh.")})
			testcheck.NoErr(t, os.WriteFile(filepath.Join(g.folder, "sprouts.png"), picture(t, 40), 0o600))
			sid := g.chat()
			g.serve(sid, shelf(func() (harness.ToolResult, error) {
				return harness.ToolResult{Text: "Rye.", Images: []harness.Image{{Data: picture(t, 40)}}}, nil
			}))
			saved := filepath.Join(Home(), "sessions", string(sid), "img")
			testcheck.NoErr(t, os.RemoveAll(saved))
			testcheck.NoErr(t, os.WriteFile(saved, nil, 0o600)) // no folder, so nothing can be put in it
			_, err := g.ask(sid, "m-1", "Show me seeds")
			testcheck.NoErr(t, err)
			row := g.items()[0]
			why, ok := strings.CutSuffix(row.Text, c.said)
			if row.Status != c.status || !ok || why == "" || why == noReason || len(row.Images) != 0 {
				t.Errorf("the row is %s, %q with %d images", row.Status, row.Text, len(row.Images))
			}
			g.readAgain(sid, row)
		})
	}
}

// What a tool says is its own, also where the library would say the same.
func TestAToolThatTalksLikeTheLibrary(t *testing.T) {
	const said = "[image: seeds.png, shown below]\n[done in 0.1 s]"
	g := newGarden(t, asks(`{"server":"shelf","tool":"seeds","arguments":{"of":"rye"}}`), fake.Reply{fake.Text("Pretty.")})
	sid := g.chat()
	g.serve(sid, shelf(func() (harness.ToolResult, error) {
		return harness.ToolResult{Text: said, Images: []harness.Image{{Data: picture(t, 40)}}}, nil
	}))
	_, err := g.ask(sid, "m-1", "Show me seeds")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if strings.TrimSpace(row.Text) != said || len(row.Images) != 1 {
		t.Errorf("the row is %q with %d images", row.Text, len(row.Images))
	}
	g.readAgain(sid, row)
}

// A summary can speak of tags and of the log. The line has it as the model
// wrote it.
func TestASummaryThatLooksLikeTheLibrarys(t *testing.T) {
	const wrote = "This chat was cut down without a summary. Look up what was done in the file named below before you go on.\n" +
		"The user asked what <summary>a</summary> and <job>b</job> are. The full chat so far is in \"$DESHI_CHAT/log.jsonl\". Roses next."
	g := newGarden(t, fake.Reply{fake.Text("Roses.")}, fake.Reply{fake.Text(wrote)})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "What grows?")
	testcheck.NoErr(t, err)
	testcheck.NoErr(t, g.compact(sid, "", false))
	line := g.items()[1]
	if line.Status != model.NoticeSummary || line.Text != wrote {
		t.Errorf("the line is %s, %q", line.Status, line.Text)
	}
	g.clear()
	_, err = g.LoadSession(t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(t, err)
	if read := g.items()[2]; read.Text != line.Text {
		t.Errorf("read again it is %q", read.Text)
	}
}

func TestCommandDescription(t *testing.T) {
	const args = `{"command":"echo mint","description":"Name the herb PASSWORD=sampleroot"}`
	g := newGarden(t, fake.Reply{fake.Arguments(args)}, fake.Reply{fake.Text("Mint.")})
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Which herb?")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if row.Input != `{"command":"echo mint"}` || row.CommandDescription != "Name the herb PASSWORD=••••" || row.Title != "echo mint" || row.Text != "```\nmint\n```" {
		t.Errorf("unexpected command row: %+v", row)
	}
	g.readAgain(sid, row)
}
