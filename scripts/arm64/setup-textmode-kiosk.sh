#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo bash scripts/arm64/setup-textmode-kiosk.sh" >&2
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP_ROOT="/opt/orangecore"

find_first_file() {
  local candidate
  for candidate in "$@"; do
    if [ -f "$candidate" ]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  return 1
}

find_first_web_dist() {
  local candidate
  for candidate in "$@"; do
    if [ -f "$candidate/index.html" ]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  return 1
}

EDGE_BINARY="$(find_first_file \
  "$REPO_ROOT/bin/orangecore-edge" \
  "$REPO_ROOT/dist/orangecore-edge-linux-arm64" \
  || true)"

WEB_DIST="$(find_first_web_dist \
  "$REPO_ROOT/web" \
  "$REPO_ROOT/apps/web/dist" \
  || true)"

if [ -z "$EDGE_BINARY" ]; then
  echo "ERROR: Edge binary not found." >&2
  echo "Expected one of:" >&2
  echo "  $REPO_ROOT/bin/orangecore-edge" >&2
  echo "  $REPO_ROOT/dist/orangecore-edge-linux-arm64" >&2
  exit 1
fi

if [ -z "$WEB_DIST" ]; then
  echo "ERROR: Web dist not found." >&2
  echo "Expected index.html in one of:" >&2
  echo "  $REPO_ROOT/web" >&2
  echo "  $REPO_ROOT/apps/web/dist" >&2
  exit 1
fi

mkdir -p "$APP_ROOT/bin" "$APP_ROOT/web" "$APP_ROOT/config" "$APP_ROOT/docs"

if ! id orangecore >/dev/null 2>&1; then
  useradd --system --home-dir "$APP_ROOT" --shell /usr/sbin/nologin orangecore
fi

if ! id kiosk >/dev/null 2>&1; then
  useradd -m -s /bin/bash kiosk
fi

usermod -aG video,render,input,audio kiosk || true

install -m 0755 "$EDGE_BINARY" "$APP_ROOT/bin/orangecore-edge"

rm -rf "$APP_ROOT/web"
mkdir -p "$APP_ROOT/web"
cp -R "$WEB_DIST/." "$APP_ROOT/web/"

cp "$REPO_ROOT/config/device.example.yaml" "$APP_ROOT/config/device.yaml"
cp -R "$REPO_ROOT/docs/." "$APP_ROOT/docs/" 2>/dev/null || true
install -m 0755 "$REPO_ROOT/deploy/scripts/orangecore-kiosk-browser.sh" /usr/local/bin/orangecore-kiosk-browser.sh
install -m 0644 "$REPO_ROOT/deploy/systemd/orangecore-edge.service" /etc/systemd/system/orangecore-edge.service
install -m 0644 "$REPO_ROOT/deploy/systemd/orangecore-kiosk.service" /etc/systemd/system/orangecore-kiosk.service

chown -R orangecore:orangecore "$APP_ROOT"
chown -R kiosk:kiosk /home/kiosk

systemctl daemon-reload
systemctl disable --now display-manager.service 2>/dev/null || true
systemctl set-default multi-user.target
systemctl enable orangecore-edge.service
systemctl enable orangecore-kiosk.service
systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target 2>/dev/null || true

echo "TextMode Kiosk configured. Reboot to validate: sudo reboot"
