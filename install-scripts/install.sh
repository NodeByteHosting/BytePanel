#!/bin/bash

set -euo pipefail

REPO="NodeByteHosting/BytePanel"
BUN_IMAGE="oven/bun:1.4.4"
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
[ -z "$BRANCH" ] || [ -z "$VERSION" ] || fail "Use either --branch or --version, not both."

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

# Checks if docker is installed - If not, offer to install it.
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

NAME="bytepanel-installer-linux-$ARCH"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# Compiles the installer in a temporary container, so the server needs no Bun.
if [ -n "$BRANCH" ]; then
  echo "Downloading the latest commit of $BRANCH"
  curl -fsSL -o "$work/source.tar.gz" "https://codeload.github.com/$REPO/tar.gz/refs/heads/$BRANCH" \
    || fail "Could not download the branch \"$BRANCH\" from $REPO."
  mkdir "$work/source"
  tar -xzf "$work/source.tar.gz" -C "$work/source" --strip-components=1
  [ -f "$work/source/apps/installer/scripts/build.ts" ] \
    || fail "The branch \"$BRANCH\" doesn't have the web installer."
  echo "Building the installer from $BRANCH"
  docker run --rm -v "$work/source:/source" -w /source \
    -e BYTEPANEL_BRANCH="$BRANCH" -e BYTEPANEL_COMMIT_SHA=branch "$BUN_IMAGE" \
    sh -c 'bun install --frozen-lockfile --ignore-scripts --filter @bytepanel/installer && bun run --cwd apps/installer build "$1"' sh "$ARCH" \
    || fail "Could not build the installer from $BRANCH."
  install -m 755 "$work/source/apps/installer/dist/$NAME" "$BIN"
  rm -rf "$work"
  trap - EXIT
  exec "$BIN" --branch "$BRANCH" "$@"
fi

# Prints the newest matching release tag that includes the web installer. GitHub
# lists newest releases first, each with its tag, prerelease flag, then files.
latest_tag() {
  tr ',' '\n' | awk -v beta="$1" -v file="$NAME" '
    /^[ {]*"tag_name": *"/ { tag = $0; sub(/^[^:]*: *"/, "", tag); sub(/".*/, "", tag) }
    /^ *"prerelease": *(true|false)/ { if (beta != "true" && $0 ~ /true/) tag = "" }
    /^ *"name": *"/ {
      name = $0; sub(/^[^:]*: *"/, "", name); sub(/".*/, "", name)
      if (!found && name == file && tag ~ /-v[0-9]/) {
        found = 1
        print tag
      }
    }'
}

case "$VERSION" in
  "" | *-v[0-9]*) TAG="$VERSION" ;;
  *) TAG="panel-v$VERSION" ;;
esac

if [ -z "$TAG" ]; then
  releases="$(curl -fsSL "https://api.github.com/repos/$REPO/releases?per_page=100")"
  TAG="$(printf '%s\n' "$releases" | latest_tag "$BETA")"
  if [ -z "$TAG" ]; then
    [ "$BETA" = true ] || fail "No stable release has the web installer yet. Add --beta to use a pre-release."
    fail "No release has the web installer yet. For development, use --branch name."
  fi
fi

URL="https://github.com/$REPO/releases/download/$TAG"

echo "Downloading the BytePanel installer from $TAG"
curl -fL --progress-bar -o "$work/$NAME" "$URL/$NAME" \
  || fail "Release $TAG has no web installer. Try a newer version."
curl -fsSL -o "$work/SHA256SUMS" "$URL/SHA256SUMS"
(cd "$work" && grep -E "^[0-9a-f]{64} [ *]$NAME\$" SHA256SUMS | sha256sum -c --quiet -) \
  || fail "The download doesn't match its checksum, so it wasn't installed."
install -m 755 "$work/$NAME" "$BIN"
rm -rf "$work"
trap - EXIT

exec "$BIN" "$@"
