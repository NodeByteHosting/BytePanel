#!/bin/bash
# Downloads the BytePanel web installer and starts it. Run it again to update.
#
#   sudo bash <(curl -fsSL https://raw.githubusercontent.com/NodeByteHosting/BytePanel/main/install-scripts/install.sh)
#
# Options: --beta includes pre-releases, --version 1.2.0 picks a release.
# For development, --branch name installs the modules from that branch's latest
# commit. The installer itself still comes from a release.
# Anything after "--" is passed to the installer, for example: -- --https
#
# This installs the web products. The agent for game nodes is installed separately.

set -euo pipefail

REPO="NodeByteHosting/BytePanel"
BIN="/usr/local/bin/bytepanel"
BETA=false
VERSION=""
BRANCH=""

fail() {
  echo "$1" >&2
  exit 1
}

while [ $# -gt 0 ]; do
  case "$1" in
    --beta) BETA=true ;;
    --version)
      [ $# -ge 2 ] || fail "--version needs a value"
      VERSION="${2#v}"
      shift
      ;;
    --branch)
      [ $# -ge 2 ] || fail "--branch needs a value"
      BRANCH="$2"
      shift
      ;;
    --)
      shift
      break
      ;;
    *) fail "Unknown option: $1" ;;
  esac
  shift
done

[ "$(id -u)" -eq 0 ] || fail "Run this as root, for example with sudo."
[ "$(uname -s)" = "Linux" ] || fail "BytePanel's installer only runs on Linux."

case "$(uname -m)" in
  x86_64 | amd64) ARCH=x64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  *) fail "Unsupported processor: $(uname -m)" ;;
esac

for tool in curl sha256sum tar; do
  command -v "$tool" > /dev/null || fail "Install '$tool' first, then run this again."
done

if ! docker compose version > /dev/null 2>&1; then
  echo "BytePanel runs in Docker, which isn't installed here (or has no Compose plugin)."
  answer=""
  read -r -p "Install it now with Docker's official script (get.docker.com)? [y/N] " answer < /dev/tty || true
  case "$answer" in
    y | Y | yes | Yes)
      script="$(mktemp)"
      curl -fsSL https://get.docker.com -o "$script"
      sh "$script"
      rm -f "$script"
      ;;
    *) fail "Install Docker with the Compose plugin, then run this again." ;;
  esac
fi
docker info > /dev/null 2>&1 || fail "Docker is installed but not running. Start it, then run this again."

# Prints the newest matching version. GitHub lists each release's tag before its
# prerelease flag, newest release first.
latest_version() {
  tr ',' '\n' | awk -v beta="$1" '
    /^[ {]*"tag_name": *"/ { tag = $0; sub(/^[^:]*: *"/, "", tag); sub(/".*/, "", tag) }
    /^ *"prerelease": *(true|false)/ {
      if (!found && tag ~ /^panel-v/ && (beta == "true" || $0 ~ /false/)) {
        found = 1
        print substr(tag, 8)
      }
      tag = ""
    }'
}

if [ -z "$VERSION" ]; then
  releases="$(curl -fsSL "https://api.github.com/repos/$REPO/releases?per_page=100")"
  VERSION="$(printf '%s\n' "$releases" | latest_version "$BETA")"
  if [ -z "$VERSION" ]; then
    [ "$BETA" = true ] || fail "There is no stable release yet. Add --beta to use a pre-release."
    fail "Could not find a release on $REPO."
  fi
fi

NAME="bytepanel-installer-linux-$ARCH"
URL="https://github.com/$REPO/releases/download/panel-v$VERSION"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

echo "Downloading the BytePanel installer $VERSION"
curl -fL --progress-bar -o "$work/$NAME" "$URL/$NAME" \
  || fail "Release $VERSION has no web installer. Try a newer version."
curl -fsSL -o "$work/SHA256SUMS" "$URL/SHA256SUMS"
(cd "$work" && grep -E "^[0-9a-f]{64} [ *]$NAME\$" SHA256SUMS | sha256sum -c --quiet -) \
  || fail "The download doesn't match its checksum, so it wasn't installed."
install -m 755 "$work/$NAME" "$BIN"
rm -rf "$work"
trap - EXIT

[ -z "$BRANCH" ] || set -- --branch "$BRANCH" "$@"
exec "$BIN" "$@"
