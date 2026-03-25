#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
raw="$(git -C "$ROOT_DIR" describe --tags --always --dirty 2>/dev/null || echo 0.0.0)"
raw="${raw#v}"

dirty=""
if [[ "$raw" == *-dirty ]]; then
  raw="${raw%-dirty}"
  dirty=".dirty"
fi

if [[ "$raw" =~ ^([0-9][0-9A-Za-z.+~-]*)-([0-9]+)-g([0-9a-f]+)$ ]]; then
  version="${BASH_REMATCH[1]}+git${BASH_REMATCH[2]}.g${BASH_REMATCH[3]}${dirty}"
elif [[ "$raw" =~ ^[0-9][0-9A-Za-z.+~-]*$ ]]; then
  version="${raw}${dirty}"
else
  version="0.0.0+git.${raw}${dirty}"
fi

version="${version//_/\.}"
printf '%s\n' "$version"
