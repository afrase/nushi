#!/bin/sh
# Turns CI's package of the Mac app into a release's, building nothing:
# <dist>/Nushi-0.0.0-ci.zip (tools/release.sh 0.0.0-ci app) becomes
# <dist>/Nushi-X.Y.Z.zip with a new .sha256, signed ad hoc, for
# tools/sign-release.sh to sign. The version and build number go into the
# app's and the daemon helper's Info.plist: nushid, compiled as 0.0.0-ci,
# reads its version from there (cmd/nushid/release_darwin.go). The commit it
# was built from is Go's own record in nushid, and must be the one given. The
# release's sign job runs this before it has the key, on a zip another job
# made, so nothing in the zip is run: only codesign, ditto, find, grep, plutil
# and shasum are. When it fails, the package is left as it was. Whoever picked
# the zip checks where it came from, and counts the build number with the full
# history.
# Usage: tools/stamp-mac.sh X.Y.Z[-suffix] <build number> <commit> <dist folder>
set -eu
export LC_ALL=C
fail() { echo "stamp-mac: $*" >&2; exit 1; }
[ $# = 4 ] || fail "usage: tools/stamp-mac.sh X.Y.Z[-suffix] <build number> <commit> <dist folder>"
version=$1
build=$2
commit=$3
dist=${4%/}
here=$(cd "$(dirname "$0")" && pwd)
ci=0.0.0-ci
# is says whether all of $1, line ends too, is what the pattern $2 matches.
is() { [ "$(printf '%s' "$1" | wc -l)" -eq 0 ] && printf '%s\n' "$1" | grep -Eqx "$2"; }
is "$version" '[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?' || fail "$version isn't a version"
[ "$version" != "$ci" ] || fail "$ci is CI's own version, not a release's"
is "$build" '[1-9][0-9]{0,8}' || fail "$build isn't a build number"
is "$commit" '[0-9a-f]{40}' || fail "$commit isn't a commit's full SHA-1"

old=Nushi-$ci.zip
new=Nushi-$version.zip
[ -d "$dist" ] && [ ! -L "$dist" ] || fail "$dist isn't a folder"
[ "$(ls -A "$dist")" = "$old
$old.sha256" ] || fail "$dist holds something other than $old and $old.sha256"
for f in "$old" "$old.sha256"; do
  [ -f "$dist/$f" ] && [ ! -L "$dist/$f" ] || fail "$dist/$f isn't a file"
done
[ "$(cat "$dist/$old.sha256")" = "$(cd "$dist" && shasum -a 256 "$old")" ] || fail "$old isn't the one $old.sha256 names"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/in" "$tmp/out"

# What came out is checked, not the zip's own list, which ditto doesn't go by.
# (The paths and links leading out that the tests try, ditto keeps in the
# folder or fails on.)
ditto -x -k "$dist/$old" "$tmp/in" || fail "$old can't be unpacked"
app=$tmp/in/Nushi.app
helper="$app/Contents/Helpers/Nushi Daemon.app"
[ "$(ls -A "$tmp/in")" = Nushi.app ] || fail "$old holds more than Nushi.app"
# Its only links are the frameworks', leading where a framework's do: what
# is written below stays in the app.
for name in App FlutterMacOS; do
  framework=$app/Contents/Frameworks/$name.framework
  [ "$(readlink "$framework/Versions/Current")" = A ] &&
    [ "$(readlink "$framework/$name")" = "Versions/Current/$name" ] &&
    [ "$(readlink "$framework/Resources")" = Versions/Current/Resources ] || fail "$name.framework's links lead elsewhere"
done
[ "$(find "$app" -type l | wc -l)" -eq 6 ] || fail "$old holds more links than its frameworks'"
"$here/check-bundle.sh" --mac "$app"

key() { plutil -extract "$2" raw -o - "$1/Contents/Info.plist"; }
for part in "$app" "$helper"; do
  [ "$(key "$part" CFBundleShortVersionString)" = "$ci" ] || fail "$(basename "$part") isn't CI's $ci"
done
# nushid has to be the one that reads its version from the helper, built from
# the release's commit.
nushid=$helper/Contents/MacOS/nushid
grep -aEq 'internal/api\.Release=0\.0\.0-ci([^0-9A-Za-z.-]|$)' "$nushid" || fail "nushid wasn't built as $ci"
grep -aFq "vcs.revision=$commit" "$nushid" || fail "nushid wasn't built from $commit"

for part in "$app" "$helper"; do
  plutil -replace CFBundleShortVersionString -string "$version" "$part/Contents/Info.plist"
  plutil -replace CFBundleVersion -string "$build" "$part/Contents/Info.plist"
done
"$here/sign-app.sh" "$app" -

ditto -c -k --keepParent "$app" "$tmp/out/$new"
(cd "$tmp/out" && shasum -a 256 "$new" >"$new.sha256")
mv "$tmp/out/$new" "$tmp/out/$new.sha256" "$dist/"
rm "$dist/$old" "$dist/$old.sha256"
echo "stamp-mac: $dist/$new is $version ($build), built from $commit, signed ad hoc"
