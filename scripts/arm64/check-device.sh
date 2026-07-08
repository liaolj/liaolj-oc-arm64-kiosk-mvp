#!/usr/bin/env bash
set -euo pipefail

failures=0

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

check "systemd default target is multi-user.target" bash -c '[ "$(systemctl get-default)" = "multi-user.target" ]'
check "orangecore-edge.service is installed" systemctl cat orangecore-edge.service
check "orangecore-kiosk.service is installed" systemctl cat orangecore-kiosk.service
check "xinit is available" command -v xinit
check "xset is available" command -v xset
check "chromium or chromium-browser is available" bash -c 'command -v chromium || command -v chromium-browser'
check "kiosk user exists" id kiosk
check "orangecore user exists" id orangecore
check "kiosk browser script exists" test -x /usr/local/bin/orangecore-kiosk-browser.sh
check "edge binary exists" test -x /opt/orangecore/bin/orangecore-edge

if systemctl is-active --quiet orangecore-edge.service; then
  printf 'OK   orangecore-edge.service active\n'
else
  printf 'WARN orangecore-edge.service not active yet\n'
fi

if curl -fsS http://127.0.0.1:8080/api/health >/dev/null 2>&1; then
  printf 'OK   /api/health reachable\n'
else
  printf 'WARN /api/health not reachable yet\n'
fi

if [ "$failures" -gt 0 ]; then
  echo "Device check finished with $failures failure(s)."
  exit 1
fi

echo "Device check finished. Hard failures: 0"
