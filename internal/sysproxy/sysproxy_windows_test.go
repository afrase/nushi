package sysproxy

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

// A WinHTTP proxy list: the request's scheme's entry first, then one for
// every scheme, then SOCKS; a port where the entry has none.
func TestProxyList(t *testing.T) {
	for _, c := range []struct {
		list   string
		secure bool
		want   string
	}{
		{"proxy.corp:8080", true, "http://proxy.corp:8080"},
		{"proxy.corp", false, "http://proxy.corp:80"},
		{"http=h.corp:80;https=s.corp:443", true, "http://s.corp:443"},
		{"http=h.corp:80;https=s.corp:443", false, "http://h.corp:80"},
		{"ftp=f.corp:21; socks=k.corp", true, "socks5://k.corp:1080"},
		{"socks=k.corp:9050 all.corp:3128", true, "http://all.corp:3128 socks5://k.corp:9050"},
		{"https=https://tls.corp", true, "https://tls.corp:443"},
		{"[::1]:8080", false, "http://[::1]:8080"},
		{"bad/entry user@host", false, ""},
	} {
		if got := proxyList(c.list, c.secure); names(got) != c.want {
			t.Errorf("%q secure %v: %q, want %q", c.list, c.secure, names(got), c.want)
		}
	}
}

// The exceptions: <local> for a name without dots, patterns, and an
// entry's scheme or port ignored.
func TestBypassed(t *testing.T) {
	list := "<local>;*.corp.example; 10.*;192.168.1.*;http://exact.example:8080"
	for host, want := range map[string]bool{
		"intranet":        true,
		"a.corp.example":  true,
		"corp.example":    true,
		"10.1.2.3":        true,
		"192.168.1.20":    true,
		"192.168.2.20":    false,
		"exact.example":   true,
		"github.com":      false,
		"api.github.com":  false,
		"[::1]":           false,
		"corp.example.io": false,
	} {
		if got := bypassed(list, host); got != want {
			t.Errorf("%s: %v, want %v", host, got, want)
		}
	}
	// An IPv6 entry in brackets, with a port or without (path.Match alone
	// would read the brackets as a character class).
	for _, c := range []struct {
		list, host string
		want       bool
	}{
		{"[fd00::1]", "fd00::1", true},
		{"[fd00::1]:8080", "fd00::1", true},
		{"http://[fd00::1]", "fd00::1", true},
		{"fd00::1", "fd00::1", true},
		{"[fd00::1]", "fd00::2", false},
		{"[fd00::*]", "fd00::5", true},
	} {
		if got := bypassed(c.list, c.host); got != c.want {
			t.Errorf("%q, %s: %v, want %v", c.list, c.host, got, c.want)
		}
	}
}

// A PAC file's answer when there is one; the static proxy (and its
// exceptions) without one, or when auto-detect found none; the static
// proxy, held only briefly, when the script failed, and not held when the
// lookup outlasted its wait.
func TestForURL(t *testing.T) {
	resetWPADMiss(t)
	u, _ := url.Parse("wss://relay.example/v1/listen/secret")
	var asked *url.URL
	pac := func(answer []*url.URL, err error) func(*url.URL, winSettings) ([]*url.URL, error) {
		return func(a *url.URL, _ winSettings) ([]*url.URL, error) { asked = a; return answer, err }
	}
	p, _ := url.Parse("http://pac.corp:3128")
	static := winSettings{proxy: "s.corp:8080", bypass: "<local>"}
	for _, c := range []struct {
		s    winSettings
		run  func(*url.URL, winSettings) ([]*url.URL, error)
		want string
		keep time.Duration
	}{
		{static, nil, "http://s.corp:8080", keepAnswer},
		{winSettings{autoDetect: true, proxy: "s.corp:8080"}, pac([]*url.URL{p, nil}, nil), "http://pac.corp:3128 direct", keepAnswer},
		{winSettings{autoDetect: true, proxy: "s.corp:8080"}, pac(nil, errNoScript), "http://s.corp:8080", keepAnswer},
		{winSettings{configURL: "http://wpad/x.pac", proxy: "s.corp:8080"}, pac(nil, errors.New("12167")), "http://s.corp:8080", keepFallback},
		{winSettings{configURL: "http://wpad/x.pac", proxy: "s.corp:8080"}, pac(nil, errPACLate), "http://s.corp:8080", 0},
		{winSettings{autoDetect: true}, pac(nil, errNoScript), "direct", keepAnswer},
		{winSettings{}, nil, "direct", keepAnswer},
	} {
		asked = nil
		got, keep := c.s.forURL(u, true, c.run)
		if names(got) != c.want || keep != c.keep {
			t.Errorf("%+v: %q held %s, want %q held %s", c.s, names(got), keep, c.want, c.keep)
		}
		if asked != nil && asked.String() != "https://relay.example/" {
			t.Errorf("the PAC file was asked %s", asked)
		}
	}
	for _, h := range []string{"localhost", "127.0.0.1", "[::1]"} {
		lo, _ := url.Parse("http://" + h + ":7000/x")
		if got, _ := static.forURL(lo, false, nil); names(got) != "direct" {
			t.Errorf("%s: %q, want direct", h, names(got))
		}
		kept := winSettings{proxy: "s.corp:8080", bypass: "<-loopback>"}
		if got, _ := kept.forURL(lo, false, nil); names(got) != "http://s.corp:8080" {
			t.Errorf("%s under <-loopback>: %q", h, names(got))
		}
	}
	local, _ := url.Parse("http://intranet:8080/x")
	if got, _ := static.forURL(local, false, nil); names(got) != "direct" {
		t.Errorf("a simple name: %q", names(got))
	}
}

// resetWPADMiss forgets auto-detect's last miss, before the test and after.
func resetWPADMiss(t *testing.T) {
	t.Helper()
	wpadMiss.at = time.Time{}
	t.Cleanup(func() { wpadMiss.at = time.Time{} })
}

// Auto-detect that found no PAC file isn't tried again, for any host,
// until wpadRetry has passed; a setup script still is.
func TestWPADMissHeld(t *testing.T) {
	resetWPADMiss(t)
	runs := 0
	none := func(*url.URL, winSettings) ([]*url.URL, error) { runs++; return nil, errNoScript }
	s := winSettings{autoDetect: true, proxy: "s.corp:8080"}
	for _, host := range []string{"https://a.example/", "https://b.example/"} {
		u, _ := url.Parse(host)
		if got, keep := s.forURL(u, true, none); names(got) != "http://s.corp:8080" || keep != keepAnswer {
			t.Errorf("%s: %q held %s", host, names(got), keep)
		}
	}
	if runs != 1 {
		t.Errorf("auto-detect ran %d times, want 1", runs)
	}
	script := winSettings{autoDetect: true, configURL: "http://wpad/x.pac"}
	u, _ := url.Parse("https://c.example/")
	script.forURL(u, true, none)
	if runs != 2 {
		t.Error("a setup script wasn't run after auto-detect's miss")
	}
	wpadMiss.at = time.Now().Add(-wpadRetry)
	s.forURL(u, true, none)
	if runs != 3 {
		t.Error("auto-detect wasn't tried again after wpadRetry")
	}
}

// A PAC lookup that outlasts its wait gives way to the static settings,
// not held; while it still runs no other starts; once it ends, the next
// runs again.
func TestBoundedLookup(t *testing.T) {
	resetWPADMiss(t)
	release := make(chan struct{})
	var runs atomic.Int32 // counted in bounded's goroutine
	p, _ := url.Parse("http://pac.corp:3128")
	run := bounded(func(*url.URL, winSettings) ([]*url.URL, error) {
		if runs.Add(1) == 1 {
			<-release
		}
		return []*url.URL{p}, nil
	}, 50*time.Millisecond)
	s := winSettings{configURL: "http://wpad/x.pac", proxy: "s.corp:8080"}
	u, _ := url.Parse("https://a.example/")
	start := time.Now()
	if got, keep := s.forURL(u, true, run); names(got) != "http://s.corp:8080" || keep != 0 {
		t.Errorf("a stuck lookup: %q held %s, want the static proxy, not held", names(got), keep)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("waited %s for a stuck lookup", waited)
	}
	if _, err := run(u, s); !errors.Is(err, errPACLate) || runs.Load() != 1 {
		t.Errorf("while one is stuck: %v, %d runs", err, runs.Load())
	}
	close(release)
	testcheck.Wait(t, "the stuck lookup to end", func() bool { return late.Load() == 0 })
	if got, keep := s.forURL(u, true, run); names(got) != "http://pac.corp:3128" || keep != keepAnswer || runs.Load() != 2 {
		t.Errorf("after the stuck one ended: %q held %s, %d runs", names(got), keep, runs.Load())
	}
}

// WinHTTP's own list for a PAC file's answer, in its order.
func TestPACProxies(t *testing.T) {
	if got := names(pacProxies("p1.corp:3128; https://h.corp:443")); got != "http://p1.corp:3128 https://h.corp:443" {
		t.Errorf("%q", got)
	}
}

// The real calls: the user's settings read, and a PAC file served here
// fetched and run by WinHTTP, as a setup script.
func TestWinHTTP(t *testing.T) {
	if _, err := userSettings(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy.pac" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		_, _ = fmt.Fprint(w, `function FindProxyForURL(url, host) {
  if (host == "direct.example") return "DIRECT";
  return "PROXY p1.example:3128; PROXY p2.example:8080";
}`)
	}))
	defer srv.Close()
	s := winSettings{configURL: srv.URL + "/proxy.pac"}
	for host, want := range map[string]string{
		"relay.example":  "http://p1.example:3128 http://p2.example:8080",
		"direct.example": "direct",
	} {
		got, err := autoProxy(&url.URL{Scheme: "https", Host: host, Path: "/"}, s)
		if err != nil || names(got) != want {
			t.Errorf("%s: %q, %v; want %q", host, names(got), err, want)
		}
	}
	if _, err := autoProxy(&url.URL{Scheme: "https", Host: "x.example", Path: "/"}, winSettings{configURL: srv.URL + "/missing.pac"}); err == nil {
		t.Error("a script that can't be fetched: no error")
	}
}
