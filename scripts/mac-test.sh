#!/bin/bash
# Tries the built app on a Mac that may be thrown away, such as a build machine:
# it installs into the user's real folders.
set -euo pipefail
cd "$(dirname "$0")/.."
name="DreamBuiltSim.com Installer"; base="$HOME/Library/Application Support/MyCrew/installer/apps"
[ -n "${CI:-}" ] || { echo "only for a build machine"; exit 1; }
fail() { echo "FAILED: $1"; state | head -c 3000; exit 1; }
# The state is read whole before it is searched: grep -q ends early, which fails curl.
state() { api GET api/state || true; }
has() { [[ "$(state)" == *"$1"* ]]; }
url() { sed -n 2p "$base/running" 2>/dev/null || true; }
key() { local page; page="$(curl -s "$1")"; echo "$page" | sed -n 's/.*installer-key" content="\([^"]*\)".*/\1/p'; }
api() { curl -s -H "X-Installer-Key: $K" -X "$1" "$U$2"; }
await() { for _ in $(seq 60); do if eval "$2"; then echo "ok: $1"; return; fi; sleep 0.5; done; fail "$1"; }
mkdir -p dist/try && ditto -x -k dist/mycrew-installer-macos.zip dist/try
open --env INSTALLER_GITHUB_TOKEN="${INSTALLER_GITHUB_TOKEN:-}" "dist/try/$name.app"
await "opens as an app" '[ -n "$(url)" ] && curl -sf "$(url)" >/dev/null'
U="$(url)"; K="$(key "$U")"
await "finds the Mac build" 'has "\"latest\":\"v"'
has '"platform":"darwin"' || fail "platform"
api POST api/items/simconnect-mcp/install
await "installs a tool" '[ -f "$base/simconnect-mcp/installed.json" ]'
echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}' > dist/try/in.json
( cat dist/try/in.json; sleep 3 ) | MCP_MODE=docs "$base/simconnect-mcp/simconnect-mcp" 2>/dev/null | head -c 2000 > dist/try/out.json || true
grep -q serverInfo dist/try/out.json && echo "ok: the tool answers" || fail "the tool does not answer"
api POST api/self/install
[ -x "$HOME/Applications/$name.app/Contents/MacOS/mycrew-installer" ] && codesign --verify --strict "$HOME/Applications/$name.app" && echo "ok: in Applications, signature whole" || fail "not in Applications"
open "$HOME/Applications/$name.app"; sleep 2
[ "$(url)" = "$U" ] && [ "$(pgrep -f 'MacOS/mycrew-installer' | wc -l)" -eq 1 ] && echo "ok: a second start shows the first" || fail "two installers"
api POST api/quit
await "quits" '! curl -sf "$U" >/dev/null'
open "$HOME/Applications/$name.app"
await "starts from Applications" '[ "$(url)" != "$U" ] && curl -sf "$(url)" >/dev/null'
U="$(url)"; K="$(key "$U")"; has '"state":"here"' && echo "ok: knows it is installed" || fail "state"
api POST api/items/simconnect-mcp/remove; [ ! -e "$base/simconnect-mcp" ] && echo "ok: removes a tool" || fail "remove"
api POST api/quit
