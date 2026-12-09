#!/usr/bin/env bash
# Build conway-mcp for every published platform and write archives plus checksums.
#
#   scripts/build-mcp-release.sh <version> <out-dir>
#
# One archive per platform, named conway-mcp_<version>_<os>_<arch>.tar.gz, each
# holding the binary and the licence, and one SHA256SUMS file covering them all.
# The release workflow runs this; run it by hand to see what a release will ship.
set -euo pipefail

version="${1:?usage: build-mcp-release.sh <version> <out-dir>}"
out="${2:?usage: build-mcp-release.sh <version> <out-dir>}"
version="${version#v}"
# The version becomes part of each file name. A tag such as v1/foo is a valid
# git tag and would turn the name into a path.
case "$version" in
  ''|*[!A-Za-z0-9._+-]*)
    echo "build-mcp-release: version '$version' must be letters, digits, dot, underscore, plus or hyphen" >&2
    exit 2 ;;
esac
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  os="${platform%/*}"
  arch="${platform#*/}"
  dir="$stage/${os}_${arch}"
  mkdir -p "$dir"
  ( cd "$root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
      go build -mod=vendor -trimpath -ldflags "-s -w -X main.version=$version" \
      -o "$dir/conway-mcp" ./mcpserver )
  cp "$root/LICENSE" "$dir/LICENSE"
  tar -C "$dir" -czf "$out/conway-mcp_${version}_${os}_${arch}.tar.gz" conway-mcp LICENSE
  echo "built conway-mcp_${version}_${os}_${arch}.tar.gz"
done

( cd "$out" && sha256sum conway-mcp_"${version}"_*.tar.gz > SHA256SUMS )
echo "wrote SHA256SUMS"
