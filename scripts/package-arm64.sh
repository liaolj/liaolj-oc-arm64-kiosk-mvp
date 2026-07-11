#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PACKAGE_ROOT="$REPO_ROOT/dist/orangecore-arm64-kiosk-mvp"
EDGE_BINARY="$REPO_ROOT/dist/orangecore-edge-linux-arm64"
WEB_DIST="$REPO_ROOT/apps/web/dist"
PACKAGE_VERSION="${ORANGECORE_PACKAGE_VERSION:-$(node -p "require('$REPO_ROOT/package.json').version")}"
PACKAGE_NAME="orangecore-arm64-kiosk-mvp-linux-arm64-v$PACKAGE_VERSION"
ARCHIVE_PATH="$REPO_ROOT/dist/$PACKAGE_NAME.tar.gz"

if [ -z "$PACKAGE_VERSION" ]; then
  echo "ERROR: Package version is empty." >&2
  exit 1
fi

if [ ! -x "$EDGE_BINARY" ]; then
  echo "ERROR: linux/arm64 Edge binary not found: $EDGE_BINARY" >&2
  echo "Run: npm run build:edge:arm64" >&2
  exit 1
fi

if [ ! -f "$WEB_DIST/index.html" ]; then
  echo "ERROR: Web dist not found: $WEB_DIST/index.html" >&2
  echo "Run: npm run build:web" >&2
  exit 1
fi

rm -rf "$PACKAGE_ROOT"
mkdir -p "$PACKAGE_ROOT/bin" "$PACKAGE_ROOT/web" "$PACKAGE_ROOT/config" "$PACKAGE_ROOT/scripts"

install -m 0755 "$EDGE_BINARY" "$PACKAGE_ROOT/bin/orangecore-edge"
cp -R "$WEB_DIST/." "$PACKAGE_ROOT/web/"
cp "$REPO_ROOT/config/device.example.yaml" "$PACKAGE_ROOT/config/device.example.yaml"
cp "$REPO_ROOT/config/io.env.example" "$PACKAGE_ROOT/config/io.env.example"
cp -R "$REPO_ROOT/deploy" "$PACKAGE_ROOT/deploy"
cp -R "$REPO_ROOT/scripts/arm64" "$PACKAGE_ROOT/scripts/arm64"
cp -R "$REPO_ROOT/docs" "$PACKAGE_ROOT/docs"
cp "$REPO_ROOT/README.md" "$REPO_ROOT/AGENTS.md" "$REPO_ROOT/package.json" "$PACKAGE_ROOT/"
if [ -f "$REPO_ROOT/package-lock.json" ]; then
  cp "$REPO_ROOT/package-lock.json" "$PACKAGE_ROOT/package-lock.json"
fi

COPYFILE_DISABLE=1 tar --no-xattrs -czf "$ARCHIVE_PATH" -C "$REPO_ROOT/dist" orangecore-arm64-kiosk-mvp
echo "Created $ARCHIVE_PATH"
