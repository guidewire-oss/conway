#!/usr/bin/env bash
# Install conway-mcp, the assistant tool server, and register it with Claude Code.
#
#   scripts/install-mcp.sh [--version v0.3.0] [--dir ~/.local/bin] [--name conway] [--no-claude]
#
# It works out this machine's operating system and processor, downloads the
# matching archive from the Conway release, checks it against the release's
# SHA256SUMS, and puts conway-mcp in --dir. Then, if Claude Code is installed,
# it asks for your Conway address and an access token, tests them, and runs
# `claude mcp add` for you.
#
# The address and token can also come from the environment (CONWAY_URL,
# CONWAY_TOKEN). The token is never taken as an argument and never printed.
#
# See docs/ASSISTANT-TOOLS.md. Behaviour: specs/038-assistant-tool-server.md.
set -euo pipefail

repo="guidewire-oss/conway"
version=""
dir="${HOME}/.local/bin"
name="conway"
register=1

say() { printf '%s\n' "$*"; }
fail() { printf 'install-mcp: %s\n' "$*" >&2; exit 1; }

usage() {
  sed -n '2,15p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || fail "--version needs a value, such as v0.3.0"; version="$2"; shift 2 ;;
    --dir) [ $# -ge 2 ] || fail "--dir needs a folder"; dir="$2"; shift 2 ;;
    --name) [ $# -ge 2 ] || fail "--name needs a value"; name="$2"; shift 2 ;;
    --no-claude) register=0; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "'$1' is not an option. Run with --help to see them." ;;
  esac
done

command -v curl >/dev/null 2>&1 || fail "curl is needed to download conway-mcp, and it was not found."
command -v tar >/dev/null 2>&1 || fail "tar is needed to unpack conway-mcp, and it was not found."

# --- which build ------------------------------------------------------------
# CONWAY_MCP_OS and CONWAY_MCP_ARCH override detection, for the rare machine
# that reports one thing and needs another.
os="${CONWAY_MCP_OS:-$(uname -s)}"
case "$os" in
  Linux|linux) os=linux ;;
  Darwin|darwin) os=darwin ;;
  *) fail "conway-mcp is published for Linux and macOS; this machine reports '$os'. On Windows, run this inside WSL, or build from a checkout: make -f Makefile.conway build-mcp" ;;
esac
arch="${CONWAY_MCP_ARCH:-$(uname -m)}"
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "conway-mcp is published for amd64 and arm64 processors; this machine reports '$arch'. Build from a checkout instead: make -f Makefile.conway build-mcp" ;;
esac

# CONWAY_MCP_RELEASES points at another place that holds releases laid out as
# <base>/<tag>/<file>. The installer's own test uses it; so can a mirror.
base="${CONWAY_MCP_RELEASES:-https://github.com/$repo/releases/download}"

if [ -z "$version" ]; then
  [ -z "${CONWAY_MCP_RELEASES:-}" ] || fail "with CONWAY_MCP_RELEASES set, name the release too: --version v0.3.0"
  # The "latest" link redirects to the newest release's tag; the tag is the
  # last part of where it lands. No API call, so no rate limit and no token.
  landed="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest")" \
    || fail "the latest Conway release could not be looked up. Check your network, or name one: --version v0.3.0"
  version="${landed##*/}"
  case "$version" in
    v[0-9]*) ;;
    *) fail "the latest Conway release could not be worked out from '$landed'. Name one: --version v0.3.0" ;;
  esac
fi
case "$version" in
  ''|*[!A-Za-z0-9._+-]*) fail "'$version' does not look like a release. Use the tag, such as v0.3.0." ;;
esac
tag="$version"
case "$tag" in v*) ;; *) tag="v$tag" ;; esac
archive="conway-mcp_${tag#v}_${os}_${arch}.tar.gz"

# --- download and check -----------------------------------------------------
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

say "Downloading conway-mcp $tag for $os/$arch"
curl -fsSL -o "$work/$archive" "$base/$tag/$archive" 2>/dev/null \
  || fail "$archive could not be downloaded from release $tag. Either that release predates the tool server, or the network is down. Releases: https://github.com/$repo/releases"
curl -fsSL -o "$work/SHA256SUMS" "$base/$tag/SHA256SUMS" 2>/dev/null \
  || fail "the checksums for release $tag could not be downloaded, so the archive cannot be checked. Nothing was installed."

want="$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$work/SHA256SUMS")"
[ -n "$want" ] || fail "release $tag lists no checksum for $archive. Nothing was installed."
if command -v sha256sum >/dev/null 2>&1; then
  got="$(sha256sum "$work/$archive" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  got="$(shasum -a 256 "$work/$archive" | awk '{ print $1 }')"
else
  fail "neither sha256sum nor shasum was found, so the archive cannot be checked. Nothing was installed."
fi
[ "$got" = "$want" ] || fail "the download does not match the release's checksum (expected $want, got $got). Nothing was installed; try again, and report it if it repeats."

tar -C "$work" -xzf "$work/$archive" conway-mcp || fail "$archive could not be unpacked. Nothing was installed."
mkdir -p "$dir" || fail "the folder $dir could not be created. Choose another with --dir."
install -m 0755 "$work/conway-mcp" "$dir/conway-mcp" 2>/dev/null \
  || { cp "$work/conway-mcp" "$dir/conway-mcp" && chmod 0755 "$dir/conway-mcp"; } \
  || fail "conway-mcp could not be written to $dir. Choose another folder with --dir."
bin="$(cd "$dir" && pwd)/conway-mcp"
say "Installed $("$bin" --version) at $bin"

# --- register with Claude Code ----------------------------------------------
manual() {
  say ""
  say "To register it with Claude Code yourself:"
  say "  claude mcp add $name -e CONWAY_URL=<your Conway address> -e CONWAY_TOKEN=<token> -- $bin"
  say "Create the token in Conway: the menu beside your name, API tokens."
}

if [ "$register" -eq 0 ]; then
  manual
  exit 0
fi
if ! command -v claude >/dev/null 2>&1; then
  say ""
  say "Claude Code (the 'claude' command) was not found, so nothing was registered."
  manual
  exit 0
fi

# Questions are asked on the terminal itself, so they still work when this
# script arrives through a pipe.
ask() { # ask <variable> <prompt> [secret]
  local reply=""
  [ -r /dev/tty ] || fail "$2 is needed and there is no terminal to ask on. Set it in the environment and run again, or use --no-claude."
  printf '%s: ' "$2" >/dev/tty
  if [ "${3:-}" = secret ]; then
    IFS= read -rs reply </dev/tty || true
    printf '\n' >/dev/tty
  else
    IFS= read -r reply </dev/tty || true
  fi
  printf -v "$1" '%s' "$reply"
}

url="${CONWAY_URL:-}"
token="${CONWAY_TOKEN:-}"
[ -n "$url" ] || ask url "Your Conway address (for example https://conway.example.com)"
[ -n "$url" ] || fail "no Conway address was given, so nothing was registered. conway-mcp itself is installed."
[ -n "$token" ] || ask token "Access token (Conway: the menu beside your name, API tokens; input is hidden)" secret
[ -n "$token" ] || fail "no access token was given, so nothing was registered. conway-mcp itself is installed."

say "Testing the address and token"
if ! CONWAY_URL="$url" CONWAY_TOKEN="$token" "$bin" --check; then
  fail "the check above failed, so nothing was registered. Fix what it names and run this again; conway-mcp itself is installed."
fi

claude mcp remove "$name" >/dev/null 2>&1 || true
if ! out="$(claude mcp add "$name" -e "CONWAY_URL=$url" -e "CONWAY_TOKEN=$token" -- "$bin" 2>&1)"; then
  # Claude Code's message may repeat its arguments; the token must not reach the screen.
  fail "Claude Code refused the registration: ${out//$token/[redacted]}"
fi
say "Registered '$name' with Claude Code."
say "Start a new Claude Code session, run /mcp to see it connected, then ask: List my Conway plans."
say "The token expires; when Conway refuses it, create a new one and run this script again."
