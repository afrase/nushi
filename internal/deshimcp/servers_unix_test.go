//go:build unix

package deshimcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	_ "unsafe" // for go:linkname

	"github.com/afrase/nushi/internal/mcpserver"
	"github.com/afrase/nushi/internal/testcheck"
)

// Run with fakeMCP set, the test binary is an MCP server on its stdin and
// stdout instead. No test may touch the keys of whoever runs it, so sign-ins are
// kept in memory, as the library's own tests keep them.
func TestMain(m *testing.M) {
	switch os.Getenv(fakeMCP) {
	case "":
	case "hangs":
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	case "ends":
		_, _ = os.Stderr.WriteString("no beds in this meadow\n")
		os.Exit(3)
	default:
		if mcpserver.Serve(context.Background(), os.Stdin, os.Stdout, rakes{}) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	keysInMemory()
	testcheck.RunInTempHome(m)
}

//go:linkname keysInMemory github.com/afrase/deshi/internal/keys.InMemory
func keysInMemory()

//go:linkname storeKey github.com/afrase/deshi/internal/keys.set
var storeKey func(ctx context.Context, service, account string, key []byte) error

// lockKeys has the key store refuse every key until the test ends.
func lockKeys(t *testing.T) {
	t.Helper()
	open := storeKey
	storeKey = func(context.Context, string, string, []byte) error { return errors.New("the keychain is locked") }
	t.Cleanup(func() { storeKey = open })
}

const fakeMCP = "NUSHI_TEST_DESHI_MCP"

// rakes is what a test's servers have: one tool.
type rakes struct{}

func (rakes) List(context.Context) (json.RawMessage, string, error) {
	return json.RawMessage(`[{"name":"rake","description":"Rakes a bed","inputSchema":{"type":"object"}}]`), "", nil
}

func (rakes) Call(context.Context, string, json.RawMessage) (string, bool, error) {
	return "raked", false, nil
}

// program is the entry of a server that is this test binary; how is what it does.
func program(t *testing.T, how string) string {
	t.Helper()
	path, err := os.Executable()
	testcheck.NoErr(t, err)
	return `{"command":"` + path + `","env":{"` + fakeMCP + `":"` + how + `"}}`
}

// shed is an MCP server over HTTP behind a sign-in that says yes at once. The
// token it gives lets in, and so does nothing else.
type shed struct {
	url    string
	noPage atomic.Bool // it doesn't say where to sign in
	back   atomic.Pointer[string]
	signed atomic.Int64 // how many tokens it gave
}

const shedToken = "honey-0123456789"

func newShed(t *testing.T) *shed {
	t.Helper()
	s := &shed{}
	mux := http.NewServeMux()
	says := func(body func(r *http.Request) any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(body(r))
		}
	}
	mux.HandleFunc("/.well-known/oauth-protected-resource/", says(func(*http.Request) any {
		return map[string]any{"resource": s.url + "/mcp", "authorization_servers": []string{s.url}}
	}))
	mux.HandleFunc("/.well-known/oauth-authorization-server", says(func(*http.Request) any {
		return map[string]any{"issuer": s.url, "authorization_endpoint": s.url + "/authorize", "token_endpoint": s.url + "/token",
			"registration_endpoint": s.url + "/register", "response_types_supported": []string{"code"},
			"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"}}
	}))
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		var asked struct {
			Redirects []string `json:"redirect_uris"`
		}
		if json.NewDecoder(r.Body).Decode(&asked) != nil || len(asked.Redirects) != 1 {
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		s.back.Store(&asked.Redirects[0])
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"client_id": "nushi-test", "redirect_uris": asked.Redirects})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		came := url.Values{"state": {r.URL.Query().Get("state")}, "code": {"seed"}, "iss": {s.url}}
		http.Redirect(w, r, *s.back.Load()+"?"+came.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", says(func(*http.Request) any {
		s.signed.Add(1)
		return map[string]any{"access_token": shedToken, "token_type": "bearer"}
	}))
	mux.HandleFunc("/mcp", s.serve)
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)
	s.url = web.URL
	return s
}

func (s *shed) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+shedToken {
		if !s.noPage.Load() {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+s.url+`/.well-known/oauth-protected-resource/mcp"`)
		}
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "only POST", http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var out bytes.Buffer
	_ = mcpserver.Serve(r.Context(), strings.NewReader(string(body)+"\n"), &out, rakes{})
	if out.Len() == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out.Bytes())
}
