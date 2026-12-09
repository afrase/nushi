package sysproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/afrase/nushi/internal/procgroup"
)

// pacLookup is how a PAC file is asked: the lookup bounded by wait (the
// daemon's timeout; a test's own), its script evaluated by evaluate
// (macOS, through evaluate below; a test's stand-in).
type pacLookup struct {
	wait     time.Duration
	evaluate func(ctx context.Context, script []byte, asked url.URL) ([]*url.URL, error)
}

// errLate is an evaluation that outlasted its wait. macOS runs a PAC file
// in CFNetworkAgent, a system daemon launchd starts on the first one, so
// a busy machine's first answer can be late where the next is quick.
var errLate = errors.New("macOS didn't evaluate the PAC file in time")

// run fetches the PAC file at pacURL (directly) and asks what it says for
// u, which is only a scheme, host and port. The fetch and the evaluation
// are each given p.wait; an evaluation that outlasts it is errLate.
func (p pacLookup) run(pacURL string, u *url.URL) ([]*url.URL, error) {
	ctx, cancel := context.WithTimeout(context.Background(), p.wait)
	script, err := fetch(ctx, pacURL)
	cancel()
	if err != nil {
		return nil, err
	}
	// CFNetwork knows http and https; a WebSocket URL is asked as either.
	asked := url.URL{Scheme: map[string]string{"wss": "https", "ws": "http", "https": "https", "http": "http"}[u.Scheme], Host: u.Host, Path: "/"}
	ctx, cancel = context.WithTimeout(context.Background(), p.wait)
	defer cancel()
	proxies, err := p.evaluate(ctx, script, asked)
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("%w (%s): %w", errLate, p.wait, err)
	}
	return proxies, err
}

// pacTransport fetches PAC files, directly; a connection isn't kept for
// the next fetch, minutes away.
var pacTransport = &http.Transport{Proxy: nil, DisableKeepAlives: true}

// fetch reads a PAC file: http(s), directly, or file://; 1 MB at most.
func fetch(ctx context.Context, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	var r io.ReadCloser
	if u.Scheme == "file" {
		if r, err = os.Open(u.Path); err != nil {
			return nil, err
		}
	} else {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, http.NoBody)
		if err != nil {
			return nil, err
		}
		resp, err := pacTransport.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("the PAC file: %s", resp.Status)
		}
		r = resp.Body
	}
	defer r.Close() //nolint:errcheck // read-only
	b, err := io.ReadAll(io.LimitReader(r, 1<<20+1))
	if err == nil && len(b) > 1<<20 {
		err = errors.New("the PAC file is over 1 MB")
	}
	return b, err
}

// pacScript evaluates a PAC file (on stdin) for a URL (its argument) with
// CFNetwork, and prints the proxies it names as JSON.
const pacScript = `ObjC.import('Foundation'); ObjC.import('CoreServices');
function run(argv) {
  const data = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile;
  const script = $.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding);
  const res = $.CFNetworkCopyProxiesForAutoConfigurationScript(script, $.NSURL.URLWithString(argv[0]), Ref());
  const list = ObjC.castRefToObject(res), out = [];
  for (let i = 0; i < list.count; i++) out.push(ObjC.deepUnwrap(list.objectAtIndex(i)));
  return JSON.stringify(out);
}`

// pacProxy is one of the proxies pacScript prints: CFNetwork's proxy
// dictionary, of which Nushi reads the type, host and port.
type pacProxy struct {
	Host string  `json:"kCFProxyHostNameKey"`
	Port float64 `json:"kCFProxyPortNumberKey"`
	Type string  `json:"kCFProxyTypeKey"`
}

// evaluate asks macOS what the PAC file script says for asked: CFNetwork,
// through osascript.
func evaluate(ctx context.Context, script []byte, asked url.URL) ([]*url.URL, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", pacScript, asked.String()) //nolint:gosec // osascript with our own script
	cmd.Stdin = bytes.NewReader(script)
	procgroup.Bound(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("evaluating the PAC file: %w", err)
	}
	var entries []pacProxy
	if err := json.Unmarshal(out, &entries); err != nil {
		return nil, err
	}
	var proxies []*url.URL
	for _, e := range entries {
		addr := net.JoinHostPort(e.Host, strconv.Itoa(int(e.Port)))
		switch e.Type {
		case "kCFProxyTypeNone":
			proxies = append(proxies, nil)
		case "kCFProxyTypeHTTP", "kCFProxyTypeHTTPS":
			proxies = append(proxies, &url.URL{Scheme: "http", Host: addr})
		case "kCFProxyTypeSOCKS":
			proxies = append(proxies, &url.URL{Scheme: "socks5", Host: addr})
		}
	}
	if len(proxies) == 0 {
		return nil, errors.New("the PAC file named no proxy Nushi can use")
	}
	return proxies, nil
}
