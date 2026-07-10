#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PACKAGE_VERSION="${ORANGECORE_PACKAGE_VERSION:-$(node -p "require('$REPO_ROOT/package.json').version")}"
ARCHIVE_NAME="orangecore-arm64-kiosk-mvp-linux-arm64-v$PACKAGE_VERSION.tar.gz"
DEB_NAME="orangecore-arm64-kiosk-mvp_${PACKAGE_VERSION}_arm64.deb"
CHECKSUM_PATH="$REPO_ROOT/dist/orangecore-arm64-kiosk-mvp-linux-arm64-v$PACKAGE_VERSION.sha256"

cd "$REPO_ROOT/dist"

for package_file in "$ARCHIVE_NAME" "$DEB_NAME"; do
  if [ ! -f "$package_file" ]; then
    echo "ERROR: Package file not found: $REPO_ROOT/dist/$package_file" >&2
    exit 1
  fi
done

if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$ARCHIVE_NAME" "$DEB_NAME" > "$CHECKSUM_PATH"
else
  shasum -a 256 "$ARCHIVE_NAME" "$DEB_NAME" > "$CHECKSUM_PATH"
fi

echo "Created $CHECKSUM_PATH"
