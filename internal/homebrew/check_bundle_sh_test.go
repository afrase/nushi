package homebrew

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// intelCodesign is codesign on an Intel Mac, for an app whose slices are
// the files arm64 and x86_64 beside it, each holding the certificate that
// signed it: it verifies everything, and shows the x86_64 slice unless -a
// names another.
const intelCodesign = `#!/bin/sh
dir=$(dirname "$0")
arch=x86_64 certs= dr=
while [ $# -gt 0 ]; do
  case $1 in
  --verify) exit 0 ;;
  -a) arch=$2; shift ;;
  -r-) dr=yes ;;
  --extract-certificates=*) certs=${1#*=} ;;
  esac
  part=$1
  shift
done
[ -f "$dir/$arch" ] || { echo "$part: object file format unrecognized, invalid, or unsuitable" >&2; exit 1; }
[ -z "$certs" ] || cp "$dir/$arch" "${certs}0"
if [ -n "$dr" ]; then
  id=$(sed -n 's/^CFBundleIdentifier=//p' "$part/Contents/Info.plist")
  echo "designated => identifier \"$id\" and certificate leaf = H\"$(shasum -a 1 "$dir/$arch" | cut -d ' ' -f 1)\""
fi
`

// linePlutil is plutil -extract <key> raw -o - <file> for a plist of
// key=value lines.
const linePlutil = `#!/bin/sh
sed -n "s|^$2=||p" "$6"
`

// fileLipo is lipo -archs <file> for a file that names its architectures.
const fileLipo = "#!/bin/sh\ncat \"$2\"\n"

// The release signs on an Intel Mac, where codesign shows a universal app's
// x86_64 code. What users run is the arm64 code, so check-bundle.sh takes
// the certificate and the designated requirement from there.
// The daemon has to be arm64 alone, whichever kind of Mac built it.
func TestCheckBundleReadsTheArm64Signature(t *testing.T) {
	if _, err := exec.LookPath("shasum"); err != nil {
		testcheck.Lacks(t, "shasum, which check-bundle.sh hashes certificates with")
	}
	const ours, other = "Nushi's certificate", "another certificate"
	for _, tc := range []struct {
		name          string
		arm64, x86_64 string
		nushid        string
		wantErr       string
	}{
		{"both slices ours", ours, ours, "arm64", ""},
		{"arm64 alone", ours, "", "arm64", ""},
		{"only the Intel slice ours", other, ours, "arm64", "is signed with the certificate whose SHA-256 is " + sum256(other)},
		{"no arm64 code", "", ours, "arm64", "has no signed arm64 code"},
		{"an Intel daemon", ours, ours, "x86_64", "nushid is built for x86_64, not arm64"},
		{"a universal daemon", ours, ours, "x86_64 arm64", "nushid is built for x86_64 arm64, not arm64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			testcheck.NoErr(t, os.Mkdir(bin, 0o700))
			testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "codesign"), []byte(intelCodesign), 0o700))
			testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "plutil"), []byte(linePlutil), 0o700))
			testcheck.NoErr(t, os.WriteFile(filepath.Join(bin, "lipo"), []byte(fileLipo), 0o700))
			for arch, cert := range map[string]string{"arm64": tc.arm64, "x86_64": tc.x86_64} {
				if cert != "" {
					testcheck.Write(t, filepath.Join(bin, arch), cert)
				}
			}
			cmd := exec.Command("sh", "../../tools/check-bundle.sh", macBundle(t, dir, tc.nushid))
			cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "TMPDIR=" + dir, "NUSHI_SIGN_SHA256=" + sum256(ours)}
			out, err := cmd.CombinedOutput()
			if tc.wantErr == "" && err != nil {
				t.Errorf("failed: %v\n%s", err, out)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(string(out), tc.wantErr)) {
				t.Errorf("err %v, want it to fail saying %q:\n%s", err, tc.wantErr, out)
			}
		})
	}
}

// make package builds the daemon, and it alone, for arm64 with cgo: Go
// would build it for an Intel Mac there, and the tools make runs on that
// Mac have to be its own.
func TestPackageBuildsTheDaemonForArm64(t *testing.T) {
	data, err := os.ReadFile("../../Makefile")
	testcheck.NoErr(t, err)
	_, recipe, ok := strings.Cut(string(data), "\npackage: mermaid\n")
	recipe, _, _ = strings.Cut(recipe, "\n\n")
	built := false
	for line := range strings.Lines(recipe) {
		daemon := strings.Contains(line, "go build ") && strings.HasSuffix(line, " ./cmd/nushid\n")
		built = built || daemon
		if strings.Contains(line, "\tCGO_ENABLED=1 GOARCH=arm64 ") != daemon {
			t.Errorf("for arm64 or not: %s", line)
		}
	}
	if !ok || !built || strings.Contains(string(data), "export GOARCH") {
		t.Error("make package doesn't build the daemon for arm64 alone")
	}
}

// The Linux and Windows checks run the package's nushid, which the signing
// Mac must never do: with --mac, a package of their shape is refused unrun.
func TestCheckBundleMacRunsNothing(t *testing.T) {
	for _, nushid := range []string{"nushid.exe", "lib/nushid"} {
		dir := t.TempDir()
		ran := filepath.Join(dir, "ran")
		app := filepath.Join(dir, "Nushi.app")
		for path, text := range map[string]string{
			"data/flutter_assets/version.json": `{"version":"1.4.0"}`,
			"nushi" + filepath.Ext(nushid):     "",
			nushid:                             "#!/bin/sh\necho ran >'" + ran + "'\n",
		} {
			path = filepath.Join(app, path)
			testcheck.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o700))
			testcheck.NoErr(t, os.WriteFile(path, []byte(text), 0o700))
		}
		out, err := exec.Command("sh", "../../tools/check-bundle.sh", "--mac", app).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "isn't a Mac app") {
			t.Errorf("%s: %v, want it refused:\n%s", nushid, err, out)
		}
		if _, err := os.Lstat(ran); err == nil {
			t.Errorf("%s was run", nushid)
		}
	}
}

// The fakes hash as check-bundle.sh does.
func sum256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// macBundle is a Nushi.app laid out as check-bundle.sh wants, of empty
// files, its plists linePlutil's and its nushid fileLipo's.
func macBundle(t *testing.T, dir, nushid string) string {
	t.Helper()
	app := filepath.Join(dir, "Nushi.app")
	const helper = "Contents/Helpers/Nushi Daemon.app/Contents/"
	const mermaid = "Contents/Frameworks/App.framework/Resources/flutter_assets/assets/mermaid/"
	for path, text := range map[string]string{
		"Contents/Info.plist":             "CFBundleIdentifier=com.nushihq.Nushi\n",
		helper + "Info.plist":             "CFBundleIdentifier=com.nushihq.Nushi.daemon\nCFBundleExecutable=nushid\nLSBackgroundOnly=true\n",
		helper + "MacOS/nushid":           nushid,
		helper + "Resources/AppIcon.icns": "",
		"Contents/Library/LaunchAgents/com.nushihq.Nushi.daemon.plist": "BundleProgram=Contents/Resources/start-daemon\n",
		"Contents/Resources/start-daemon":                              "",
		"Contents/Resources/PageFind.js":                               "",
		mermaid + "mermaid.html":                                       "",
		mermaid + "mermaid.min.js":                                     "",
	} {
		path = filepath.Join(app, path)
		testcheck.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o700))
		testcheck.NoErr(t, os.WriteFile(path, []byte(text), 0o700))
	}
	return app
}
