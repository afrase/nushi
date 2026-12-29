package relay

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// KeepAlive is how often a client pings the relay; a client that hears
// nothing back for three times as long drops the connection.
var KeepAlive = 25 * time.Second

// MaxMessage is the largest message a client takes from a relay: a Noise
// message. A bigger one ends the connection.
const MaxMessage = 65535

// Dialer connects to a relay.
type Dialer struct {
	// Proxies names the proxies to try for a URL, in order; a nil entry is
	// a direct connection. Nil connects directly.
	Proxies func(*url.URL) ([]*url.URL, error)
}

// Listen waits for a dialer at key's id (ListenID), proving to the relay
// it holds key; the connection's first ReadMessage returns the dialer's
// first message.
func (d *Dialer) Listen(ctx context.Context, relay string, key ed25519.PrivateKey) (*Conn, error) {
	id := ListenID(key.Public().(ed25519.PublicKey)) //nolint:forcetypeassert // an ed25519 key's Public is an ed25519.PublicKey
	c, err := d.connect(ctx, relay, "listen", id)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if err := c.prove(id, key); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// prove answers the relay's challenge with key's signature.
func (c *Conn) prove(id string, key ed25519.PrivateKey) error {
	_ = c.ws.SetReadDeadline(time.Now().Add(20 * time.Second))
	old := errors.New("the relay didn't ask for the listen key's proof: is it an older nushi-relay?")
	kind, m, err := c.ws.ReadMessage()
	if err != nil {
		return fmt.Errorf("%w (%w)", old, err)
	}
	challenge, ok := bytes.CutPrefix(m, []byte(challengeTag))
	if kind != websocket.BinaryMessage || !ok || len(challenge) != 32 {
		return old
	}
	sig := ed25519.Sign(key, proven(id, challenge))
	if err := c.WriteMessage(append(key.Public().(ed25519.PublicKey), sig...)); err != nil { //nolint:forcetypeassert // as above
		return err
	}
	if _, m, err = c.ws.ReadMessage(); err != nil {
		return fmt.Errorf("the relay refused the listen key: %w", err)
	} else if len(m) != 0 {
		return errors.New("the relay sent a message before a dialer")
	}
	_ = c.ws.SetReadDeadline(time.Now().Add(3 * c.every))
	return nil
}

// Dial meets the listener waiting at id.
func (d *Dialer) Dial(ctx context.Context, relay, id string) (*Conn, error) {
	return d.connect(ctx, relay, "dial", id)
}

func (d *Dialer) connect(ctx context.Context, relay, side, id string) (*Conn, error) {
	u, err := url.Parse(relay)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
		return nil, fmt.Errorf("the relay %q isn't a ws:// or wss:// URL", relay)
	}
	if !validID.MatchString(id) {
		return nil, errors.New("invalid relay id")
	}
	u = u.JoinPath("v1", url.PathEscape(side), url.PathEscape(id))
	proxies := []*url.URL{nil}
	if d.Proxies != nil {
		if proxies, err = d.Proxies(u); err != nil {
			return nil, err
		}
	}
	var errs []error
	for _, p := range proxies {
		gp := forGorilla(p)
		wd := websocket.Dialer{Proxy: func(*http.Request) (*url.URL, error) { return gp, nil }, HandshakeTimeout: 20 * time.Second}
		ws, resp, err := wd.DialContext(ctx, u.String(), nil) //nolint:bodyclose // gorilla's Dial: the body of a failed handshake needn't be closed
		if err == nil {
			return newConn(ws), nil
		}
		if resp != nil {
			err = fmt.Errorf("the relay answered %s", resp.Status)
		}
		if p != nil {
			err = fmt.Errorf("through the proxy %s: %w", p.Redacted(), err)
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

// forGorilla is the proxy p as gorilla's dialer takes it, which knows
// http and socks5 only. Its SOCKS5 dialer already sends the relay's host
// name to the proxy, which is what socks5h (curl's and ssh -D's name for
// it) means, so socks5h is socks5 to it.
func forGorilla(p *url.URL) *url.URL {
	if p == nil || p.Scheme != "socks5h" {
		return p
	}
	q := *p
	q.Scheme = "socks5"
	return &q
}

// Conn is a connection to a relay, carrying binary messages to and from
// the peer. It keeps itself alive with pings.
type Conn struct {
	ws    *websocket.Conn
	wmu   sync.Mutex
	done  chan struct{}
	once  sync.Once
	first []byte
	every time.Duration
}

func newConn(ws *websocket.Conn) *Conn {
	every := KeepAlive
	c := &Conn{ws: ws, done: make(chan struct{}), every: every}
	ws.SetReadLimit(MaxMessage)
	alive := func() { _ = ws.SetReadDeadline(time.Now().Add(3 * every)) }
	alive()
	ws.SetPongHandler(func(string) error { alive(); return nil })
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-t.C:
				if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(every)) != nil {
					_ = c.Close()
					return
				}
			}
		}
	}()
	return c
}

// Wait blocks until the peer's first message has come; ReadMessage then
// returns it.
func (c *Conn) Wait() error {
	m, err := c.ReadMessage()
	c.first = m
	return err
}

// ReadMessage returns the peer's next message.
func (c *Conn) ReadMessage() ([]byte, error) {
	if m := c.first; m != nil {
		c.first = nil
		return m, nil
	}
	kind, m, err := c.ws.ReadMessage()
	if err != nil {
		return nil, err
	}
	if kind != websocket.BinaryMessage {
		return nil, errors.New("relay: a message that isn't binary")
	}
	_ = c.ws.SetReadDeadline(time.Now().Add(3 * c.every))
	return m, nil
}

// WriteMessage sends one message to the peer.
func (c *Conn) WriteMessage(m []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(3 * c.every))
	return c.ws.WriteMessage(websocket.BinaryMessage, m)
}

// Close ends the connection.
func (c *Conn) Close() error {
	c.once.Do(func() { close(c.done) })
	return c.ws.Close()
}
