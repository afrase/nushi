package sysproxy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"os/exec"
	"path"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/afrase/nushi/internal/procgroup"
)

// UseShellEnviron leaves the daemon's own environment in place on the
// Mac: the daemon starts through the login shell (`-l -c`) anyway, and
// what only the interactive shell sets (`-l -i`, which environ reads)
// must not beat scutil's settings or the PAC file.
func UseShellEnviron(func() []string) {}

// envConfig is env's proxies: HTTPS_PROXY, HTTP_PROXY, NO_PROXY
// (ALL_PROXY isn't read on the Mac: the settings are scutil's).
func envConfig(env []string) *httpproxy.Config { return baseConfig(env) }

// timeout bounds each outside step: scutil, fetching a PAC file,
// evaluating it.
const timeout = 10 * time.Second

// systemLookup reads the network settings `scutil --proxy` prints.
func systemLookup(u *url.URL, secure bool) ([]*url.URL, time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy")
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return []*url.URL{nil}, keepFallback
	}
	return fromSettings(parse(out), u, secure, pacLookup{wait: timeout, evaluate: evaluate})
}

// settings is scutil's proxy dictionary: its values, and the exceptions.
type settings struct {
	values     map[string]string
	exceptions []string
}

// parse reads `scutil --proxy`: "Key : value" lines, and the exceptions
// list as an array of "N : value" lines.
func parse(out []byte) settings {
	s := settings{values: map[string]string{}}
	inList := false
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, " : ")
		switch {
		case line == "}":
			inList = false
		case !ok:
		case inList:
			s.exceptions = append(s.exceptions, v)
		case k == "ExceptionsList":
			inList = true
		default:
			s.values[k] = v
		}
	}
	return s
}

// fromSettings says what the settings name for u, a PAC file asked
// through p, and how long that holds: when a PAC file couldn't be read or
// run the static settings stand in, as macOS does, held briefly
// (keepFallback), and when macOS didn't evaluate it in time, not held.
func fromSettings(s settings, u *url.URL, secure bool, p pacLookup) ([]*url.URL, time.Duration) {
	v := s.values
	if v["ProxyAutoConfigEnable"] == "1" && v["ProxyAutoConfigURLString"] != "" {
		proxies, err := p.run(v["ProxyAutoConfigURLString"], u)
		switch {
		case err == nil:
			return proxies, keepAnswer
		case errors.Is(err, errLate):
			slog.Warn("evaluating the PAC file; using the static proxy settings this once", "err", err)
			return s.static(u, secure), 0
		}
		return s.static(u, secure), keepFallback
	}
	return s.static(u, secure), keepAnswer
}

// static is the HTTPS (or HTTP) proxy, else the SOCKS one, unless the
// exceptions send u's host direct.
func (s settings) static(u *url.URL, secure bool) []*url.URL {
	v := s.values
	if s.excepted(u.Hostname()) {
		return []*url.URL{nil}
	}
	kind := "HTTP"
	if secure {
		kind = "HTTPS"
	}
	switch {
	case v[kind+"Enable"] == "1" && v[kind+"Proxy"] != "":
		return []*url.URL{{Scheme: "http", Host: net.JoinHostPort(v[kind+"Proxy"], v[kind+"Port"])}}
	case v["SOCKSEnable"] == "1" && v["SOCKSProxy"] != "":
		return []*url.URL{{Scheme: "socks5", Host: net.JoinHostPort(v["SOCKSProxy"], v["SOCKSPort"])}}
	}
	return []*url.URL{nil}
}

// excepted says whether the settings send host direct: a name without dots
// when simple names are excluded, or an exceptions entry (a name, a
// pattern such as *.local, or an address range such as 169.254/16).
func (s settings) excepted(host string) bool {
	if s.values["ExcludeSimpleHostnames"] == "1" && !strings.Contains(host, ".") {
		return true
	}
	host = strings.ToLower(host)
	ip := net.ParseIP(host)
	for _, e := range s.exceptions {
		e = strings.ToLower(strings.TrimSpace(e))
		if base, bits, ok := strings.Cut(e, "/"); ok && ip != nil {
			parts := strings.Split(base, ".")
			for len(parts) < 4 {
				parts = append(parts, "0")
			}
			if _, n, err := net.ParseCIDR(strings.Join(parts, ".") + "/" + bits); err == nil && n.Contains(ip) {
				return true
			}
			continue
		}
		if m, _ := path.Match(e, host); m || e == host || strings.HasPrefix(e, "*.") && host == e[2:] {
			return true
		}
	}
	return false
}
