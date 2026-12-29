#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
npm run build >/dev/null
root=$(mktemp -d "${TMPDIR:-/tmp}/campfire-e2e.XXXXXXXX")
trap 'exit 0' TERM INT
trap 'rm -rf "$root"' EXIT
go build -o "$root/server" .
cat > "$root/campfire.json" <<JSON
{"addr":"127.0.0.1:${E2E_PORT:?run through playwright}","updates":{"check":false},
 "snapshots":{"enabled":false},"mcp":{"enabled":false},
 "liveUpdates":{"hiddenTabGrace":"2s"}}
JSON
"$root/server" -data "$root"
