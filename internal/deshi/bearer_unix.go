//go:build unix

package deshi

import (
	"net/http"
	"sync"

	harness "github.com/afrase/deshi"
)

// bearer is the way to the model servers. The library sends a key as
// X-Api-Key alone, and some gateways take it only as Authorization: Bearer.
// A server that refuses the key is asked once more with both, and one that
// then takes it gets both from the start until the daemon ends. Not both
// at once to everyone: a gateway that hands the headers on would have its
// vendor see a token that is none.
type bearer struct {
	http.RoundTripper

	servers sync.Map // that want it, by scheme and host
}

// client is the library's HTTP client: it shares nothing with the default
// one, and has no time limit, as a reply may take an hour.
func client() *http.Client {
	way := http.DefaultTransport
	if t, ok := way.(*http.Transport); ok {
		way = t.Clone()
	}
	return &http.Client{Transport: &bearer{RoundTripper: way}}
}

func (b *bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	key, server := r.Header.Get("X-Api-Key"), r.URL.Scheme+"://"+r.URL.Host
	vendor := harness.Connection{API: harness.APIMessages}.Address()
	if key == "" || server == vendor || r.Header.Get("Authorization") != "" { // the connection's own header wins
		return b.RoundTripper.RoundTrip(r)
	}
	both := r.Clone(r.Context())
	both.Header.Set("Authorization", "Bearer "+key)
	if _, ok := b.servers.Load(server); ok {
		return b.RoundTripper.RoundTrip(both)
	}
	resp, err := b.RoundTripper.RoundTrip(r)
	if err != nil || !refusesKey(resp) {
		return resp, err
	}
	if r.GetBody != nil {
		if both.Body, err = r.GetBody(); err != nil {
			return resp, nil //nolint:nilerr // the refusal says more
		}
	}
	_ = resp.Body.Close() // it was only read from
	if resp, err = b.RoundTripper.RoundTrip(both); err == nil && !refusesKey(resp) {
		b.servers.Store(server, struct{}{})
	}
	return resp, err
}

func refusesKey(r *http.Response) bool {
	return r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden
}
