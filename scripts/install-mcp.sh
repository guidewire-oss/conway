#!/usr/bin/env bash
# Install conway-mcp, the assistant tool server, and register it with Claude Code.
#
#   scripts/install-mcp.sh [--version v1.2.3] [--dir ~/.local/bin] [--name conway] [--scope user] [--no-claude]
#
# It works out this machine's operating system and processor, downloads the
# matching archive from the Conway release, checks it against the release's
# SHA256SUMS, and puts conway-mcp in --dir. Then, if Claude Code is installed,
# it asks for your Conway address and an access token, tests them, and runs
# `claude mcp add` for you.
#
# The address and token can also come from the environment (CONWAY_URL,
# CONWAY_TOKEN). The token is never a command-line argument, of this script or
# of anything it runs, and it is never printed.
#
# See docs/ASSISTANT-TOOLS.md. Behaviour: specs/038-assistant-tool-server.md.
set -euo pipefail

repo="guidewire-oss/conway"
version=""
dir="${HOME}/.local/bin"
name="conway"
scope="user"
register=1

# Every stop says whether anything was installed (specs/038-assistant-tool-server.md:131).
installed=""
say() { printf '%s\n' "$*"; }
fail() {
  if [ -n "$installed" ]; then
    printf 'install-mcp: %s conway-mcp itself is installed at %s.\n' "$*" "$installed" >&2
  else
    printf 'install-mcp: %s Nothing was installed.\n' "$*" >&2
  fi
  exit 1
}

# Kept in the script, not read back from its file: the script may be running
# from a pipe, where there is no file to read.
usage() {
  cat <<'USAGE'
Install conway-mcp, the assistant tool server, and register it with Claude Code.

  install-mcp.sh [--version v1.2.3] [--dir ~/.local/bin] [--name conway] [--scope user] [--no-claude]

  --version    the Conway release to install from; the latest if not given
  --dir        the folder to put conway-mcp in
  --name       the name to register in Claude Code
  --scope      where Claude Code keeps it: user (every project of yours, the
               default) or local (the current project only, private to you). Not project:
               that file is shared, and this holds your token
  --no-claude  install only; print the command to register it yourself

It picks the build for this machine's operating system and processor, checks
it against the release's checksums, and installs it. Then it asks for your
Conway address and an access token, tests them, and registers the tool server.
CONWAY_URL and CONWAY_TOKEN in the environment answer those two questions.
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || fail "--version needs a value, such as v1.2.3."; version="$2"; shift 2 ;;
    --dir) [ $# -ge 2 ] || fail "--dir needs a folder."; dir="$2"; shift 2 ;;
    --name) [ $# -ge 2 ] || fail "--name needs a value."; name="$2"; shift 2 ;;
    --scope) [ $# -ge 2 ] || fail "--scope needs a value: user or local."; scope="$2"; shift 2 ;;
    --no-claude) register=0; shift ;;
    -h|--help) usage; exit 0 ;;
    *) fail "'$1' is not an option. Run with --help to see them." ;;
  esac
done

# Project scope is refused on purpose: Claude Code keeps it in a file meant to
# be committed and shared, and this definition holds the access token.
case "$scope" in
  user|local) ;;
  project) fail "--scope project would write your access token into the project's shared .mcp.json, which is meant to be committed. Use user (every project of yours) or local (the current project only, private to you)." ;;
  *) fail "--scope is '$scope'; it must be user (every project of yours) or local (the current project only, private to you)." ;;
esac
# These values are written into a JSON definition. A line break or other
# control character in one would make it something else than was typed.
no_controls() { # no_controls <what> <value>
  case "$2" in *[[:cntrl:]]*) fail "$1 contains a line break or other control character. Remove it and run again." ;; esac
}
no_controls "--dir" "$dir"
no_controls "--name" "$name"

command -v curl >/dev/null 2>&1 || fail "curl is needed to download conway-mcp, and it was not found."
command -v tar >/dev/null 2>&1 || fail "tar is needed to unpack conway-mcp, and it was not found."

# --- which build ------------------------------------------------------------
# CONWAY_MCP_OS and CONWAY_MCP_ARCH override detection, for the rare machine
# that reports one thing and needs another.
os="${CONWAY_MCP_OS:-$(uname -s)}"
case "$os" in
  Linux|linux) os=linux ;;
  Darwin|darwin) os=darwin ;;
  *) fail "conway-mcp is published for Linux and macOS; this machine reports '$os'. On Windows, run this inside WSL, or build from a checkout: make -f Makefile.conway build-mcp." ;;
esac
arch="${CONWAY_MCP_ARCH:-$(uname -m)}"
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "conway-mcp is published for amd64 and arm64 processors; this machine reports '$arch'. Build from a checkout instead: make -f Makefile.conway build-mcp." ;;
esac

# CONWAY_MCP_RELEASES points at another place that holds releases laid out as
# <base>/<tag>/<file>. The installer's own test uses it; so can a mirror.
base="${CONWAY_MCP_RELEASES:-https://github.com/$repo/releases/download}"

if [ -z "$version" ]; then
  [ -z "${CONWAY_MCP_RELEASES:-}" ] || fail "with CONWAY_MCP_RELEASES set, name the release too: --version v1.2.3."
  # The "latest" link redirects to the newest release's tag; the tag is the
  # last part of where it lands. No API call, so no rate limit and no token.
  landed="$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest")" \
    || fail "the latest Conway release could not be looked up. Check your network, or name one: --version v1.2.3."
  version="${landed##*/}"
  case "$version" in
    v[0-9]*) ;;
    *) fail "the latest Conway release could not be worked out from '$landed'. Name one: --version v1.2.3." ;;
  esac
fi
case "$version" in
  ''|*[!A-Za-z0-9._+-]*) fail "'$version' does not look like a release. Use the tag, such as v1.2.3." ;;
esac
tag="$version"
case "$tag" in v*) ;; *) tag="v$tag" ;; esac
archive="conway-mcp_${tag#v}_${os}_${arch}.tar.gz"

# --- download and check -----------------------------------------------------
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

say "Downloading conway-mcp $tag for $os/$arch"
curl -fsSL -o "$work/$archive" "$base/$tag/$archive" 2>/dev/null \
  || fail "$archive could not be downloaded from release $tag. Either that release predates the tool server, or the network is down. Releases: https://github.com/$repo/releases ."
curl -fsSL -o "$work/SHA256SUMS" "$base/$tag/SHA256SUMS" 2>/dev/null \
  || fail "the checksums for release $tag could not be downloaded, so the archive cannot be checked."

want="$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$work/SHA256SUMS")"
[ -n "$want" ] || fail "release $tag lists no checksum for $archive."
if command -v sha256sum >/dev/null 2>&1; then
  got="$(sha256sum "$work/$archive" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  got="$(shasum -a 256 "$work/$archive" | awk '{ print $1 }')"
else
  fail "neither sha256sum nor shasum was found, so the archive cannot be checked."
fi
[ "$got" = "$want" ] || fail "the download does not match the release's checksum (expected $want, got $got). Try again, and report it if it repeats."

tar -C "$work" -xzf "$work/$archive" conway-mcp || fail "$archive could not be unpacked."
# Run it before installing it: an archive for another machine unpacks fine
# and only fails when started.
reported="$("$work/conway-mcp" --version 2>/dev/null)" \
  || fail "the downloaded conway-mcp ($os/$arch) does not run on this machine. If the operating system or processor was worked out wrongly, set CONWAY_MCP_OS or CONWAY_MCP_ARCH and run again."
mkdir -p "$dir" || fail "the folder $dir could not be created. Choose another with --dir."
install -m 0755 "$work/conway-mcp" "$dir/conway-mcp" 2>/dev/null \
  || { cp "$work/conway-mcp" "$dir/conway-mcp" && chmod 0755 "$dir/conway-mcp"; } \
  || fail "conway-mcp could not be written to $dir. Choose another folder with --dir."
bin="$(cd "$dir" && pwd)/conway-mcp"
installed="$bin"
say "Installed $reported at $bin"

# --- register with Claude Code ----------------------------------------------
# The definition goes to Claude Code on standard input, so the token is in no
# process's arguments.
json_string() { # quote one value as JSON
  local v="$1"
  v="${v//\\/\\\\}"
  v="${v//\"/\\\"}"
  printf '"%s"' "$v"
}

# The way to register by hand keeps the same promise as this script: the
# token goes to Claude Code on standard input, from a file, and is never part
# of a command.
manual() {
  say ""
  say "To register it with Claude Code yourself, from an ordinary terminal:"
  say "  1. Put this in a file only you can read, with your Conway address and token in place of the two capitalised values:"
  say "       {\"type\":\"stdio\",\"command\":$(json_string "$bin"),\"args\":[],\"env\":{\"CONWAY_URL\":\"YOUR_CONWAY_ADDRESS\",\"CONWAY_TOKEN\":\"YOUR_TOKEN\"}}"
  printf '  2. Run:  claude mcp add-json --scope %s %q - < that-file\n' "$scope" "$name"
  say "  3. Delete the file once that has worked."
  say "Create the token in Conway: the menu beside your name, API tokens."
  say "Or run this script again once Claude Code is installed; it does the same for you."
}

if [ "$register" -eq 0 ]; then
  manual
  exit 0
fi
# CONWAY_MCP_CLAUDE names the Claude Code command, when it is not `claude`.
claude_cmd="${CONWAY_MCP_CLAUDE:-claude}"
if ! command -v "$claude_cmd" >/dev/null 2>&1; then
  say ""
  say "Claude Code (the '$claude_cmd' command) was not found, so nothing was registered."
  manual
  exit 0
fi

# Questions are asked on the terminal itself, so they still work when this
# script arrives through a pipe.
ask() { # ask <variable> <prompt> [secret]
  local reply=""
  [ -r /dev/tty ] || fail "$2 is needed and there is no terminal to ask on. Set it in the environment and run again, or use --no-claude. Nothing was registered."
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
[ -n "$url" ] || fail "No Conway address was given, so nothing was registered."
[ -n "$token" ] || ask token "Access token (Conway: the menu beside your name, API tokens; input is hidden)" secret
[ -n "$token" ] || fail "No access token was given, so nothing was registered."
no_controls "The Conway address" "$url"
no_controls "The access token" "$token"

say "Testing the address and token"
if ! CONWAY_URL="$url" CONWAY_TOKEN="$token" "$bin" --check; then
  fail "The check above failed, so nothing was registered. Fix what it names and run this again."
fi

definition="{\"type\":\"stdio\",\"command\":$(json_string "$bin"),\"args\":[],\"env\":{\"CONWAY_URL\":$(json_string "$url"),\"CONWAY_TOKEN\":$(json_string "$token")}}"
add() { printf '%s' "$definition" | "$claude_cmd" mcp add-json --scope "$scope" "$name" - 2>&1; }

# Add first and replace only when Claude Code says the name is taken: a
# failure for any other reason then leaves an earlier registration alone.
if ! out="$(add)"; then
  case "$out" in
    *"already exists"*)
      "$claude_cmd" mcp remove --scope "$scope" "$name" >/dev/null 2>&1 \
        || fail "Claude Code already has a server named '$name' and would not remove it: ${out//$token/[redacted]}. It is unchanged. Choose another name with --name."
      out="$(add)" \
        || fail "Claude Code removed the earlier '$name' and then refused the new one: ${out//$token/[redacted]}. Nothing is registered now; run this again."
      ;;
    *"inside a Claude Code session"*)
      # Claude Code will not read a definition from standard input when it is
      # itself the one running this script.
      fail "Claude Code does not accept a new server from a script it is running itself. Run this script again from an ordinary terminal, outside Claude Code. Nothing was registered."
      ;;
    *)
      # Claude Code's message may repeat what it was given; the token must not reach the screen.
      # An older Claude Code cannot read a definition from standard input, and
      # says so in its own words, so the hint is given with every other refusal.
      fail "Claude Code refused the registration: ${out//$token/[redacted]}. An earlier registration, if there was one, is unchanged. If your Claude Code is not recent, update it and run this again: it must be able to read a server definition from standard input."
      ;;
  esac
fi
say "Registered '$name' with Claude Code ($scope scope)."
say "Start a new Claude Code session, run /mcp to see it connected, then ask: List my Conway plans."
say "The token expires; when Conway refuses it, create a new one and run this script again."
