#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="${ROOT_DIR}/dist"
LOCAL_BIN="${LOCAL_BIN:-${HOME}/.local/bin}"

"${ROOT_DIR}/scripts/build.sh"

mkdir -p "${LOCAL_BIN}"

echo "Deploying binaries to ${LOCAL_BIN}..."
for bin in "${DIST_DIR}"/*; do
  [ -f "${bin}" ] || continue
  name="$(basename "${bin}")"
  install -m 755 "${bin}" "${LOCAL_BIN}/${name}"
  echo "  -> ${LOCAL_BIN}/${name}"
done

case ":${PATH}:" in
  *":${LOCAL_BIN}:"*) ;;
  *)
    echo ""
    echo "WARNING: ${LOCAL_BIN} is not in your PATH."
    echo "Add this line to your shell profile (~/.bashrc or ~/.zshrc):"
    echo "  export PATH=\"${LOCAL_BIN}:\$PATH\""
    ;;
esac

echo "Deploy complete."
