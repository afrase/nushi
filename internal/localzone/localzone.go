//go:build !windows

// Package localzone is the system's time zone as it is now, read again on
// each call. Go loads the local zone once per process (time.Local), so a
// daemon left running across travel, or a zone changed in System
// Settings, would place the assistant's schedules and day files in the
// zone it started in until it restarts (ADR 0168).
package localzone

import (
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// localtime is the link the system's zone is set by, on the Mac and on
// most Linux systems.
const localtime = "/etc/localtime"

// system follows this machine's zone.
var system = &follower{readlink: os.Readlink, lookupEnv: os.LookupEnv, load: time.LoadLocation}

// Zone is the system's zone now: /etc/localtime's link target under a
// zoneinfo folder, loaded with time.LoadLocation and kept until the target
// changes. It is time.Local when TZ is set (Go's own zone follows TZ, and
// so does the user's choice), when /etc/localtime is a copied file (some
// Linux systems) or no link, or when the name doesn't load. Windows has
// its own Zone, always time.Local.
func Zone() *time.Location { return system.zone() }

// follower is the zone of the last link target it read, kept so a tick
// with no change loads nothing.
type follower struct {
	readlink  func(string) (string, error)
	lookupEnv func(string) (string, bool)
	load      func(string) (*time.Location, error)

	mu     sync.Mutex
	target string         // the link target loc was resolved from
	loc    *time.Location // nil before the first call
}

// zone is the zone now; one log line when it differs from the last call's.
func (f *follower) zone() *time.Location {
	loc, target := f.resolve()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loc != nil && f.loc.String() != loc.String() {
		slog.Info("the time zone changed", "from", f.loc.String(), "to", loc.String())
	}
	f.target, f.loc = target, loc
	return loc
}

// resolve is the zone now and the link target it came from ("" when
// there is none); an unchanged target answers the kept zone without
// loading, so a target that doesn't load warns once, not on every tick.
// The load runs outside the lock: a zone file is read.
func (f *follower) resolve() (*time.Location, string) {
	if _, set := f.lookupEnv("TZ"); set {
		return local(), ""
	}
	target, err := f.readlink(localtime)
	if err != nil {
		return local(), "" // a copied file, or no /etc/localtime
	}
	f.mu.Lock()
	kept, keptTarget := f.loc, f.target
	f.mu.Unlock()
	if kept != nil && keptTarget == target {
		return kept, target
	}
	name, ok := zoneName(target)
	if !ok {
		return local(), target
	}
	loc, err := f.load(name)
	if err != nil {
		slog.Warn("reading the time zone", "zone", name, "err", err)
		return local(), target
	}
	return loc, target
}

// zoneName is the zone database's name in a link target: what follows its
// last "zoneinfo/" folder ("/var/db/timezone/zoneinfo/Asia/Tokyo" on the
// Mac, "../usr/share/zoneinfo/Europe/Berlin" or "/etc/zoneinfo/UTC" on
// Linux).
func zoneName(target string) (string, bool) {
	const dir = "zoneinfo/"
	i := strings.LastIndex(target, dir)
	if i < 0 || (i > 0 && target[i-1] != '/') {
		return "", false
	}
	name := target[i+len(dir):]
	return name, name != ""
}

// local is Go's own zone, read once per process.
func local() *time.Location {
	return time.Local //nolint:gosmopolitan // the machine's own zone, as the app shows a time
}
