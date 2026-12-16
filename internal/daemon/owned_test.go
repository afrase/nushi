package daemon_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/daemon"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/gen/nushi/v1/nushiv1connect"
	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// client is the API of d, as the app calls it.
func client(t *testing.T, d *daemon.Daemon) nushiv1connect.NushiServiceClient {
	t.Helper()
	srv := httptest.NewServer(d.Socket)
	t.Cleanup(srv.Close)
	return nushiv1connect.NewNushiServiceClient(&http.Client{Transport: bearer{}}, srv.URL)
}

// relayOf is the relay remote access says.
func relayOf(t *testing.T, c nushiv1connect.NushiServiceClient) string {
	t.Helper()
	r, err := c.GetRemote(t.Context(), connect.NewRequest(&nushiv1.GetRemoteRequest{}))
	testcheck.NoErr(t, err)
	return r.Msg.GetRemote().GetRelay()
}

// fileText is the settings file's text.
func fileText(t *testing.T, d *daemon.Daemon) string {
	t.Helper()
	st, _ := d.Settings.State()
	b, err := os.ReadFile(st.Path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// The relay lives in the settings file (ADR 0166's 2026-12-15
// amendment): a hand edit moves remote access there, a value it can't
// take is its default (none), a key taken out is none (on, with no
// relay); Remote access's
// row (SetRemote) writes the file, and remote.json keeps the copy.
func TestTheRelayInTheSettingsFile(t *testing.T) {
	dir := t.TempDir()
	d := startedIn(t, &steps{}, dir)
	c := client(t, d)
	st, _ := d.Settings.State()

	testcheck.Write(t, st.Path, "{\n  // the team's\n  \"remote.relay\": \"wss://relay.example.com\"\n}\n")
	d.Settings.Look()
	if got := relayOf(t, c); got != "wss://relay.example.com" {
		t.Fatalf("relay %q after a hand edit", got)
	}
	if kept, _ := store.New(dir).Remote(); kept.Relay != "wss://relay.example.com" {
		t.Fatalf("remote.json %+v", kept)
	}
	testcheck.Write(t, st.Path, "{\"remote.relay\": \"https://relay.example.com\"}\n")
	d.Settings.Look()
	if got := relayOf(t, c); got != "" {
		t.Fatalf("relay %q from a value it can't take", got)
	}

	_, err := c.SetRemote(t.Context(), connect.NewRequest(&nushiv1.SetRemoteRequest{On: true, Relay: "wss://garden.example.com"}))
	testcheck.NoErr(t, err)
	if got := fileText(t, d); !strings.Contains(got, `"remote.relay": "wss://garden.example.com"`) {
		t.Fatalf("SetRemote wrote %q", got)
	}
	if got := relayOf(t, c); got != "wss://garden.example.com" {
		t.Fatalf("relay %q after SetRemote", got)
	}

	testcheck.Write(t, st.Path, "{\"remote.enable\": true}\n")
	d.Settings.Look()
	r, err := c.GetRemote(t.Context(), connect.NewRequest(&nushiv1.GetRemoteRequest{}))
	testcheck.NoErr(t, err)
	if got := r.Msg.GetRemote(); got.GetRelay() != "" || !got.GetOn() || got.GetError() != "no relay is set" {
		t.Fatalf("with the key taken out: %v", got)
	}

	testcheck.Write(t, st.Path, "{\"remote.relay\": \"wss://bakery.example.com\",}\n{")
	d.Settings.Look()
	d.Settings.Look() // so does one newly broken
	_, err = c.SetRemote(t.Context(), connect.NewRequest(&nushiv1.SetRemoteRequest{On: true, Relay: "wss://garden.example.com"}))
	if err == nil || relayOf(t, c) != "" {
		t.Fatalf("a broken file took the relay: %v", err)
	}
}

// A relay from before the settings file is moved into it at start, once,
// only where the file has no such key; the file's own wins.
func TestTheRelayMovesIntoTheSettingsFile(t *testing.T) {
	dir := t.TempDir()
	testcheck.NoErr(t, store.New(dir).SaveRemote(model.RemoteSettings{Relay: "wss://bakery.example.com"}))
	d := startedIn(t, &steps{}, dir)
	if got := fileText(t, d); !strings.Contains(got, `"remote.relay": "wss://bakery.example.com"`) {
		t.Fatalf("moved %q", got)
	}
	d.Close()

	other := t.TempDir()
	testcheck.NoErr(t, store.New(other).SaveRemote(model.RemoteSettings{Relay: "wss://bakery.example.com"}))
	testcheck.Write(t, filepath.Join(other, "User", "settings.json"), "{\"remote.relay\": \"wss://garden.example.com\"}\n")
	d = startedIn(t, &steps{}, other)
	if got := relayOf(t, client(t, d)); got != "wss://garden.example.com" {
		t.Fatalf("relay %q, want the file's", got)
	}
	if got := fileText(t, d); strings.Contains(got, "bakery") {
		t.Fatalf("the move wrote over the file's key: %q", got)
	}
}

// remoteOf is remote access as it says.
func remoteOf(t *testing.T, c nushiv1connect.NushiServiceClient) *nushiv1.Remote {
	t.Helper()
	r, err := c.GetRemote(t.Context(), connect.NewRequest(&nushiv1.GetRemoteRequest{}))
	testcheck.NoErr(t, err)
	return r.Msg.GetRemote()
}

// Remote access's switch lives in the settings file (ADR 0166's
// 2026-12-16 amendment): a hand edit turns it on and off, remote.json
// keeping the copy; the row's SetRemote writes it, and a broken file
// refuses it.
func TestRemoteOnInTheSettingsFile(t *testing.T) {
	dir := t.TempDir()
	d := startedIn(t, &steps{}, dir)
	c := client(t, d)
	st, _ := d.Settings.State()

	testcheck.Write(t, st.Path, "{\n  \"remote.relay\": \"wss://relay.example.com\",\n  \"remote.enable\": true\n}\n")
	d.Settings.Look()
	if r := remoteOf(t, c); !r.GetOn() || r.GetRelay() != "wss://relay.example.com" {
		t.Fatalf("after a hand edit: %v", r)
	}
	if kept, _ := store.New(dir).Remote(); !kept.On {
		t.Fatalf("remote.json %+v", kept)
	}
	testcheck.Write(t, st.Path, "{\"remote.relay\": \"wss://relay.example.com\"}\n")
	d.Settings.Look()
	if r := remoteOf(t, c); r.GetOn() || r.GetState() != "off" {
		t.Fatalf("with the key taken out: %v", r)
	}

	_, err := c.SetRemote(t.Context(), connect.NewRequest(&nushiv1.SetRemoteRequest{On: true, Relay: "wss://relay.example.com"}))
	testcheck.NoErr(t, err)
	if got := fileText(t, d); !strings.Contains(got, `"remote.enable": true`) {
		t.Fatalf("SetRemote wrote %q", got)
	}
	_, err = c.SetRemote(t.Context(), connect.NewRequest(&nushiv1.SetRemoteRequest{On: false, Relay: "wss://relay.example.com"}))
	testcheck.NoErr(t, err)
	if got := fileText(t, d); strings.Contains(got, "remote.enable") || remoteOf(t, c).GetOn() {
		t.Fatalf("SetRemote off wrote %q, the default taken out", got)
	}

	testcheck.Write(t, st.Path, "{\"remote.enable\": false,}\n{")
	d.Settings.Look()
	d.Settings.Look() // a file newly broken counts at the second look
	_, err = c.SetRemote(t.Context(), connect.NewRequest(&nushiv1.SetRemoteRequest{On: true, Relay: "wss://relay.example.com"}))
	if err == nil || remoteOf(t, c).GetOn() {
		t.Fatalf("a broken file turned remote access on: %v", err)
	}
}

// Remote access turned on before the settings file had its switch is
// moved into it at start, once, only where the file has no such key; the
// file's own wins, and turns it off.
func TestRemoteOnMovesIntoTheSettingsFile(t *testing.T) {
	dir := t.TempDir()
	on := model.RemoteSettings{On: true, Relay: "wss://bakery.example.com"}
	testcheck.NoErr(t, store.New(dir).SaveRemote(on))
	d := startedIn(t, &steps{}, dir)
	if got := fileText(t, d); !strings.Contains(got, `"remote.enable": true`) {
		t.Fatalf("moved %q", got)
	}
	d.Close()

	other := t.TempDir()
	testcheck.NoErr(t, store.New(other).SaveRemote(on))
	testcheck.Write(t, filepath.Join(other, "User", "settings.json"), "{\"remote.enable\": false}\n")
	d = startedIn(t, &steps{}, other)
	if r := remoteOf(t, client(t, d)); r.GetOn() {
		t.Fatalf("on, the file says off: %v", r)
	}
	if kept, _ := store.New(other).Remote(); kept.On {
		t.Fatalf("remote.json %+v", kept)
	}
}

// The assistant's Offers switch, off before the settings file had it, is
// moved into it at start; a hand edit while the assistant is off is
// kept for Turn on and reaches the app, and writes nothing in its home.
func TestOffersMoveIntoTheSettingsFile(t *testing.T) {
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "assistant", "assistant.json"), "{\"offers\": false}\n")
	d := startedIn(t, &steps{}, dir)
	if got := fileText(t, d); !strings.Contains(got, `"assistant.offers": false`) {
		t.Fatalf("moved %q", got)
	}
	c := client(t, d)
	st, _ := d.Settings.State()
	testcheck.Write(t, st.Path, "{\"assistant.offers\": true}\n")
	d.Settings.Look()
	a, err := c.GetAssistant(t.Context(), connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	testcheck.NoErr(t, err)
	if a.Msg.GetAssistant().GetOffersOff() {
		t.Fatalf("offers off after a hand edit: %v", a.Msg.GetAssistant())
	}
}

// assistantOf is the assistant as it says.
func assistantOf(t *testing.T, c nushiv1connect.NushiServiceClient) *nushiv1.Assistant {
	t.Helper()
	a, err := c.GetAssistant(t.Context(), connect.NewRequest(&nushiv1.GetAssistantRequest{}))
	testcheck.NoErr(t, err)
	return a.Msg.GetAssistant()
}

// The assistant on, and its agent, from before the settings file had
// them are moved into it at start, once, only where the file has no such
// key; the file's own wins, and turns it off as the daemon starts.
func TestTheAssistantMovesIntoTheSettingsFile(t *testing.T) {
	kept := "{\"on\": true, \"chat\": \"c_kept\", \"agent\": \"codex\"}\n"
	dir := t.TempDir()
	testcheck.Write(t, filepath.Join(dir, "assistant", "assistant.json"), kept)
	d := startedIn(t, &steps{}, dir)
	got := fileText(t, d)
	if !strings.Contains(got, `"assistant.enable": true`) || !strings.Contains(got, `"assistant.agent": "codex"`) {
		t.Fatalf("moved %q", got)
	}
	if a := assistantOf(t, client(t, d)); !a.GetOn() || a.GetAgent() != "codex" {
		t.Fatalf("after the move: %v", a)
	}
	d.Close()

	other := t.TempDir()
	testcheck.Write(t, filepath.Join(other, "assistant", "assistant.json"), kept)
	testcheck.Write(t, filepath.Join(other, "User", "settings.json"), "{\"assistant.enable\": false}\n")
	d = startedIn(t, &steps{}, other)
	c := client(t, d)
	testcheck.Wait(t, "the assistant turned off from the file", func() bool { return !assistantOf(t, c).GetOn() })
	if got := fileText(t, d); !strings.Contains(got, `"assistant.enable": false`) {
		t.Fatalf("the move wrote over the file's key: %q", got)
	}
}
