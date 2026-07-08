#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo bash scripts/arm64/setup-textmode-kiosk.sh" >&2
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP_ROOT="/opt/orangecore"

mkdir -p "$APP_ROOT/bin" "$APP_ROOT/web" "$APP_ROOT/config" "$APP_ROOT/docs"

if ! id orangecore >/dev/null 2>&1; then
  useradd --system --home-dir "$APP_ROOT" --shell /usr/sbin/nologin orangecore
fi

if ! id kiosk >/dev/null 2>&1; then
  useradd -m -s /bin/bash kiosk
fi

usermod -aG video,render,input,audio kiosk || true

if [ -f "$REPO_ROOT/dist/orangecore-edge-linux-arm64" ]; then
  install -m 0755 "$REPO_ROOT/dist/orangecore-edge-linux-arm64" "$APP_ROOT/bin/orangecore-edge"
else
  echo "WARN: dist/orangecore-edge-linux-arm64 not found. Build or copy it before enabling production service." >&2
fi

if [ -d "$REPO_ROOT/apps/web/dist" ]; then
  rm -rf "$APP_ROOT/web"
  mkdir -p "$APP_ROOT/web"
  cp -R "$REPO_ROOT/apps/web/dist/." "$APP_ROOT/web/"
else
  echo "WARN: apps/web/dist not found. Run npm run build:web before production validation." >&2
fi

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
