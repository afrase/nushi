//go:build unix

package e2e

import (
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/afrase/deshi/fake"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// secondProvider registers mill alongside oven with the given models.
func (b *bakery) secondProvider(models ...fake.Model) *fake.Server {
	b.t.Helper()
	server := fake.New()
	server.SetModels(models...)
	web := httptest.NewServer(server)
	b.t.Cleanup(web.Close)
	must(b.c.SaveConnection(b.t.Context(), connect.NewRequest(&nushiv1.SaveConnectionRequest{Add: true, ChoosesApis: true,
		Connection: &nushiv1.Connection{Name: "mill", BaseUrl: web.URL, KeyEnv: "BAKERY_KEY"}})))
	return server
}

func (b *bakery) check(name string) *nushiv1.TestConnectionResponse {
	b.t.Helper()
	return must(b.c.TestConnection(b.t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: name})))
}

// draftOptions reads the draft choices and verifies that neither provider
// receives a request.
func (b *bakery) draftOptions(mill *fake.Server, asked string) *nushiv1.GetDraftOptionsResponse {
	b.t.Helper()
	oven, other := len(b.server.Requests()), len(mill.Requests())
	d := must(b.c.GetDraftOptions(b.t.Context(), connect.NewRequest(&nushiv1.GetDraftOptionsRequest{Agent: "deshi", Folder: b.folder, Model: asked})))
	oven, other = len(b.server.Requests())-oven, len(mill.Requests())-other
	if oven != 0 || other != 0 {
		b.t.Errorf("for a draft that asks for %q the oven got %d requests and the mill %d", asked, oven, other)
	}
	return d
}

// draftLine lists the available models, the selected model, its source
// and any missing model.
func draftLine(d *nushiv1.GetDraftOptionsResponse) string {
	var models []string
	for _, m := range d.Models {
		models = append(models, m.Value)
	}
	source := strings.ToLower(strings.TrimPrefix(d.Model.Source.String(), "DRAFT_PICK_SOURCE_"))
	return strings.Join(models, " ") + "|" + d.Model.Value + "|" + source + "|" + d.Model.Missing
}

func (b *bakery) wantDraft(mill *fake.Server, asked, want string) {
	b.t.Helper()
	if got := draftLine(b.draftOptions(mill, asked)); got != want {
		b.t.Errorf("a draft that asks for %q has %s, want %s", asked, got, want)
	}
}

// The next draft reflects additions and removals without a restart.
// A removed model appears as missing if requested. The other provider's
// models and the remembered choice stay the same.
func TestDraftAfterACheck(t *testing.T) {
	b := newBakery(t) // Nushi remembers the chat's model
	mill := b.secondProvider(fake.Model{ID: "oat-1"})
	b.wantDraft(mill, "", "oven/rye-1|oven/rye-1|remembered|")
	if r := b.check("mill"); r.Models != 1 || r.Problem != "" {
		t.Fatalf("the first check says %v", r)
	}
	b.wantDraft(mill, "", "oven/rye-1 mill/oat-1|oven/rye-1|remembered|")

	asked := len(b.server.Requests())
	mill.SetModels(fake.Model{ID: "oat-1"}, fake.Model{ID: "bran-1"})
	b.wantDraft(mill, "mill/bran-1", "oven/rye-1 mill/oat-1||none|mill/bran-1")
	if r := b.check("mill"); r.Models != 2 || r.Problem != "" {
		t.Errorf("with one more the check says %v", r)
	}
	const both = "oven/rye-1 mill/oat-1 mill/bran-1|"
	b.wantDraft(mill, "mill/bran-1", both+"mill/bran-1|requested|")
	b.wantDraft(mill, "", both+"oven/rye-1|remembered|")

	mill.SetKeyHeader("X-Miller") // reject the usual key header
	if r := b.check("mill"); r.Models != 2 || r.Problem == "" || r.Failure != "key_refused" {
		t.Errorf("with a refused key the check says %v", r)
	}
	b.wantDraft(mill, "mill/bran-1", both+"mill/bran-1|requested|")
	b.wantDraft(mill, "", both+"oven/rye-1|remembered|")

	mill.SetKeyHeader("")
	mill.SetModels(fake.Model{ID: "oat-1"})
	if r := b.check("mill"); r.Models != 1 || r.Problem != "" {
		t.Errorf("with one fewer the check says %v", r)
	}
	b.wantDraft(mill, "mill/bran-1", "oven/rye-1 mill/oat-1||none|mill/bran-1")
	b.wantDraft(mill, "", "oven/rye-1 mill/oat-1|oven/rye-1|remembered|")
	if n := len(b.server.Requests()) - asked; n != 0 {
		t.Errorf("the other provider got %d requests", n)
	}
}

// A failed check and a retry leave draft options and the open chat's
// model and effort unchanged. The next check succeeds after recovery.
func TestDraftAfterACheckThatFails(t *testing.T) {
	for name, c := range map[string]struct {
		spoil   func(oven *fake.Server)
		failure string
	}{
		"a refused key":   {func(oven *fake.Server) { oven.SetKeyHeader("X-Baker") }, "key_refused"},
		"an empty list":   {func(oven *fake.Server) { oven.SetModels([]fake.Model{}...) }, "failed"}, // nil means no list
		"none for a chat": {func(oven *fake.Server) { oven.SetModels(fake.Model{ID: "crumb-1", APIs: []string{"embeddings"}}) }, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBakery(t)
			b.pick(b.id, "effort", "high")
			mill := b.secondProvider(fake.Model{ID: "oat-1"})
			if r := b.check("mill"); r.Models != 1 || r.Problem != "" {
				t.Fatalf("the other provider's check says %v", r)
			}
			const both = "oven/rye-1 mill/oat-1|"
			drafts := map[string]string{ // by requested model
				"":           both + "oven/rye-1|remembered|",
				"oven/rye-1": both + "oven/rye-1|requested|",
				"mill/oat-1": both + "mill/oat-1|requested|",
			}
			before := map[string]*nushiv1.GetDraftOptionsResponse{}
			for asked := range drafts {
				before[asked] = b.draftOptions(mill, asked)
			}
			if e := before[""].Effort; e.GetValue() != "high" || e.GetSource() != nushiv1.DraftPickSource_DRAFT_PICK_SOURCE_REMEMBERED {
				t.Fatalf("at first a draft is on the effort %v", e)
			}
			requests := len(mill.Requests())
			wantSame := func(when string) {
				t.Helper()
				for asked, want := range drafts {
					got := b.draftOptions(mill, asked)
					if line := draftLine(got); line != want {
						t.Errorf("%s a draft that asks for %q has %s, want %s", when, asked, line, want)
					}
					if was := before[asked]; !proto.Equal(got, was) {
						t.Errorf("%s a draft that asks for %q has\n%s, want\n%s", when, asked, testcheck.JSON(t, got), testcheck.JSON(t, was))
					}
				}
				if o := b.get(b.id).Config; len(o) == 0 || o[0].Current != "oven/rye-1" {
					t.Errorf("%s the chat's options are %v", when, o)
				}
				b.wantEffort("high>: default low high")
			}

			wantSame("at first")
			c.spoil(b.server)
			for _, when := range []string{"after the check", "after a retry too soon"} {
				if r := b.check("oven"); r.Models != 1 || r.Problem == "" || r.Failure != c.failure {
					t.Errorf("%s: it says %v, want the failure %q", when, r, c.failure)
				}
				wantSame(when)
			}
			b.server.SetKeyHeader("")
			b.server.SetModels(fake.Model{ID: "rye-1", Name: "Rye", Window: 200_000, Output: 8000, Adaptive: true, Efforts: []string{"low", "high"}}) // restore the model from deshiHome
			if r := b.check("oven"); r.Models != 1 || r.Problem != "" || r.Failure != "" {
				t.Errorf("once the server is well the check says %v", r)
			}
			wantSame("once the server is well")
			if n := len(mill.Requests()) - requests; n != 0 {
				t.Errorf("the other provider got %d requests", n)
			}
		})
	}
}
