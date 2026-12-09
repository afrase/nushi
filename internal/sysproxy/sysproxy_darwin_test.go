package sysproxy

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sample = `<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
    2 : intranet.corp
  }
  ExcludeSimpleHostnames : 1
  HTTPEnable : 1
  HTTPPort : 3128
  HTTPProxy : web.corp
  HTTPSEnable : 1
  HTTPSPort : 8443
  HTTPSProxy : secure.corp
  ProxyAutoConfigEnable : 0
  SOCKSEnable : 0
}
`

func TestSettings(t *testing.T) {
	s := parse([]byte(sample))
	cases := map[string]string{
		"wss://relay.example.com/v1": "http://secure.corp:8443",
		"ws://relay.example.com/v1":  "http://web.corp:3128",
		"wss://printer.local/":       "",
		"wss://169.254.3.4/":         "",
		"wss://intranet.corp/":       "",
		"wss://relay/":               "", // a simple name
	}
	for raw, want := range cases {
		u, _ := url.Parse(raw)
		got, _ := fromSettings(s, u, u.Scheme == "wss", pacLookup{})
		if len(got) != 1 || (got[0] == nil) != (want == "") || got[0] != nil && got[0].String() != want {
			t.Errorf("%s: %v, want %q", raw, got, want)
		}
	}
	socks := parse([]byte("<dictionary> {\n  SOCKSEnable : 1\n  SOCKSPort : 1080\n  SOCKSProxy : socks.corp\n}\n"))
	u, _ := url.Parse("wss://relay.example.com/")
	if got, _ := fromSettings(socks, u, true, pacLookup{}); got[0] == nil || got[0].String() != "socks5://socks.corp:1080" {
		t.Errorf("SOCKS: %v", got)
	}
}

// byMacOS asks a PAC file as the daemon does, macOS evaluating it, but
// waits a minute, not the daemon's 10 seconds: the first evaluation on a
// machine starts CFNetworkAgent, the system daemon that runs PAC files,
// which on a busy CI runner took over 10 seconds. What a test of the
// answer guards against, macOS never answering, shows as well at a
// minute; a late answer is TestPACLate's, with a stand-in.
var byMacOS = pacLookup{wait: time.Minute, evaluate: evaluate}

// A PAC file is evaluated by macOS itself, and sees only the scheme, the
// host and the port.
func TestPAC(t *testing.T) {
	file := filepath.Join(t.TempDir(), "proxy.pac")
	if err := os.WriteFile(file, []byte(`function FindProxyForURL(url, host) {
  if (url != "https://relay.example.com:8443/" && url != "https://relay.other.org/") return "PROXY leaked.corp:1";
  if (dnsDomainIs(host, ".example.com")) return "PROXY p.corp:8080; SOCKS s.corp:1080; DIRECT";
  return "DIRECT";
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := settings{values: map[string]string{"ProxyAutoConfigEnable": "1", "ProxyAutoConfigURLString": "file://" + file}}
	u, _ := url.Parse("wss://relay.example.com:8443/v1/listen/SECRETIDSECRETID?x=1#y")
	got, keep := fromSettings(s, &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/"}, true, byMacOS)
	if keep != keepAnswer || len(got) != 3 || got[0].String() != "http://p.corp:8080" || got[1].String() != "socks5://s.corp:1080" || got[2] != nil {
		t.Fatalf("PAC: %v", got)
	}
	// An https URL (Web Push, Jira, GitHub) is asked as itself.
	u, _ = url.Parse("https://relay.example.com:8443/")
	if got, keep := fromSettings(s, u, true, byMacOS); keep != keepAnswer || len(got) != 3 || got[0].String() != "http://p.corp:8080" {
		t.Fatalf("PAC, https: %v", got)
	}
	u, _ = url.Parse("wss://relay.other.org/")
	if got, _ := fromSettings(s, u, true, byMacOS); len(got) != 1 || got[0] != nil {
		t.Fatalf("PAC, direct: %v", got)
	}
	// A PAC file that can't be had leaves the static settings, held
	// briefly.
	s.values["ProxyAutoConfigURLString"] = "file:///nowhere.pac"
	s.values["HTTPSEnable"], s.values["HTTPSProxy"], s.values["HTTPSPort"] = "1", "static.corp", "3128"
	if got, keep := fromSettings(s, u, true, byMacOS); keep != keepFallback || len(got) != 1 || got[0].String() != "http://static.corp:3128" {
		t.Fatalf("a missing PAC file: %v %v", got, keep)
	}
}

// An evaluation macOS doesn't finish in time (its PAC daemon starting on
// a busy machine) leaves the static settings for this lookup only: the
// next asks again rather than keep a direct connection behind a proxy.
// A stand-in that never answers is late; macOS is never raced.
func TestPACLate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "proxy.pac")
	if err := os.WriteFile(file, []byte(`function FindProxyForURL(url, host) { return "PROXY p.corp:8080"; }`), 0o600); err != nil {
		t.Fatal(err)
	}
	never := func(ctx context.Context, _ []byte, _ url.URL) ([]*url.URL, error) {
		<-ctx.Done()
		return nil, errors.New("signal: killed")
	}
	slow := pacLookup{wait: 50 * time.Millisecond, evaluate: never}
	u, _ := url.Parse("wss://relay.example.com/")
	for _, c := range []struct {
		name   string
		static map[string]string
		want   string
	}{
		{"PAC only", nil, "direct"},
		{"a static proxy too", map[string]string{"HTTPSEnable": "1", "HTTPSProxy": "static.corp", "HTTPSPort": "3128"}, "http://static.corp:3128"},
	} {
		s := settings{values: map[string]string{"ProxyAutoConfigEnable": "1", "ProxyAutoConfigURLString": "file://" + file}}
		maps.Copy(s.values, c.static)
		got, keep := fromSettings(s, u, true, slow)
		if keep != 0 || names(got) != c.want {
			t.Errorf("%s: %q held %s, want %s held 0", c.name, names(got), keep, c.want)
		}
	}
	// One that fails at once is no late one: held briefly.
	fails := pacLookup{wait: time.Minute, evaluate: func(context.Context, []byte, url.URL) ([]*url.URL, error) {
		return nil, errors.New("a script error")
	}}
	s := settings{values: map[string]string{"ProxyAutoConfigEnable": "1", "ProxyAutoConfigURLString": "file://" + file}}
	if got, keep := fromSettings(s, u, true, fails); keep != keepFallback || got[0] != nil {
		t.Errorf("a failed evaluation: %v held %s", got, keep)
	}
}

// A PAC server that never answers is given up on, held briefly.
func TestPACTimeout(t *testing.T) {
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	defer srv.Close()
	defer close(hang)
	s := settings{values: map[string]string{"ProxyAutoConfigEnable": "1", "ProxyAutoConfigURLString": srv.URL + "/proxy.pac"}}
	u, _ := url.Parse("wss://relay.example.com/")
	began := time.Now()
	if got, keep := fromSettings(s, u, true, pacLookup{wait: 200 * time.Millisecond, evaluate: evaluate}); keep != keepFallback || got[0] != nil {
		t.Fatalf("got %v held %s", got, keep)
	}
	if time.Since(began) > 30*time.Second {
		t.Fatal("waited too long")
	}
}
