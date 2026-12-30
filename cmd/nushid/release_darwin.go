package main

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"

	"github.com/afrase/nushi/internal/api"
)

// ciRelease is the version CI packages the Mac app as (tools/release.sh
// 0.0.0-ci app). A release of the same commit can take that package, and
// tools/stamp-mac.sh then writes its version into the helper app's
// Info.plist, which the signature seals. Only a daemon compiled as
// ciRelease looks there: every other build's version is its own.
const ciRelease = "0.0.0-ci"

var stampedVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

// takeStampedRelease makes the version stamped into the app this daemon
// runs from its own, when it is CI's package. It reads it once, as the
// process starts: an update may replace the app later.
func takeStampedRelease() {
	if api.Release != ciRelease {
		return
	}
	if exe, err := os.Executable(); err == nil {
		api.Release = cmp.Or(stampedRelease(exe), api.Release)
	}
}

// stampedRelease is the version in the Info.plist of the helper app whose
// nushid is exe; "" for a nushid outside the helper, or no version there.
func stampedRelease(exe string) string {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	plist, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "..", "Info.plist"))
	if err != nil || plistString(plist, "CFBundleIdentifier") != "com.nushihq.Nushi.daemon" {
		return ""
	}
	if v := plistString(plist, "CFBundleShortVersionString"); stampedVersion.MatchString(v) {
		return v
	}
	return ""
}

// plistString is the string under key in an XML plist, as the app reads
// its own (app_install_macos.dart); "" when there is none.
func plistString(plist []byte, key string) string {
	m := regexp.MustCompile(`<key>` + regexp.QuoteMeta(key) + `</key>\s*<string>([^<]*)</string>`).FindSubmatch(plist)
	if m == nil {
		return ""
	}
	return string(m[1])
}
