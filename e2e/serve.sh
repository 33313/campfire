#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./build.sh >/dev/null
root=$(mktemp -d)
mkdir -p "$root/campfire"
cat > "$root/campfire/campfire.json" <<JSON
{"addr":"127.0.0.1:${E2E_PORT:?run through playwright}","database":"$root/campfire/campfire.db",
 "snapshots":{"enabled":false},"mcp":{"enabled":false},
 "liveUpdates":{"hiddenTabGrace":"2s"}}
JSON
XDG_DATA_HOME="$root" exec ./campfire
