package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afrase/nushi/internal/testcheck"
)

const (
	ciZip     = "Nushi-" + ciRelease + ".zip"
	helperIn  = "Contents/Helpers/Nushi Daemon.app/Contents/"
	ciCommit  = "0123456789abcdef0123456789abcdef01234567"
	builtAsCI = "-X github.com/afrase/nushi/internal/api.Release=" + ciRelease + " vcs.revision=" + ciCommit
)

// ciBuilt is when CI's package was built.
var ciBuilt = time.Date(2026, time.January, 2, 3, 4, 6, 0, time.UTC)

// command runs a program the test needs and returns what it printed.
func command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// compile builds a program or library at path that does nothing and holds
// built, in place of the build information Go puts in nushid.
func compile(t *testing.T, path, built string, flags ...string) {
	t.Helper()
	testcheck.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o700))
	src := filepath.Join(t.TempDir(), "stub.c")
	testcheck.Write(t, src, `__attribute__((used)) static const char built[] = "`+built+`"; int main(void) { return 0; }`)
	command(t, "cc", append(flags, "-o", path, src)...)
}

// ciPackage lays out a stand-in for CI's package of the Mac app as
// tools/release.sh does, its app of version and its nushid holding built,
// and returns the dist folder with its zip and .sha256.
func ciPackage(t *testing.T, version, built string) string {
	t.Helper()
	app := filepath.Join(t.TempDir(), "Nushi.app")
	at := func(path string) string { return filepath.Join(app, path) }
	put := func(path, text string) { testcheck.Write(t, at(path), text) }
	take := func(from, path string, mode fs.FileMode) {
		b, err := os.ReadFile("../../app/macos/Daemon/" + from)
		testcheck.NoErr(t, err)
		put(path, string(b))
		testcheck.NoErr(t, os.Chmod(at(path), mode))
	}
	put("Contents/Info.plist", `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>Nushi</string><key>CFBundleIdentifier</key><string>com.nushihq.Nushi</string>
<key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>`+version+`</string>
<key>CFBundleVersion</key><string>1</string></dict></plist>`)
	put("Contents/Resources/PageFind.js", "")
	take("start-daemon", "Contents/Resources/start-daemon", 0o700)
	take("com.nushihq.Nushi.daemon.plist", "Contents/Library/LaunchAgents/com.nushihq.Nushi.daemon.plist", 0o600)
	take("Info.plist", helperIn+"Info.plist", 0o600)
	command(t, "plutil", "-replace", "CFBundleShortVersionString", "-string", version, at(helperIn+"Info.plist"))
	put(helperIn+"Resources/AppIcon.icns", "")
	compile(t, at("Contents/MacOS/Nushi"), "")
	compile(t, at(helperIn+"MacOS/nushid"), built)
	for _, name := range []string{"App", "FlutterMacOS"} {
		in := "Contents/Frameworks/" + name + ".framework/"
		compile(t, at(in+"Versions/A/"+name), "", "-dynamiclib")
		put(in+"Versions/A/Resources/Info.plist", `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>`+name+`</string><key>CFBundleIdentifier</key><string>com.example.`+name+`</string></dict></plist>`)
		for link, to := range map[string]string{"Versions/Current": "A", name: "Versions/Current/" + name, "Resources": "Versions/Current/Resources"} {
			testcheck.NoErr(t, os.Symlink(to, at(in+link)))
		}
	}
	for _, name := range []string{"mermaid.html", "mermaid.min.js"} {
		put("Contents/Frameworks/App.framework/Versions/A/Resources/flutter_assets/assets/mermaid/"+name, "")
	}
	command(t, "../../tools/sign-app.sh", app, "-")
	testcheck.NoErr(t, os.Chtimes(at(helperIn+"MacOS/nushid"), ciBuilt, ciBuilt))
	dist := t.TempDir()
	command(t, "ditto", "-c", "-k", "--keepParent", app, filepath.Join(dist, ciZip))
	writeSum(t, dist)
	return dist
}

// writeSum writes the .sha256 of CI's zip in dist.
func writeSum(t *testing.T, dist string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dist, ciZip))
	testcheck.NoErr(t, err)
	hash := sha256.Sum256(b)
	testcheck.Write(t, filepath.Join(dist, ciZip+".sha256"), hex.EncodeToString(hash[:])+"  "+ciZip+"\n")
}

// filesIn are a folder's files and what they hold.
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	testcheck.NoErr(t, err)
	in := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		testcheck.NoErr(t, err)
		in[e.Name()] = string(b)
	}
	return in
}

// CI's package becomes a release's: the app and the helper are of its
// version and build number, signed again, and the daemon takes its version
// from the helper. The app restarts a daemon whose size or modification time
// isn't its own nushid's (api.Build), so that time must be new too.
func TestStampMac(t *testing.T) {
	made := ciPackage(t, ciRelease, builtAsCI)
	for _, version := range []string{"1.4.0", "1.4.0-beta.2"} {
		dist, unpacked := filepath.Join(t.TempDir(), "dist"), t.TempDir()
		testcheck.NoErr(t, os.CopyFS(dist, os.DirFS(made)))
		command(t, "../../tools/stamp-mac.sh", version, "3127", ciCommit, dist)
		zipped := "Nushi-" + version + ".zip"
		if got := filesIn(t, dist); len(got) != 2 || got[zipped] == "" {
			t.Errorf("%s: dist holds %d files, or no %s", version, len(got), zipped)
		}
		command(t, "sh", "-c", `cd "$1" && shasum -c "$2"`, "sh", dist, zipped+".sha256")
		command(t, "ditto", "-x", "-k", filepath.Join(dist, zipped), unpacked)
		app := filepath.Join(unpacked, "Nushi.app")
		command(t, "../../tools/check-bundle.sh", "--mac", app)
		for _, plist := range []string{"Contents/Info.plist", helperIn + "Info.plist"} {
			for key, want := range map[string]string{"CFBundleShortVersionString": version, "CFBundleVersion": "3127"} {
				if got := strings.TrimSpace(command(t, "plutil", "-extract", key, "raw", "-o", "-", filepath.Join(app, plist))); got != want {
					t.Errorf("%s: %s in %s is %q, want %q", version, key, plist, got, want)
				}
			}
		}
		nushid := filepath.Join(app, helperIn+"MacOS/nushid")
		if got := stampedRelease(nushid); got != version {
			t.Errorf("the daemon is %q, want %q", got, version)
		}
		if at, err := os.Stat(nushid); err != nil || !at.ModTime().After(ciBuilt) {
			t.Errorf("%s: nushid is as old as CI's (%v)", version, err)
		}
	}
}

// entry is a file or link to put in a zip.
type entry struct {
	name, text string
	mode       fs.FileMode
}

// rezip writes CI's zip in dist again without the entry named without, and
// with extra at its end.
func rezip(t *testing.T, dist, without string, extra ...entry) {
	t.Helper()
	r, err := zip.OpenReader(filepath.Join(dist, ciZip))
	testcheck.NoErr(t, err)
	defer func() { _ = r.Close() }()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range r.File {
		if f.Name != without {
			testcheck.NoErr(t, w.Copy(f))
		}
	}
	for _, e := range extra {
		h := &zip.FileHeader{Name: e.name}
		h.SetMode(e.mode)
		f, err := w.CreateHeader(h)
		testcheck.NoErr(t, err)
		_, err = io.WriteString(f, e.text)
		testcheck.NoErr(t, err)
	}
	testcheck.NoErr(t, w.Close())
	testcheck.NoErr(t, os.WriteFile(filepath.Join(dist, ciZip), out.Bytes(), 0o600))
	writeSum(t, dist)
}

// What isn't CI's package as release.sh leaves it, built from the release's
// commit, or a release's version and build number, is refused for the reason
// given and left as it was. Nothing in it is run, or written outside.
func TestStampMacRefuses(t *testing.T) {
	made := ciPackage(t, ciRelease, builtAsCI)
	outside := filepath.Join(t.TempDir(), "outside")
	runs := "#!/bin/sh\necho ran >'" + outside + "'\n"
	const (
		plist   = "Nushi.app/Contents/Info.plist"
		current = "Nushi.app/Contents/Frameworks/App.framework/Versions/Current"
		js      = "Nushi.app/Contents/Resources/PageFind.js"
	)
	with := func(without string, extra ...entry) func(string) {
		return func(dist string) { rezip(t, dist, without, extra...) }
	}
	other := func(version, built string) func(string) {
		return func(dist string) {
			testcheck.NoErr(t, os.RemoveAll(dist))
			testcheck.NoErr(t, os.CopyFS(dist, os.DirFS(ciPackage(t, version, built))))
		}
	}
	for _, tc := range []struct {
		name, why string
		args      []string // nil: a release's
		change    func(dist string)
	}{
		{name: "a path for a version", why: "isn't a version", args: []string{"../1.4.0", "3127", ciCommit}},
		{name: "a second line", why: "isn't a version", args: []string{"1.4.0\nx", "3127", ciCommit}},
		{name: "CI's version", why: "CI's own version", args: []string{ciRelease, "3127", ciCommit}},
		{name: "no build number", why: "isn't a build number", args: []string{"1.4.0", "", ciCommit}},
		{name: "a short commit", why: "full SHA-1", args: []string{"1.4.0", "3127", ciCommit[:12]}},
		{name: "another commit", why: "wasn't built from", args: []string{"1.4.0", "3127", strings.Repeat("a", 40)}},
		{name: "another file in dist", why: "something other than", change: func(dist string) {
			testcheck.Write(t, filepath.Join(dist, "Nushi-1.4.0.zip"), "")
		}},
		{name: "another zip's sum", why: "isn't the one", change: func(dist string) {
			testcheck.Write(t, filepath.Join(dist, ciZip+".sha256"), strings.Repeat("0", 64)+"  "+ciZip+"\n")
		}},
		{name: "not a zip", why: "can't be unpacked", change: func(dist string) {
			testcheck.Write(t, filepath.Join(dist, ciZip), "not a zip")
			writeSum(t, dist)
		}},
		{name: "a file outside", why: "more than Nushi.app", change: with("", entry{"../outside", "", 0o600})},
		{name: "an absolute path", why: "more than Nushi.app", change: with("", entry{outside, "", 0o600})},
		{name: "a file through a link leading out", why: "can't be unpacked", change: with(current,
			entry{current, filepath.Dir(outside), fs.ModeSymlink | 0o700}, entry{current + "/outside", "x", 0o600})},
		{name: "a framework's link leading out", why: "links lead elsewhere", change: with(current, entry{current, outside, fs.ModeSymlink | 0o700})},
		{name: "another link", why: "more links", change: with("", entry{"Nushi.app/Contents/Resources/link", outside, fs.ModeSymlink | 0o700})},
		{name: "another program", why: "isn't signed", change: with("", entry{"Nushi.app/Contents/MacOS/other", "", 0o700})},
		{name: "a changed file", why: "isn't signed", change: with(js, entry{js, "changed", 0o600})},
		// check-bundle.sh runs the nushid of a package shaped as these are.
		{name: "Windows's and Linux's files", why: "isn't a Mac app", change: with(plist,
			entry{"Nushi.app/nushi.exe", "", 0o700}, entry{"Nushi.app/nushid.exe", runs, 0o700},
			entry{"Nushi.app/nushi", "", 0o700}, entry{"Nushi.app/lib/nushid", runs, 0o700},
			entry{"Nushi.app/data/flutter_assets/version.json", `{"version":"1.4.0"}`, 0o600})},
		{name: "a release's package", why: "isn't CI's", change: other("1.3.0", builtAsCI)},
		{name: "a nushid with a version of its own", why: "wasn't built as", change: other(ciRelease, strings.Replace(builtAsCI, ciRelease, "1.3.0", 1))},
	} {
		dist := filepath.Join(t.TempDir(), "dist")
		testcheck.NoErr(t, os.CopyFS(dist, os.DirFS(made)))
		if tc.change != nil {
			tc.change(dist)
		}
		args := tc.args
		if args == nil {
			args = []string{"1.4.0", "3127", ciCommit}
		}
		before := filesIn(t, dist)
		out, err := exec.CommandContext(t.Context(), "../../tools/stamp-mac.sh", append(args, dist)...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), tc.why) {
			t.Errorf("%s: %v, want it refused with %q:\n%s", tc.name, err, tc.why, out)
		}
		if !maps.Equal(filesIn(t, dist), before) {
			t.Errorf("%s: the dist folder changed", tc.name)
		}
		if os.Remove(outside) == nil {
			t.Errorf("%s: something ran, or was written outside", tc.name)
		}
	}
}
