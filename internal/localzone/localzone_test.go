//go:build !windows

package localzone

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeSystem is a machine whose /etc/localtime and TZ a test sets, and
// whose loads it counts.
type fakeSystem struct {
	target  string // "" for a copied file
	tz      *string
	loads   []string
	refuses string // a name that doesn't load
}

func (s *fakeSystem) follower() *follower {
	return &follower{
		readlink: func(path string) (string, error) {
			if path != localtime {
				return "", errors.New("read " + path)
			}
			if s.target == "" {
				return "", syscall.EINVAL // what readlink says of a regular file
			}
			return s.target, nil
		},
		lookupEnv: func(key string) (string, bool) {
			if key == "TZ" && s.tz != nil {
				return *s.tz, true
			}
			return "", false
		},
		load: func(name string) (*time.Location, error) {
			s.loads = append(s.loads, name)
			if name == s.refuses {
				return nil, errors.New("unknown time zone " + name)
			}
			return time.LoadLocation(name)
		},
	}
}

// The zone follows the link's target from one call to the next, loads
// only when it changes, and falls back to Go's own zone when the link
// can't say.
func TestZone(t *testing.T) {
	sys := &fakeSystem{target: "/var/db/timezone/zoneinfo/Asia/Tokyo"}
	f := sys.follower()
	if got := f.zone().String(); got != "Asia/Tokyo" {
		t.Fatalf("zone %q, want Asia/Tokyo", got)
	}
	if got := f.zone().String(); got != "Asia/Tokyo" || len(sys.loads) != 1 {
		t.Errorf("zone %q after %d loads, want Asia/Tokyo after 1", got, len(sys.loads))
	}

	sys.target = "../usr/share/zoneinfo/America/New_York" // travel
	if got := f.zone().String(); got != "America/New_York" {
		t.Errorf("after the change, zone %q, want America/New_York", got)
	}

	tests := []struct {
		name   string
		target string
		tz     *string
	}{
		{"a copied file", "", nil},
		{"TZ set", "/var/db/timezone/zoneinfo/Asia/Tokyo", new("Europe/Berlin")},
		{"TZ set empty", "/var/db/timezone/zoneinfo/Asia/Tokyo", new("")},
		{"a name that doesn't load", "/usr/share/zoneinfo/Mars/Olympus_Mons", nil},
		{"no zoneinfo folder", "/opt/zones/Asia/Tokyo", nil},
		{"a folder only named like it", "/usr/share/myzoneinfo/Asia/Tokyo", nil},
		{"the zoneinfo folder itself", "/usr/share/zoneinfo/", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sys := &fakeSystem{target: tt.target, tz: tt.tz, refuses: "Mars/Olympus_Mons"}
			f := sys.follower()
			for range 2 {
				if got := f.zone(); got != time.Local { //nolint:gosmopolitan // Go's own zone is the fallback
					t.Errorf("zone %q, want time.Local", got)
				}
			}
			if len(sys.loads) > 1 {
				t.Errorf("loaded %q, at most once", sys.loads)
			}
		})
	}
}

// A zone read back after a fallback is loaded again, and the log says
// once that the zone changed.
func TestZoneLogsAChange(t *testing.T) {
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })

	sys := &fakeSystem{target: "/var/db/timezone/zoneinfo/Asia/Tokyo"}
	f := sys.follower()
	f.zone()
	f.zone()
	if log.Len() != 0 {
		t.Errorf("logged %q with no change", log.String())
	}
	sys.target = "/var/db/timezone/zoneinfo/America/New_York"
	f.zone()
	f.zone()
	if got := strings.Count(log.String(), "the time zone changed"); got != 1 || !strings.Contains(log.String(), "from=Asia/Tokyo to=America/New_York") {
		t.Errorf("logged %q", log.String())
	}

	sys.target = "" // a copied file: Go's own zone, then the link again
	f.zone()
	sys.target = "/var/db/timezone/zoneinfo/America/New_York"
	if got := f.zone().String(); got != "America/New_York" {
		t.Errorf("zone %q after the link came back", got)
	}
}

func TestZoneName(t *testing.T) {
	tests := []struct{ target, want string }{
		{"/var/db/timezone/zoneinfo/Asia/Tokyo", "Asia/Tokyo"},
		{"../usr/share/zoneinfo/Europe/Berlin", "Europe/Berlin"},
		{"/etc/zoneinfo/UTC", "UTC"},
		{"zoneinfo/UTC", "UTC"},
		{"/usr/share/zoneinfo/posix/Asia/Tokyo", "posix/Asia/Tokyo"},
		{"/usr/share/zoneinfo.default/Asia/Tokyo", ""},
	}
	for _, tt := range tests {
		got, ok := zoneName(tt.target)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("zoneName(%q) = %q, %v; want %q", tt.target, got, ok, tt.want)
		}
	}
}

// The machine's own zone loads (a smoke test: it reads /etc/localtime).
func TestSystemZone(t *testing.T) {
	if Zone() == nil {
		t.Fatal("no zone")
	}
}
