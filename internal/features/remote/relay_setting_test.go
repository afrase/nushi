package remote

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
)

// The settings file's relay (UseRelay) is kept in remote.json and, while
// remote access is on, its link starts again there; one it can't use
// leaves it on with no link, saying why, and pairing refused.
func TestUseRelay(t *testing.T) {
	dir := t.TempDir()
	first, second := startRelay(t), startRelay(t)
	s := startRemote(t, dir, first)
	s.UseRelay(second)
	testcheck.Wait(t, "connected at the second relay", func() bool {
		r := s.Get()
		return r.Relay == second && r.State == "connected"
	})
	if kept, err := store.New(dir).Remote(); err != nil || kept.Relay != second || !kept.On {
		t.Fatalf("remote.json %+v, %v", kept, err)
	}
	for relayURL, why := range map[string]string{"": "no relay is set", "https://relay.example.com": "the relay must be a ws:// or wss:// URL"} {
		s.UseRelay(relayURL)
		if r := s.Get(); !r.On || r.State != "norelay" || r.Error != why {
			t.Fatalf("%q: %+v", relayURL, r)
		}
		if _, err := s.StartPairing(); err == nil || err.Error() != why {
			t.Fatalf("%q: pairing %v", relayURL, err)
		}
	}
	s.UseRelay(first)
	testcheck.Wait(t, "connected at the first relay again", func() bool { return s.Get().State == "connected" })
}

// Off, the file's relay is only kept: nothing connects.
func TestUseRelayOff(t *testing.T) {
	dir := t.TempDir()
	s := startRemote(t, dir, startRelay(t))
	if err := s.Set(false, s.Get().Relay); err != nil {
		t.Fatal(err)
	}
	s.UseRelay("wss://relay.example.com")
	if r := s.Get(); r.On || r.State != "off" || r.Relay != "wss://relay.example.com" {
		t.Fatalf("%+v", r)
	}
}

// Set writes a changed relay into the settings file before it changes
// anything, and the file's change is what moves it; a file that refuses
// it refuses the Set. The same relay writes nothing.
func TestSetSavesTheRelayFirst(t *testing.T) {
	first, second := startRelay(t), startRelay(t)
	s := startRemote(t, t.TempDir(), first)
	var saved []string
	refuse := false
	s.UseSettings(func(relayURL string) error {
		if refuse {
			return errors.New("settings.json has an error on line 3, so it wasn't changed")
		}
		saved = append(saved, relayURL)
		s.UseRelay(relayURL) // as the file's change does
		return nil
	})
	if err := s.Set(true, first); err != nil || len(saved) != 0 {
		t.Fatalf("the same relay: %v, saved %q", err, saved)
	}
	if err := s.Set(true, second); err != nil || len(saved) != 1 || saved[0] != second {
		t.Fatalf("%v, saved %q", err, saved)
	}
	testcheck.Wait(t, "connected at the second relay", func() bool {
		r := s.Get()
		return r.Relay == second && r.State == "connected"
	})
	refuse = true
	if err := s.Set(false, first); err == nil {
		t.Fatal("a refused relay turned remote access off")
	}
	if r := s.Get(); !r.On || r.Relay != second {
		t.Fatalf("after a refusal: %+v", r)
	}
}
