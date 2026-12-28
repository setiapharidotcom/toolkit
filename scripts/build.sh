#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="${ROOT_DIR}/dist"

mkdir -p "${DIST_DIR}"

echo "Building binaries into ${DIST_DIR}..."
for dir in "${ROOT_DIR}"/cmd/*/; do
  name="$(basename "${dir}")"
  echo "  -> ${name}"
  go build -trimpath -ldflags="-s -w" -o "${DIST_DIR}/${name}" "./cmd/${name}"
done

echo "Build complete."
