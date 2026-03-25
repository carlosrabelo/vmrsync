#!/usr/bin/env bash
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-vmrsync}"
CMD_PATH="./vmrsync/cmd/${BINARY_NAME}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
TARGET_DIR="${TARGET_DIR:-$ROOT_DIR/target}"
VERSION_PKG="github.com/carlosrabelo/vmrsync/vmrsync/internal/version"
VERSION="$("$ROOT_DIR/.make/version.sh")"

mkdir -p "$TARGET_DIR/debug"
cd "$ROOT_DIR"
go build -gcflags="all=-N -l" -ldflags="-X ${VERSION_PKG}.Version=${VERSION}" -o "$TARGET_DIR/debug/${BINARY_NAME}" "$CMD_PATH"
echo "Debug binary ready at: $TARGET_DIR/debug/${BINARY_NAME} (version: ${VERSION})"
