#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EDGE_BINARY="$REPO_ROOT/dist/orangecore-edge-linux-arm64"
WEB_DIST="$REPO_ROOT/apps/web/dist"
PACKAGE_VERSION="${ORANGECORE_PACKAGE_VERSION:-$(node -p "require('$REPO_ROOT/package.json').version")}"
PACKAGE_ID="orangecore-arm64-kiosk-mvp"
PACKAGE_ROOT="$REPO_ROOT/dist/deb-root"
DEB_PATH="$REPO_ROOT/dist/${PACKAGE_ID}_${PACKAGE_VERSION}_arm64.deb"

if ! command -v dpkg-deb >/dev/null 2>&1; then
  if command -v docker >/dev/null 2>&1; then
    echo "dpkg-deb not found; building with the Ubuntu 24.04 container."
    exec docker run --rm \
      --user "$(id -u):$(id -g)" \
      -e "ORANGECORE_PACKAGE_VERSION=$PACKAGE_VERSION" \
      -v "$REPO_ROOT:/workspace" \
      -w /workspace \
      ubuntu:24.04 \
      bash scripts/package-deb-arm64.sh
  fi

  echo "ERROR: dpkg-deb is required. Install it or make Docker available." >&2
  exit 1
fi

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
mkdir -p \
  "$PACKAGE_ROOT/DEBIAN" \
  "$PACKAGE_ROOT/lib/systemd/system" \
  "$PACKAGE_ROOT/opt/orangecore/bin" \
  "$PACKAGE_ROOT/opt/orangecore/config" \
  "$PACKAGE_ROOT/opt/orangecore/docs" \
  "$PACKAGE_ROOT/opt/orangecore/web" \
  "$PACKAGE_ROOT/usr/local/bin" \
  "$PACKAGE_ROOT/usr/sbin" \
  "$PACKAGE_ROOT/var/lib/orangecore-kiosk"

install -m 0755 "$EDGE_BINARY" "$PACKAGE_ROOT/opt/orangecore/bin/orangecore-edge"
printf '%s\n' "$PACKAGE_VERSION" > "$PACKAGE_ROOT/opt/orangecore/VERSION"
cp -R "$WEB_DIST/." "$PACKAGE_ROOT/opt/orangecore/web/"
install -m 0644 "$REPO_ROOT/config/device.example.yaml" "$PACKAGE_ROOT/opt/orangecore/config/device.example.yaml"
install -m 0644 "$REPO_ROOT/config/io.env.example" "$PACKAGE_ROOT/opt/orangecore/config/io.env.example"
cp -R "$REPO_ROOT/docs/." "$PACKAGE_ROOT/opt/orangecore/docs/"
install -m 0644 "$REPO_ROOT/README.md" "$PACKAGE_ROOT/opt/orangecore/docs/README.md"
install -m 0755 "$REPO_ROOT/deploy/scripts/orangecore-kiosk-browser.sh" "$PACKAGE_ROOT/usr/local/bin/orangecore-kiosk-browser.sh"
install -m 0755 "$REPO_ROOT/scripts/arm64/check-device.sh" "$PACKAGE_ROOT/usr/sbin/orangecore-kiosk-check"
install -m 0755 "$REPO_ROOT/scripts/arm64/collect-acceptance-evidence.sh" "$PACKAGE_ROOT/usr/sbin/orangecore-kiosk-collect-evidence"
install -m 0644 "$REPO_ROOT/deploy/systemd/orangecore-edge.service" "$PACKAGE_ROOT/lib/systemd/system/orangecore-edge.service"
install -m 0644 "$REPO_ROOT/deploy/systemd/orangecore-kiosk.service" "$PACKAGE_ROOT/lib/systemd/system/orangecore-kiosk.service"

cat > "$PACKAGE_ROOT/DEBIAN/control" <<EOF
Package: $PACKAGE_ID
Version: $PACKAGE_VERSION
Section: misc
Priority: optional
Architecture: arm64
Maintainer: OrangeCore <opensource@orangecore.local>
Depends: adduser, ca-certificates, curl, dbus-x11, fonts-noto-cjk, systemd, unclutter, x11-xserver-utils, xinit, xserver-xorg
Recommends: chromium-browser | chromium
Description: OrangeCore ARM64 text-mode Chromium kiosk
 Installs the OrangeCore Edge service, kiosk web application, systemd units,
 BL237 N2161 IO control UI, and device verification tools for ARM64 systems.
EOF

install -m 0755 "$REPO_ROOT/packaging/debian/postinst" "$PACKAGE_ROOT/DEBIAN/postinst"
install -m 0755 "$REPO_ROOT/packaging/debian/prerm" "$PACKAGE_ROOT/DEBIAN/prerm"
install -m 0755 "$REPO_ROOT/packaging/debian/postrm" "$PACKAGE_ROOT/DEBIAN/postrm"

dpkg-deb --build --root-owner-group "$PACKAGE_ROOT" "$DEB_PATH"
echo "Created $DEB_PATH"
