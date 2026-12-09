package sysproxy

import (
	"errors"
	"log/slog"
	"net"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// UseShellEnviron does nothing on Windows: the daemon's own environment
// and the user's settings name the proxies, as on the Mac (ADR 0101).
func UseShellEnviron(func() []string) {}

// envConfig is env's proxies: HTTPS_PROXY, HTTP_PROXY,
// NO_PROXY (ALL_PROXY isn't read on Windows: the settings are WinHTTP's).
func envConfig(env []string) *httpproxy.Config { return baseConfig(env) }

// timeout bounds each of WinHTTP's network steps in fetching a PAC file
// (WinHttpSetTimeouts: resolving, connecting, sending, receiving). Those
// don't cover auto-detect's DHCP and DNS look or running the script, so a
// whole lookup is waited for at most pacWaits times it (bounded).
const timeout = 10 * time.Second

// pacWaits is how many timeouts a whole PAC lookup is waited for.
const pacWaits = 3

// systemLookup reads the user's proxy settings (Settings › Network ›
// Proxy, which WinINet and WinHTTP share) through WinHTTP (winhttp_windows.go).
func systemLookup(u *url.URL, secure bool) ([]*url.URL, time.Duration) {
	s, err := userSettings()
	if err != nil {
		slog.Warn("reading Windows' proxy settings; going direct", "err", err)
		return []*url.URL{nil}, keepFallback
	}
	return s.forURL(u, secure, bounded(autoProxy, pacWaits*timeout))
}

// winSettings is WINHTTP_CURRENT_USER_IE_PROXY_CONFIG in Go's strings.
type winSettings struct {
	autoDetect bool   // "Automatically detect settings": WPAD
	configURL  string // "Use setup script": a PAC file's URL
	proxy      string // "Use a proxy server": "host:port", or "http=…;https=…;socks=…"
	bypass     string // its exceptions, ";"-separated; "<local>" is names without dots
}

// errPACLate is bounded's answer when a PAC lookup outlasted its wait,
// or one that did is still running.
var errPACLate = errors.New("the PAC lookup took too long")

// late counts PAC lookups still running after bounded stopped waiting for
// them.
var late atomic.Int32

// bounded is run, waited for at most wait, so a stuck lookup doesn't hold
// every request to the host: For's callers for it wait on its answer. One
// still running then is left to finish on its own, its answer dropped
// (the static settings stand in, not kept, so the next lookup asks
// again), and while it runs no other starts, so a WinHTTP that never
// answers holds one thread, not one per host and retry.
func bounded(run func(*url.URL, winSettings) ([]*url.URL, error), wait time.Duration) func(*url.URL, winSettings) ([]*url.URL, error) {
	return func(asked *url.URL, s winSettings) ([]*url.URL, error) {
		if late.Load() > 0 {
			return nil, errPACLate
		}
		type answer struct {
			proxies []*url.URL
			err     error
		}
		done := make(chan answer, 1)
		go func() {
			p, err := run(asked, s)
			done <- answer{p, err}
		}()
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case a := <-done:
			return a.proxies, a.err
		case <-timer.C:
			late.Add(1)
			go func() {
				<-done
				late.Add(-1)
			}()
			return nil, errPACLate
		}
	}
}

// errNoScript is autoProxy's answer when auto-detect found no PAC file to
// run: the settings' static proxy stands, and that is no failure.
var errNoScript = errors.New("no PAC file found")

// wpadRetry is how long auto-detect's finding no PAC file holds for every
// host: on a network with no WPAD, each look is DHCP's and DNS's time, which
// For's per-host cache alone would spend again on each new host.
const wpadRetry = 5 * time.Minute

// wpadMiss is when auto-detect last found no PAC file.
var wpadMiss struct {
	sync.Mutex
	at time.Time
}

// forURL says what the settings name for u: direct for a loopback host,
// as Windows sends one unless the exceptions say <-loopback>; else a PAC
// file's answer (WinHTTP fetches and runs it, through run) when there is
// one, else the static proxy unless the exceptions send u's host direct;
// and how long that holds. When a PAC file couldn't be read or run the
// static settings stand in, as Windows does (and as the Mac's lookup
// does), held briefly (keepFallback); when the lookup outlasted its wait,
// not held.
func (s winSettings) forURL(u *url.URL, secure bool, run func(*url.URL, winSettings) ([]*url.URL, error)) ([]*url.URL, time.Duration) {
	if loopback(u.Hostname()) && !strings.Contains(strings.ToLower(s.bypass), "<-loopback>") {
		return []*url.URL{nil}, keepAnswer
	}
	if s.configURL == "" && s.autoDetect {
		wpadMiss.Lock()
		missed := !wpadMiss.at.IsZero() && time.Since(wpadMiss.at) < wpadRetry
		wpadMiss.Unlock()
		if missed {
			return s.static(u, secure), keepAnswer
		}
	}
	if s.autoDetect || s.configURL != "" {
		// WinHTTP knows http and https; a WebSocket URL is asked as either.
		asked := &url.URL{Scheme: map[bool]string{true: "https", false: "http"}[secure], Host: u.Host, Path: "/"}
		proxies, err := run(asked, s)
		switch {
		case err == nil:
			return proxies, keepAnswer
		case errors.Is(err, errPACLate):
			slog.Warn("running the PAC file; using the static proxy settings this once", "err", err)
			return s.static(u, secure), 0
		case errors.Is(err, errNoScript):
			wpadMiss.Lock()
			wpadMiss.at = time.Now()
			wpadMiss.Unlock()
		default:
			slog.Warn("running the PAC file; using the static proxy settings", "err", err)
			return s.static(u, secure), keepFallback
		}
	}
	return s.static(u, secure), keepAnswer
}

// loopback says host is this machine's own: localhost, or a loopback
// address.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// static is the proxy list's proxy for u's scheme, else its proxy for
// every scheme, else its SOCKS one, unless the exceptions send u's host
// direct.
func (s winSettings) static(u *url.URL, secure bool) []*url.URL {
	if s.proxy == "" || bypassed(s.bypass, u.Hostname()) {
		return []*url.URL{nil}
	}
	if p := proxyList(s.proxy, secure); len(p) > 0 {
		return p[:1]
	}
	return []*url.URL{nil}
}

// proxyList reads a WinHTTP proxy list, entries separated by ";" or
// spaces, each "[<scheme>=][<scheme>://]<host>[:<port>]": those for the
// request's scheme (https= or http=) first, then those for any scheme,
// then the SOCKS ones. An entry for another scheme (ftp=) is left out.
func proxyList(list string, secure bool) []*url.URL {
	own := map[bool]string{true: "https", false: "http"}[secure]
	var mine, all, socks []*url.URL
	for e := range strings.FieldsFuncSeq(list, func(r rune) bool { return r == ';' || r == ' ' || r == '\t' }) {
		scheme, server, ok := strings.Cut(e, "=")
		if !ok {
			scheme, server = "", e
		}
		p := proxyURL(server, strings.EqualFold(scheme, "socks"))
		if p == nil {
			continue
		}
		switch strings.ToLower(scheme) {
		case own:
			mine = append(mine, p)
		case "":
			all = append(all, p)
		case "socks":
			socks = append(socks, p)
		}
	}
	return append(append(mine, all...), socks...)
}

// proxyURL is a list entry's server as a proxy URL: http (port 80) unless
// it names its scheme, socks5 (port 1080) for a socks= entry; nil when it
// isn't a host.
func proxyURL(server string, socks bool) *url.URL {
	scheme, port := "http", "80"
	if socks {
		scheme, port = "socks5", "1080"
	}
	if s, rest, ok := strings.Cut(server, "://"); ok {
		scheme, server = strings.ToLower(s), rest
		if scheme == "https" {
			port = "443"
		}
	}
	server = strings.TrimSuffix(server, "/")
	if server == "" || strings.ContainsAny(server, "/@") {
		return nil
	}
	if _, _, err := net.SplitHostPort(server); err != nil {
		server = net.JoinHostPort(strings.Trim(server, "[]"), port)
	}
	return &url.URL{Scheme: scheme, Host: server}
}

// bypassed says whether the exceptions list sends host direct: "<local>"
// for a name without dots, or an entry matched as a pattern (*.corp.example,
// 10.*, 192.168.1.*, [fd00::1]); a scheme, port or brackets on an entry
// are ignored.
func bypassed(list, host string) bool {
	host = strings.ToLower(strings.Trim(host, "[]"))
	for e := range strings.FieldsFuncSeq(strings.ToLower(list), func(r rune) bool { return r == ';' || r == ' ' || r == '\t' || r == ',' }) {
		if e == "<local>" {
			if !strings.Contains(host, ".") && !strings.Contains(host, ":") {
				return true
			}
			continue
		}
		if _, rest, ok := strings.Cut(e, "://"); ok {
			e = rest
		}
		if h, _, err := net.SplitHostPort(e); err == nil {
			e = h
		} else if strings.HasPrefix(e, "[") && strings.HasSuffix(e, "]") {
			e = e[1 : len(e)-1] // an IPv6 address without a port, not a class
		}
		if m, _ := path.Match(e, host); m || strings.HasPrefix(e, "*.") && host == e[2:] {
			return true
		}
	}
	return false
}

// pacProxies reads the list WinHTTP gives for a PAC file's answer, in its
// order: a PROXY entry as host:port (an HTTP proxy), an HTTPS one as
// https://host:port. WinHTTP gives no more than that (ADR 0162): a DIRECT
// after the proxies is dropped, so a proxy that's down isn't gone around,
// and SOCKS isn't read, an answer that starts with it coming back as no
// proxy at all (direct).
func pacProxies(list string) []*url.URL {
	var out []*url.URL
	for e := range strings.FieldsFuncSeq(list, func(r rune) bool { return r == ';' || r == ' ' || r == '\t' }) {
		if p := proxyURL(e, false); p != nil {
			out = append(out, p)
		}
	}
	return out
}
