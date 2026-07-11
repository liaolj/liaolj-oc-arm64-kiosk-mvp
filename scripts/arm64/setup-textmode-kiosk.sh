#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo bash scripts/arm64/setup-textmode-kiosk.sh" >&2
  exit 1
fi

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
APP_ROOT="/opt/orangecore"
ALLOW_MISSING_WEB=0

usage() {
  cat <<'EOF'
Usage: sudo bash scripts/arm64/setup-textmode-kiosk.sh [--diagnostic-allow-missing-web]

Production mode is the default. It requires:
  - bin/orangecore-edge or dist/orangecore-edge-linux-arm64
  - web/index.html or apps/web/dist/index.html

Options:
  --diagnostic-allow-missing-web
      Install the Edge binary even when Web dist is missing. The Edge service
      will show its built-in diagnostic page. This is for troubleshooting only.
  -h, --help
      Show this help.
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --diagnostic-allow-missing-web)
      ALLOW_MISSING_WEB=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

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

echo "OrangeCore setup preflight:"
echo "  repo root: $REPO_ROOT"
echo "  app root:  $APP_ROOT"
echo "  arch:      $(uname -m)"
echo "  default target before change: $(systemctl get-default 2>/dev/null || echo unknown)"
if systemctl cat display-manager.service >/dev/null 2>&1; then
  echo "  display-manager before change: $(systemctl is-enabled display-manager.service 2>/dev/null || echo unknown) / $(systemctl is-active display-manager.service 2>/dev/null || echo inactive)"
else
  echo "  display-manager before change: not installed"
fi

if [ -z "$EDGE_BINARY" ]; then
  echo "ERROR: Edge binary not found." >&2
  echo "Expected one of:" >&2
  echo "  $REPO_ROOT/bin/orangecore-edge" >&2
  echo "  $REPO_ROOT/dist/orangecore-edge-linux-arm64" >&2
  exit 1
fi

if [ -z "$WEB_DIST" ]; then
  if [ "$ALLOW_MISSING_WEB" -eq 1 ]; then
    echo "WARN: Web dist not found; continuing in explicit diagnostic mode." >&2
  else
    echo "ERROR: Web dist not found." >&2
    echo "Expected index.html in one of:" >&2
    echo "  $REPO_ROOT/web" >&2
    echo "  $REPO_ROOT/apps/web/dist" >&2
    echo "Production setup refuses to enable services without Web artifacts." >&2
    echo "For diagnostics only, rerun with: --diagnostic-allow-missing-web" >&2
    exit 1
  fi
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
if [ -n "$WEB_DIST" ]; then
  cp -R "$WEB_DIST/." "$APP_ROOT/web/"
fi

cp "$REPO_ROOT/config/device.example.yaml" "$APP_ROOT/config/device.yaml"
if [ -f "$REPO_ROOT/config/io.env.example" ]; then
  install -m 0644 "$REPO_ROOT/config/io.env.example" "$APP_ROOT/config/io.env.example"
fi
cp -R "$REPO_ROOT/docs/." "$APP_ROOT/docs/" 2>/dev/null || true
{
  echo "installedAt=$(date -Is)"
  echo "sourceRoot=$REPO_ROOT"
  echo "edgeBinary=$EDGE_BINARY"
  echo "webDist=${WEB_DIST:-missing-diagnostic-mode}"
  echo "machine=$(uname -a)"
  echo "defaultTargetBefore=$(systemctl get-default 2>/dev/null || echo unknown)"
  echo "displayManagerEnabledBefore=$(systemctl is-enabled display-manager.service 2>/dev/null || echo unavailable)"
  echo "displayManagerActiveBefore=$(systemctl is-active display-manager.service 2>/dev/null || echo inactive)"
} > "$APP_ROOT/docs/install-state.txt"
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
