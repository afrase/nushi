package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// A daemon CI packaged is the release its helper app was stamped as, also
// when started through a link. Anything else near it says nothing.
func TestStampedRelease(t *testing.T) {
	const id = "com.nushihq.Nushi.daemon"
	for _, tc := range []struct{ name, id, version, want string }{
		{"a release", id, "1.4.0", "1.4.0"},
		{"a beta", id, "1.4.0-beta.2", "1.4.0-beta.2"},
		{"not a version", id, "latest", ""},
		{"another app", "com.example.app", "1.4.0", ""},
		{"no Info.plist", "", "", ""},
	} {
		exe, _ := packagedDaemon(t, t.TempDir())
		if tc.id != "" {
			testcheck.Write(t, filepath.Join(filepath.Dir(exe), "..", "Info.plist"), `<plist version="1.0"><dict>
	<key>CFBundleIdentifier</key>
	<string>`+tc.id+`</string>
	<key>CFBundleShortVersionString</key>
	<string>`+tc.version+`</string>
</dict></plist>`)
		}
		link := filepath.Join(t.TempDir(), "nushid")
		testcheck.NoErr(t, os.Symlink(exe, link))
		for _, from := range []string{exe, link} {
			if got := stampedRelease(from); got != tc.want {
				t.Errorf("%s, from %s: %q, want %q", tc.name, from, got, tc.want)
			}
		}
	}
}
