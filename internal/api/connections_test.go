package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/testcheck"
)

// fakeConnections keep one connection, and its key as the key store would.
type fakeConnections struct {
	saved model.Connection
	key   string
	add   bool
	err   error
}

func (f *fakeConnections) Connections() ([]model.Connection, error) {
	return []model.Connection{f.saved}, f.err
}

func (f *fakeConnections) SaveConnection(c model.Connection, key []byte, add bool) (model.Connection, error) {
	if f.err != nil {
		return model.Connection{}, f.err
	}
	c.HasKey = len(key) > 0
	f.saved, f.key, f.add = c, string(key), add
	return c, nil
}

func (f *fakeConnections) DeleteConnection(string) error { return f.err }

func (f *fakeConnections) TestConnection(context.Context, string) (model.ConnectionTest, error) {
	return model.ConnectionTest{Models: 3, Problem: "The server refused the key", NoList: true}, f.err
}

// A pasted key goes to the key store's side alone: no answer has it, and
// the log neither, also when the call fails.
func TestAConnectionsKeyIsNeverTold(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	key := "sk-" + "moss-0123456789"
	f := &fakeConnections{}
	c := client(t, New(Services{Connections: f}))
	req := &nushiv1.SaveConnectionRequest{Add: true, Key: []byte(key), Connection: &nushiv1.Connection{Name: "greenhouse", Api: "messages",
		BaseUrl: "https://green.example", Typed: []*nushiv1.TypedModel{{Id: "moss-1", Window: 5, Output: 2}}}}
	saved, err := c.SaveConnection(t.Context(), connect.NewRequest(req))
	testcheck.NoErr(t, err)
	if f.key != key || !f.add || f.saved.BaseURL != "https://green.example" || f.saved.Typed[0] != (model.TypedModel{ID: "moss-1", Window: 5, Output: 2}) {
		t.Errorf("saved %+v", f.saved)
	}
	listed, err := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	testcheck.NoErr(t, err)
	if got := listed.Msg.Connections; len(got) != 1 || !got[0].HasKey || got[0].Typed[0].Output != 2 {
		t.Errorf("listed %v", got)
	}
	tested, err := c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{Name: "greenhouse"}))
	testcheck.NoErr(t, err)
	if m := tested.Msg; m.Models != 3 || m.Problem != "The server refused the key" || !m.NoList {
		t.Errorf("tested %v", m)
	}
	f.err = errors.New("the key store is locked")
	_, failed := c.SaveConnection(t.Context(), connect.NewRequest(req))
	if connect.CodeOf(failed) != connect.CodeFailedPrecondition || !strings.Contains(failed.Error(), "locked") {
		t.Fatalf("a save that failed: %v", failed)
	}
	// One that can't be read doesn't hide the others.
	if listed, err = c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{})); err != nil || len(listed.Msg.Connections) != 1 || listed.Msg.Problem != "the key store is locked" {
		t.Errorf("listed %v, %v", listed, err)
	}
	for what, text := range map[string]string{"an answer": saved.Msg.String() + listed.Msg.String(), "the error": failed.Error(), "the log": log.String()} {
		if strings.Contains(text, key) {
			t.Errorf("the key is in %s: %s", what, text)
		}
	}
	if !strings.Contains(log.String(), "SaveConnection") {
		t.Errorf("nothing was logged: %s", log.String())
	}
}

// A daemon without the agent says so.
func TestNoConnections(t *testing.T) {
	c := client(t, New(Services{}))
	_, list := c.ListConnections(t.Context(), connect.NewRequest(&nushiv1.ListConnectionsRequest{}))
	_, save := c.SaveConnection(t.Context(), connect.NewRequest(&nushiv1.SaveConnectionRequest{}))
	_, del := c.DeleteConnection(t.Context(), connect.NewRequest(&nushiv1.DeleteConnectionRequest{}))
	_, test := c.TestConnection(t.Context(), connect.NewRequest(&nushiv1.TestConnectionRequest{}))
	for _, err := range []error{list, save, del, test} {
		if connect.CodeOf(err) != connect.CodeUnimplemented {
			t.Errorf("got %v", err)
		}
	}
}
