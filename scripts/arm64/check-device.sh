#!/usr/bin/env bash
set -euo pipefail

failures=0
warnings=0

check() {
  local label="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    printf 'OK   %s\n' "$label"
  else
    printf 'FAIL %s\n' "$label"
    failures=$((failures + 1))
  fi
}

warn_check() {
  local label="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    printf 'OK   %s\n' "$label"
  else
    printf 'WARN %s\n' "$label"
    warnings=$((warnings + 1))
  fi
}

echo "OrangeCore device check:"
echo "  arch: $(uname -m)"
echo "  default target: $(systemctl get-default 2>/dev/null || echo unknown)"

check "systemd default target is multi-user.target" bash -c '[ "$(systemctl get-default)" = "multi-user.target" ]'
check "orangecore-edge.service is installed" systemctl cat orangecore-edge.service
check "orangecore-kiosk.service is installed" systemctl cat orangecore-kiosk.service
check "orangecore-edge.service active" systemctl is-active --quiet orangecore-edge.service
check "orangecore-kiosk.service active" systemctl is-active --quiet orangecore-kiosk.service
check "xinit is available" command -v xinit
check "xset is available" command -v xset
check "chromium or chromium-browser is available" bash -c 'command -v chromium || command -v chromium-browser'
check "kiosk user exists" id kiosk
check "orangecore user exists" id orangecore
check "kiosk user is not uid 0" bash -c '[ "$(id -u kiosk)" -ne 0 ]'
check "kiosk browser script exists" test -x /usr/local/bin/orangecore-kiosk-browser.sh
check "edge binary exists" test -x /opt/orangecore/bin/orangecore-edge
check "web index exists" test -f /opt/orangecore/web/index.html
check "edge service binds local health endpoint" curl -fsS http://127.0.0.1:8080/api/health
check "device status endpoint reachable" curl -fsS http://127.0.0.1:8080/api/device/status
warn_check "display-manager.service is inactive or absent" bash -c '! systemctl is-active --quiet display-manager.service'
warn_check "kiosk user has video group" bash -c 'id -nG kiosk | grep -qw video'
warn_check "kiosk user has input group" bash -c 'id -nG kiosk | grep -qw input'
warn_check "kiosk user has render group" bash -c 'id -nG kiosk | grep -qw render'
warn_check "DRI device nodes are visible" test -e /dev/dri
warn_check "input device nodes are visible" test -e /dev/input

if curl -fsS http://127.0.0.1:8080/api/health 2>/dev/null | grep -q '"status"[[:space:]]*:[[:space:]]*"ok"'; then
  printf 'OK   /api/health status ok\n'
else
  printf 'FAIL /api/health status ok\n'
  failures=$((failures + 1))
fi

if [ "$failures" -gt 0 ]; then
  echo "Device check finished with $failures failure(s) and $warnings warning(s)."
  exit 1
fi

echo "Device check finished. Hard failures: 0, warnings: $warnings"
echo "For a shareable acceptance record, run: sudo bash scripts/arm64/collect-acceptance-evidence.sh"
