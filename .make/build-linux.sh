#!/usr/bin/env bash
set -euo pipefail

BINARY_NAME="${BINARY_NAME:-vmrsync}"
CMD_PATH="./vmrsync/cmd/${BINARY_NAME}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
TARGET_DIR="${TARGET_DIR:-$ROOT_DIR/target}"
VERSION_PKG="github.com/carlosrabelo/vmrsync/vmrsync/internal/version"
VERSION="$("$ROOT_DIR/.make/version.sh")"
LDFLAGS="-s -w -X ${VERSION_PKG}.Version=${VERSION}"

mkdir -p "$TARGET_DIR/release"
cd "$ROOT_DIR"
CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="$LDFLAGS" -o "$TARGET_DIR/release/${BINARY_NAME}" "$CMD_PATH"
echo "Release binary ready at: $TARGET_DIR/release/${BINARY_NAME} (version: ${VERSION})"
