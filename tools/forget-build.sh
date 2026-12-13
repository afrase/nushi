#!/bin/sh
# Takes the Release app flutter build macos left in app/build out of Launch
# Services. It has the installed app's bundle id (com.nushihq.Nushi), and
# Homebrew reopens Nushi after an upgrade with `open -b`: with a build
# registered, that can open the build instead, or fail on one since deleted
# or half built. Debug and Profile builds have their own id (AppInfo.xcconfig)
# and need none of this. Never fails: a build that was not registered is fine.
[ "$(uname)" = Darwin ] || exit 0
lsregister=/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister
[ -x "$lsregister" ] || exit 0
root=$(cd "$(dirname "$0")/.." && pwd)
"$lsregister" -u "$root/app/build/macos/Build/Products/Release/Nushi.app" >/dev/null 2>&1
exit 0
