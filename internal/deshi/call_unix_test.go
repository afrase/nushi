//go:build unix

package deshi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// shelf is a tool server with one tool, seeds.
type shelf func() (harness.ToolResult, error)

func (shelf) Name() string { return "shelf" }

func (shelf) Tools(context.Context) (string, []harness.Tool, error) {
	return "The garden's shelf", []harness.Tool{{Name: "seeds", Description: "Gives seeds.",
		Schema: json.RawMessage(`{"type":"object","properties":{"of":{"type":"string"}},"required":["of"]}`)}}, nil
}

func (s shelf) Call(context.Context, string, json.RawMessage) (harness.ToolResult, error) { return s() }

func (g *garden) serve(sid acp.SessionID, s harness.ToolServer) {
	g.t.Helper()
	open, err := g.session(sid)
	testcheck.NoErr(g.t, err)
	open.chat.Serve(s)
}

// asks is a reply that calls the library's tool for servers.
func asks(input string) fake.Reply { return fake.Reply{fake.Call{Tool: toolServers, Arguments: input}} }

func picture(t *testing.T, width int) []byte {
	t.Helper()
	var b bytes.Buffer
	testcheck.NoErr(t, png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, width, 30))))
	return b.Bytes()
}

// Each call is a row that says what was called and what came of it, and the
// chat opened again has the same rows, their pictures too.
func TestRowsOfCalls(t *testing.T) {
	const call = `{"server":"shelf","tool":"seeds","arguments":{"of":"rye"}}`
	for name, c := range map[string]struct {
		input string
		gives harness.ToolResult
		err   error
		want  model.Item
	}{
		"a call": {call, harness.ToolResult{Text: `{"id":"rye-1"}`}, nil,
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{"of":"rye"}`, Status: "completed", Text: `{"id":"rye-1"}`}},
		"arguments as a text": {`{"server":"shelf","tool":"seeds","arguments":"{\"of\":\"rye\"}"}`, harness.ToolResult{Text: "Rye."}, nil,
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{"of":"rye"}`, Status: "completed", Text: "Rye."}},
		"nothing to say": {call, harness.ToolResult{}, nil,
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{"of":"rye"}`, Status: "completed"}},
		"an error of the tool": {call, harness.ToolResult{Text: "No rye.", Failed: true}, nil,
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{"of":"rye"}`, Status: "failed", Text: "```\nNo rye.\n```"}},
		"nobody knows": {call, harness.ToolResult{}, errors.New("the shelf fell"),
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{"of":"rye"}`, Status: "failed", Text: "Outcome unknown: the shelf fell"}},
		"wrong arguments": {`{"server":"shelf","tool":"seeds","arguments":{}}`, harness.ToolResult{}, nil,
			model.Item{Title: "seeds (shelf)", MCPServer: "shelf", MCPTool: "seeds", Input: `{}`, Status: "failed", Text: `Not run: "of" is missing`}},
		"what a tool does": {`{"server":"shelf","tool":"seeds"}`, harness.ToolResult{}, nil,
			model.Item{Title: "Looked up seeds in shelf", Status: "completed", Text: "Gives seeds."}},
		"no arguments, said so": {`{"server":"shelf","tool":"seeds","arguments":null}`, harness.ToolResult{}, nil,
			model.Item{Title: "Looked up seeds in shelf", Status: "completed", Text: "Gives seeds."}},
		"what a server has": {`{"server":"shelf"}`, harness.ToolResult{}, nil,
			model.Item{Title: "Looked up shelf", Status: "completed", Text: "- seeds: Gives seeds."}},
		"no such server": {`{"server":"cellar"}`, harness.ToolResult{}, nil,
			model.Item{Title: "Looked up cellar", Status: "failed", Text: `there is no server "cellar"`}},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGarden(t, asks(c.input), fake.Reply{fake.Text("Done.")})
			sid := g.chat()
			g.serve(sid, shelf(func() (harness.ToolResult, error) { return c.gives, c.err }))
			_, err := g.ask(sid, "m-1", "Give me seeds")
			testcheck.NoErr(t, err)
			got := g.items()[0]
			kind := "other"
			if c.want.MCPTool == "" { // a lookup
				kind = "search"
			}
			if got.Kind != model.ToolCall || got.ToolKind != kind || got.Title != c.want.Title || got.MCPServer != c.want.MCPServer || got.MCPTool != c.want.MCPTool ||
				got.Input != c.want.Input || got.Status != c.want.Status || !strings.Contains(got.Text, c.want.Text) || c.want.Text == "" && got.Text != "" {
				t.Errorf("the row is %+v", got)
			}
			if strings.Contains(got.Text, "[done in") || strings.Contains(got.Text, "[the tool") || strings.Contains(got.Text, "give `tool` without `arguments`") || strings.Contains(got.Text, "give its") {
				t.Errorf("what only the model is told shows: %q", got.Text)
			}
			g.readAgain(sid, got)
		})
	}
}

// readAgain opens the chat again, and its row has to be as it was live.
func (g *garden) readAgain(sid acp.SessionID, was model.Item) {
	g.t.Helper()
	testcheck.NoErr(g.t, g.Stop(30*time.Second))
	g.clear()
	g.open()
	_, err := g.LoadSession(g.t.Context(), &acp.LoadSessionRequest{SessionID: sid})
	testcheck.NoErr(g.t, err)
	for _, e := range g.all() {
		if h, ok := e.(model.HistoryTold); ok {
			now := h.Items[1]
			now.Images = h.Images(now.ID)
			if !reflect.DeepEqual(now, was) {
				g.t.Errorf("read again it is\n%+v\nwas\n%+v", now, was)
			}
		}
	}
}

// A picture that a tool gives is in its row, made small enough for a server.
// One that can't be read is named, below a warning. The call didn't fail for it.
func TestARowHasThePictures(t *testing.T) {
	g := newGarden(t, asks(`{"server":"shelf","tool":"seeds","arguments":{"of":"rye"}}`), fake.Reply{fake.Text("Pretty.")})
	sid := g.chat()
	torn := picture(t, 200)
	g.serve(sid, shelf(func() (harness.ToolResult, error) {
		return harness.ToolResult{Text: "Rye.", Images: []harness.Image{{Data: picture(t, 40)}, {Data: torn[:len(torn)-40]}, {Data: picture(t, 2400)}}}, nil
	}))
	_, err := g.ask(sid, "m-1", "Show me seeds")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if len(row.Images) != 2 || !bytes.Equal(row.Images[0].Data, picture(t, 40)) || row.Images[0].MimeType != "image/png" {
		t.Fatalf("its pictures are %d", len(row.Images))
	}
	if size, _, err := image.DecodeConfig(bytes.NewReader(row.Images[1].Data)); err != nil || size.Width > maxEdge {
		t.Errorf("the large one is %+v, %v", size, err)
	}
	why, rest, _ := strings.Cut(row.Text, "\n\nRye.\n\nNot shown to the agent: `")
	if row.Status != "completed" || why == "" || strings.Count(rest, "`") != 1 || strings.Contains(row.Text, "[image") {
		t.Errorf("it is %s, %q", row.Status, row.Text)
	}
	g.readAgain(sid, row)
}

// No tool server is present. The model and the transcript get the same
// fitted pixels, even after the original screenshot disappears.
func TestViewImage(t *testing.T) {
	const input = `{"path":"sprouts.png"}`
	g := newGarden(t, fake.Reply{fake.Call{Tool: "view_image", Arguments: input}}, fake.Reply{fake.Text("Green.")})
	path := filepath.Join(g.folder, "sprouts.png")
	testcheck.NoErr(t, os.WriteFile(path, picture(t, 2400), 0o600))
	sid := g.chat()
	_, err := g.ask(sid, "m-1", "Inspect the seedlings.")
	testcheck.NoErr(t, err)
	row := g.items()[0]
	if row.Tool != "view_image" || row.ToolKind != "read" || row.MCPServer != "" || row.Status != "completed" ||
		row.Input != input || !reflect.DeepEqual(row.Paths, []string{"sprouts.png"}) || row.Text != "" || len(row.Images) != 1 {
		t.Fatalf("unexpected row: %q, %q, %q with %d images", row.Title, row.Status, row.Text, len(row.Images))
	}
	data := row.Images[0].Data
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	testcheck.NoErr(t, err)
	if size.Width > maxEdge || !strings.Contains(g.sent(), base64.StdEncoding.EncodeToString(data)) {
		t.Error("the model did not receive the resized image")
	}
	testcheck.NoErr(t, os.Remove(path))
	g.readAgain(sid, row)
}
