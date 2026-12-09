#!/usr/bin/env bash
# Exercises scripts/install-mcp.sh end to end without the network: archives
# built here stand in for a release, a small HTTP server stands in for Conway,
# and a recording script stands in for Claude Code.
#
#   tests/install-mcp-test.sh
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
server_pid=""
cleanup() { [ -z "$server_pid" ] || kill "$server_pid" 2>/dev/null; rm -rf "$work"; }
trap cleanup EXIT

failures=0
ok() { printf '  ok: %s\n' "$1"; }
bad() { printf '  FAIL: %s\n' "$1"; failures=$((failures + 1)); }
expect() { if eval "$2"; then ok "$1"; else bad "$1"; fi; } # expect <name> <condition>

token="cwy_install-test-token-never-shown"
tag="v9.9.9"

# A release: <releases>/<tag>/<archives and SHA256SUMS>.
"$root/scripts/build-mcp-release.sh" "$tag" "$work/releases/$tag" >/dev/null || { echo "could not build the stand-in release"; exit 1; }
releases="file://$work/releases"

# Conway: /api/me answers the right token and refuses any other.
cat >"$work/conway.py" <<'PY'
import http.server, json, sys
TOKEN = sys.argv[2]
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.headers.get("Authorization") == "Bearer " + TOKEN and self.path == "/api/me":
            body, code = json.dumps({"username": "dana", "roles": ["manager"]}).encode(), 200
        else:
            body, code = b"access token not recognised", 401
        self.send_response(code); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
    def log_message(self, *a): pass
srv = http.server.HTTPServer(("127.0.0.1", 0), H)
open(sys.argv[1], "w").write(str(srv.server_address[1]))
srv.serve_forever()
PY
python3 "$work/conway.py" "$work/port" "$token" &
server_pid=$!
for _ in $(seq 1 50); do [ -s "$work/port" ] && break; sleep 0.1; done
url="http://127.0.0.1:$(cat "$work/port")"

# Claude Code: records its arguments and what it is sent on standard input,
# and like the real one refuses to add a name it already has.
mkdir -p "$work/bin"
cat >"$work/bin/claude" <<SH
#!/usr/bin/env bash
printf '%s\n' "\$*" >>"$work/claude.log"
case "\$2" in
  add-json)
    if [ -e "$work/registered" ]; then echo "MCP server conway already exists in user config"; exit 1; fi
    cat >"$work/claude.stdin"; touch "$work/registered" ;;
  remove) rm -f "$work/registered" ;;
esac
SH
chmod +x "$work/bin/claude"

rc=0
run() { # run <log> <env assignments and arguments...>; leaves the exit status in rc
  local log="$1"; shift
  env -i PATH="$PATH" HOME="$work/home" CONWAY_MCP_RELEASES="$releases" CONWAY_MCP_CLAUDE=no-such-claude-command "$@" >"$log" 2>&1
  rc=$?
}
with_claude="CONWAY_MCP_CLAUDE=$work/bin/claude"
installer="$root/scripts/install-mcp.sh"
me_os="$(uname -s | tr '[:upper:]' '[:lower:]')"

echo "installs the build for this machine and registers it"
: >"$work/claude.log"
run "$work/1.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag"
expect "exits 0" "[ $rc -eq 0 ]"
expect "the program is installed and runs" "[ \"\$('$work/home/.local/bin/conway-mcp' --version)\" = 'conway-mcp 9.9.9' ]"
expect "the check named the token's owner" "grep -q 'as dana' '$work/1.log'"
expect "Claude Code was asked to add it, reading the definition from standard input" "grep -qx 'mcp add-json --scope user conway -' '$work/claude.log'"
expect "the definition is JSON with the program and both settings" "python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); sys.exit(0 if d[\"command\"]==sys.argv[2] and d[\"env\"]=={\"CONWAY_URL\":sys.argv[3],\"CONWAY_TOKEN\":sys.argv[4]} and d[\"type\"]==\"stdio\" else 1)' '$work/claude.stdin' '$work/home/.local/bin/conway-mcp' '$url' '$token'"
expect "the token is in no argument given to Claude Code" "! grep -q '$token' '$work/claude.log'"
expect "nothing is removed when the name is free" "! grep -q 'mcp remove' '$work/claude.log'"
expect "the token is not printed" "! grep -q '$token' '$work/1.log'"
expect "it says to start a new session" "grep -q 'new Claude Code session' '$work/1.log'"

echo "replaces an earlier registration of the same name"
: >"$work/claude.log"
run "$work/1b.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag"
expect "exits 0" "[ $rc -eq 0 ]"
expect "it adds, is told the name is taken, removes, and adds again" "[ \"\$(tr '\n' ';' <'$work/claude.log')\" = 'mcp add-json --scope user conway -;mcp remove --scope user conway;mcp add-json --scope user conway -;' ]"
rm -f "$work/registered"

echo "leaves an earlier registration alone when Claude Code fails for another reason"
cat >"$work/bin/claude-broken" <<SH
#!/usr/bin/env bash
printf '%s\n' "\$*" >>"$work/claude.log"
[ "\$2" = add-json ] && { cat >/dev/null; echo "could not write the configuration"; exit 1; }
exit 0
SH
chmod +x "$work/bin/claude-broken"
: >"$work/claude.log"
run "$work/1c.log" CONWAY_MCP_CLAUDE="$work/bin/claude-broken" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag"
expect "exits non-zero" "[ $rc -ne 0 ]"
expect "passes on the reason and says the earlier one is unchanged" "grep -q 'could not write the configuration' '$work/1c.log' && grep -q 'is unchanged' '$work/1c.log'"
expect "nothing was removed" "! grep -q 'mcp remove' '$work/claude.log'"
expect "says the program itself is installed" "grep -q 'conway-mcp itself is installed at' '$work/1c.log'"

echo "says to use an ordinary terminal when run from inside Claude Code"
cat >"$work/bin/claude-inside" <<SH
#!/usr/bin/env bash
[ "\$2" = add-json ] && { cat >/dev/null; echo "Reading the JSON from stdin is refused inside a Claude Code session, because its permission prompt would not show the server."; exit 1; }
exit 0
SH
chmod +x "$work/bin/claude-inside"
run "$work/1d.log" CONWAY_MCP_CLAUDE="$work/bin/claude-inside" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag"
expect "exits non-zero and names the way out" "[ $rc -ne 0 ] && grep -q 'from an ordinary terminal, outside Claude Code' '$work/1d.log'"

echo "picks the archive by operating system and processor"
run "$work/2.log" CONWAY_MCP_OS=Darwin CONWAY_MCP_ARCH=arm64 bash "$installer" --version "$tag" --dir "$work/mac" --no-claude
expect "chose the macOS arm64 build" "grep -q 'for darwin/arm64' '$work/2.log'"
if [ "$me_os" = linux ]; then
  echo "refuses to install a build that does not run on this machine"
  expect "exits non-zero" "[ $rc -ne 0 ]"
  expect "says it does not run here, how to correct the detection, and that nothing was installed" "grep -q 'does not run on this machine' '$work/2.log' && grep -q 'CONWAY_MCP_OS' '$work/2.log' && grep -q 'Nothing was installed' '$work/2.log'"
  expect "nothing was installed" "[ ! -e '$work/mac/conway-mcp' ]"
fi
run "$work/2b.log" CONWAY_MCP_ARCH=aarch64 bash "$installer" --version "$tag" --dir "$work/arm" --no-claude
expect "aarch64 means arm64" "grep -q \"for $me_os/arm64\" '$work/2b.log'"
run "$work/2c.log" CONWAY_MCP_ARCH=x86_64 bash "$installer" --version "$tag" --dir "$work/amd" --no-claude
expect "x86_64 means amd64" "grep -q \"for $me_os/amd64\" '$work/2c.log'"

echo "says why it cannot install on an unsupported machine"
run "$work/3.log" CONWAY_MCP_OS=MINGW64_NT bash "$installer" --version "$tag" --no-claude
expect "exits non-zero" "[ $rc -ne 0 ]"
expect "names Linux and macOS and the way out" "grep -q 'published for Linux and macOS' '$work/3.log' && grep -q 'WSL' '$work/3.log'"
expect "says nothing was installed" "grep -q 'Nothing was installed' '$work/3.log'"
run "$work/3b.log" CONWAY_MCP_ARCH=riscv64 bash "$installer" --version "$tag" --no-claude
expect "an unknown processor is named" "grep -q \"reports 'riscv64'\" '$work/3b.log'"

echo "refuses a download that does not match its checksum"
mkdir -p "$work/tampered/$tag"
cp "$work/releases/$tag/"* "$work/tampered/$tag/"
for f in "$work/tampered/$tag"/*.tar.gz; do printf 'x' >>"$f"; done
env -i PATH="$PATH" HOME="$work/home2" CONWAY_MCP_RELEASES="file://$work/tampered" bash "$installer" --version "$tag" --no-claude >"$work/4.log" 2>&1
rc=$?
expect "exits non-zero" "[ $rc -ne 0 ]"
expect "says the checksum did not match and nothing was installed" "grep -q 'does not match the release' '$work/4.log' && grep -q 'Nothing was installed' '$work/4.log'"
expect "nothing was installed" "[ ! -e '$work/home2/.local/bin/conway-mcp' ]"

echo "says why when the release has no tool server"
run "$work/5.log" bash "$installer" --version v0.0.1 --no-claude
expect "exits non-zero" "[ $rc -ne 0 ]"
expect "names the release, where releases are listed, and that nothing was installed" "grep -q 'release v0.0.1' '$work/5.log' && grep -q 'releases' '$work/5.log' && grep -q 'Nothing was installed' '$work/5.log'"

echo "does not register a token Conway refuses"
: >"$work/claude.log"
run "$work/6.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="cwy_wrong" bash "$installer" --version "$tag"
expect "exits non-zero" "[ $rc -ne 0 ]"
expect "passes on Conway's reason" "grep -q 'access token not recognised' '$work/6.log'"
expect "says nothing was registered" "grep -q 'nothing was registered' '$work/6.log'"
expect "Claude Code was not asked to add it" "! grep -q 'mcp add' '$work/claude.log'"
expect "says the program itself is installed" "grep -q 'conway-mcp itself is installed at' '$work/6.log'"

echo "without Claude Code it installs and prints the command"
run "$work/7.log" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag" --dir "$work/no claude here"
expect "exits 0" "[ $rc -eq 0 ]"
expect "says it was not found" "grep -q 'was not found' '$work/7.log'"
expect "shows registration through standard input, with no token on a command line" "grep -q 'claude mcp add-json --scope user conway - < that-file' '$work/7.log' && ! grep -q 'CONWAY_TOKEN=' '$work/7.log'"
expect "the definition it prints is JSON naming the installed program, space and all" "grep -o '{\"type\".*}' '$work/7.log' | python3 -c 'import json,sys; d=json.load(sys.stdin); sys.exit(0 if d[\"command\"]==sys.argv[1] and d[\"env\"]=={\"CONWAY_URL\":\"YOUR_CONWAY_ADDRESS\",\"CONWAY_TOKEN\":\"YOUR_TOKEN\"} else 1)' '$work/no claude here/conway-mcp'"
expect "the token is not printed" "! grep -q '$token' '$work/7.log'"

echo "prints its help even when it has no file to read back"
env -i PATH="$PATH" HOME="$work/home" bash -s -- --help <"$installer" >"$work/9.log" 2>&1
rc=$?
expect "exits 0 and lists the options" "[ $rc -eq 0 ] && grep -q -- '--no-claude' '$work/9.log' && grep -q -- '--version' '$work/9.log'"

echo "refuses a value with a control character before building the definition"
: >"$work/claude.log"
run "$work/10.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag" --dir "$work/bad"$'\n'"dir"
expect "exits non-zero and names the value" "[ $rc -ne 0 ] && grep -q -- '--dir contains a line break' '$work/10.log' && grep -q 'Nothing was installed' '$work/10.log'"
run "$work/10b.log" "$with_claude" CONWAY_URL="$url"$'\t' CONWAY_TOKEN="$token" bash "$installer" --version "$tag"
expect "the address is checked too, and nothing is registered" "[ $rc -ne 0 ] && grep -q 'The Conway address contains' '$work/10b.log' && ! grep -q 'add-json' '$work/claude.log'"

echo "registers in the scope asked for"
rm -f "$work/registered"; : >"$work/claude.log"
run "$work/11.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag" --scope local
expect "passes the scope on" "[ $rc -eq 0 ] && grep -qx 'mcp add-json --scope local conway -' '$work/claude.log'"
run "$work/11c.log" "$with_claude" CONWAY_URL="$url" CONWAY_TOKEN="$token" bash "$installer" --version "$tag" --scope project
expect "refuses the shared project scope, with the reason" "[ $rc -ne 0 ] && grep -q 'shared .mcp.json' '$work/11c.log' && ! grep -q 'scope project' '$work/claude.log'"
run "$work/11b.log" bash "$installer" --version "$tag" --scope everywhere
expect "refuses a scope Claude Code does not have" "[ $rc -ne 0 ] && grep -q \"must be user\" '$work/11b.log'"

echo "refuses an option it does not know"
run "$work/8.log" bash "$installer" --frobnicate
expect "exits non-zero and names it" "[ $rc -ne 0 ] && grep -q \"'--frobnicate' is not an option\" '$work/8.log'"

if [ "$failures" -eq 0 ]; then echo "install-mcp-test: ok"; else echo "install-mcp-test: $failures failure(s)"; exit 1; fi
