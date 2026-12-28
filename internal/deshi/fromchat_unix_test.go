//go:build unix

package deshi

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/testcheck"
)

// Another chat's message that comes as a turn deshi began by itself asks the user
// something is no answer to that. The user's own words are.
func TestAChatsMessageInDeshisOwnTurn(t *testing.T) {
	for _, users := range []bool{false, true} {
		g, sid := tooled(t,
			fake.Reply{fake.Command{Command: "for i in $(seq 200); do test -e stop && exit 0; sleep 0.1; done", Wait: 1}},
			fake.Reply{fake.Text("It waters on.")},
			asks(`{"server":"nushi","tool":"ask","arguments":{"questions":"Rye?"}}`),
			fake.Reply{fake.Text("Rye it is.")}, fake.Reply{fake.Text("Good.")})
		asked, answer := make(chan context.Context, 1), make(chan struct{})
		g.answer = func(ctx context.Context, _ *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
			asked <- ctx
			select {
			case <-answer:
				return &acp.CreateElicitationResponse{Decline: true}, nil
			case <-ctx.Done():
				return &acp.CreateElicitationResponse{Cancel: true}, nil
			}
		}
		_, err := g.ask(sid, "m-1", "Water the garden")
		testcheck.NoErr(t, err)
		testcheck.Write(t, filepath.Join(g.folder, "stop"), "")
		question := <-asked

		message := words("m-2", "The beds are dug.")
		if !users {
			message = append([]acp.ContentBlock{{Type: "text", Text: &acp.TextContent{Text: `<nushi-from-chat id="k" title="Beds"/>`}}}, message...)
		}
		wait, err := g.StartPrompt(t.Context(), &acp.PromptRequest{SessionID: sid, Prompt: message})
		testcheck.NoErr(t, err)
		ended := make(chan error, 1)
		go func() {
			_, err := wait(t.Context())
			ended <- err
		}()
		if users {
			<-question.Done()
		} else {
			select {
			case <-question.Done():
				t.Error("the message took the question back")
			case <-time.After(200 * time.Millisecond): // as long as it would have taken, and more
			}
		}
		close(answer)
		testcheck.NoErr(t, <-ended)
		if !strings.Contains(g.sent(), "The beds are dug.") {
			t.Errorf("the model got %s", g.sent())
		}
	}
}
