#!/bin/sh
# Checks that the daemon in a package tools/stamp-mac.sh stamped is the
# release it was stamped as: <dist>/Nushi-X.Y.Z.zip is unpacked, its
# Info.plists read, its nushid asked for its -version, then started on a
# throwaway home and data folder and asked through its API (Ping), as the
# app asks it. This runs the package, so it is for CI, on the runner that
# built it, and never for the job that signs a release.
# Usage: tools/stamp-mac-check.sh X.Y.Z[-suffix] <build number> <commit> <dist folder>
set -eu
fail() { echo "stamp-mac-check: $*" >&2; exit 1; }
[ $# = 4 ] || fail "usage: tools/stamp-mac-check.sh X.Y.Z[-suffix] <build number> <commit> <dist folder>"
version=$1
build=$2
commit=$3
zip=$4/Nushi-$1.zip
[ -f "$zip" ] || fail "no $zip"
# A short path: the daemon's socket is under it, and a socket's path has a
# length limit.
t=$(mktemp -d /tmp/nushi-stamp-XXXXXX)
pid=
stop() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$t"
}
trap stop EXIT
trap 'exit 1' INT TERM
mkdir "$t/app" "$t/home" "$t/data" "$t/data/User"
ditto -x -k "$zip" "$t/app"
app=$t/app/Nushi.app
helper="$app/Contents/Helpers/Nushi Daemon.app"
nushid=$helper/Contents/MacOS/nushid
same() { [ "$2" = "$3" ] || fail "$1 is $2, not $3"; }
key() { plutil -extract "$2" raw -o - "$1"; }
for part in "$app" "$helper"; do
  same "$(basename "$part")'s version" "$(key "$part/Contents/Info.plist" CFBundleShortVersionString)" "$version"
  same "$(basename "$part")'s build number" "$(key "$part/Contents/Info.plist" CFBundleVersion)" "$build"
done

# Nothing of this shell's environment, and not the package's folder. Always
# in a subshell, which nushid replaces, so stopping that stops nushid.
cd /
run() { exec env -i HOME="$t/home" NUSHI_DATA="$t/data" PATH=/usr/bin:/bin:/usr/sbin:/sbin "$nushid" "$@"; }
said=$(run -version)
short=$(printf '%s' "$commit" | cut -c 1-12)
case $said in
"nushid $version ($short go"* | "nushid $version ($short-dirty go"*) ;; # dirty: the job's tests left a file
*) fail "nushid -version says $said, not $version at $short" ;;
esac

echo '{"updates.checkForUpdates": false}' >"$t/data/User/settings.json"
run >"$t/out" 2>&1 &
pid=$!
i=0
until [ -S "$t/data/nushid.sock" ] && [ -s "$t/data/token" ] &&
  printf 'header = "Authorization: Bearer %s"\n' "$(cat "$t/data/token")" |
  curl -sf -m 5 -K - --http2-prior-knowledge --unix-socket "$t/data/nushid.sock" -H 'Content-Type: application/json' \
    -d '{}' -o "$t/ping.json" http://nushi/nushi.v1.NushiService/Ping; do
  kill -0 "$pid" 2>/dev/null || { cat "$t/out" >&2; fail "nushid quit"; }
  i=$((i + 1))
  [ "$i" -lt 120 ] || { cat "$t/out" "$t/data/nushid.log" >&2; fail "nushid didn't answer in a minute"; }
  sleep 0.5
done
same "Ping's version" "$(key "$t/ping.json" version)" "$version"
# What the app compares with the daemon it bundles, to offer a restart.
same "Ping's build" "$(key "$t/ping.json" build)" "$(stat -f '%z-%m' "$nushid")000"
grep -qF "version=\"$version ($short" "$t/data/nushid.log" ||
  fail "nushid.log doesn't name $version at $short"
echo "stamp-mac-check: $said, build $build, answers as $version"
