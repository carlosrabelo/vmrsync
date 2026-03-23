#!/usr/bin/env bash
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-vmrsync}"
PACKAGE_NAME="${PACKAGE_NAME:-$BINARY_NAME}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"

DEB=""
for candidate in "$DIST_DIR/${PACKAGE_NAME}"_*.deb; do
  [ -e "$candidate" ] || continue
  if [ -z "$DEB" ] || [ "$candidate" -nt "$DEB" ]; then
    DEB="$candidate"
  fi
done
if [ -z "$DEB" ]; then
  echo "error: no .deb for $PACKAGE_NAME in $DIST_DIR" >&2
  echo "hint:  run make build-linux && make package first" >&2
  exit 1
fi

SUDO=""
[ "$(id -u)" -eq 0 ] || SUDO="sudo"

echo "Installing $DEB..."
$SUDO dpkg -i "$DEB"
