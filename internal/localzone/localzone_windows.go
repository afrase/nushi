// Package localzone is the system's time zone as it is now (ADR 0168).
// On Windows it is Go's own, read once per process: a change of zone is
// followed from the daemon's next start.
package localzone

import "time"

// Zone is time.Local: Windows keeps its zone in the registry, which Go
// reads once, and Nushi doesn't read it again.
func Zone() *time.Location {
	return time.Local //nolint:gosmopolitan // the machine's own zone, as the app shows a time
}
