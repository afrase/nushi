package remote

import (
	"errors"
	"testing"

	"github.com/afrase/nushi/internal/model"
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

// Set writes what it changes into the settings file before it changes
// anything, and the file's change is what moves it; a file that refuses
// it refuses the Set. The same settings write nothing.
func TestSetSavesFirst(t *testing.T) {
	first, second := startRelay(t), startRelay(t)
	s := startRemote(t, t.TempDir(), first)
	var saved []model.RemoteSettings
	refuse := false
	s.UseSettings(func(was, next model.RemoteSettings) error {
		if refuse {
			return errors.New("settings.json has an error on line 3, so it wasn't changed")
		}
		if was != s.Get().RemoteSettings {
			t.Errorf("was %+v, in force %+v", was, s.Get().RemoteSettings)
		}
		saved = append(saved, next)
		s.UseRelay(next.Relay) // as the file's change does
		s.UseOn(next.On)
		return nil
	})
	if err := s.Set(true, first); err != nil || len(saved) != 0 {
		t.Fatalf("the same settings: %v, saved %+v", err, saved)
	}
	if err := s.Set(true, second); err != nil || len(saved) != 1 || saved[0] != (model.RemoteSettings{On: true, Relay: second}) {
		t.Fatalf("%v, saved %+v", err, saved)
	}
	testcheck.Wait(t, "connected at the second relay", func() bool {
		r := s.Get()
		return r.Relay == second && r.State == "connected"
	})
	if err := s.Set(false, second); err != nil || len(saved) != 2 || saved[1] != (model.RemoteSettings{Relay: second}) {
		t.Fatalf("off: %v, saved %+v", err, saved)
	}
	if r := s.Get(); r.On || r.State != "off" {
		t.Fatalf("after off: %+v", r)
	}
	refuse = true
	if err := s.Set(true, second); err == nil {
		t.Fatal("a refused switch turned remote access on")
	}
	if r := s.Get(); r.On || r.Relay != second {
		t.Fatalf("after a refusal: %+v", r)
	}
}

// The settings file's switch (UseOn) is kept in remote.json and starts
// or stops the link; on with no relay it can use, it says why.
func TestUseOn(t *testing.T) {
	dir := t.TempDir()
	relayURL := startRelay(t)
	s := startRemote(t, dir, relayURL)
	s.UseOn(false)
	if r := s.Get(); r.On || r.State != "off" {
		t.Fatalf("off: %+v", r)
	}
	if kept, err := store.New(dir).Remote(); err != nil || kept.On || kept.Relay != relayURL {
		t.Fatalf("remote.json %+v, %v", kept, err)
	}
	s.UseOn(true)
	testcheck.Wait(t, "connected again", func() bool { return s.Get().State == "connected" })
	s.UseOn(false)
	s.UseRelay("")
	s.UseOn(true)
	if r := s.Get(); !r.On || r.State != "norelay" || r.Error != "no relay is set" {
		t.Fatalf("on with no relay: %+v", r)
	}
}
