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

check_io_transport() {
  local status
  status="$(curl -fsS http://127.0.0.1:8080/api/io/status)" || return 1

  printf '%s\n' "$status" | grep -Eq '"kind"[[:space:]]*:[[:space:]]*"sysv-shm"' &&
    printf '%s\n' "$status" | grep -Eq '"state"[[:space:]]*:[[:space:]]*"ready"' &&
    printf '%s\n' "$status" | grep -Eq '"name"[[:space:]]*:[[:space:]]*"N2161"' &&
    printf '%s\n' "$status" | grep -Eq '"state"[[:space:]]*:[[:space:]]*"work"' &&
    printf '%s\n' "$status" | grep -Eq '"feedback"[[:space:]]*:[[:space:]]*"command_only"' &&
    ! printf '%s\n' "$status" | grep -Fq '"commandValue":null'
}

check_io_writes_disabled() {
  local status
  status="$(curl -fsS http://127.0.0.1:8080/api/io/status)" || return 1
  printf '%s\n' "$status" | grep -Eq '"enabled"[[:space:]]*:[[:space:]]*false'
}

echo "OrangeCore device check:"
echo "  arch: $(uname -m)"
echo "  default target: $(systemctl get-default 2>/dev/null || echo unknown)"

check "systemd default target is multi-user.target" bash -c '[ "$(systemctl get-default)" = "multi-user.target" ]'
check "orangecore-edge.service is installed" systemctl cat orangecore-edge.service
check "orangecore-kiosk.service is installed" systemctl cat orangecore-kiosk.service
check "orangecore-edge.service active" systemctl is-active --quiet orangecore-edge.service
check "orangecore-kiosk.service active" systemctl is-active --quiet orangecore-kiosk.service
check "getty@tty1.service is inactive while kiosk runs" bash -c '! systemctl is-active --quiet getty@tty1.service'
check "xinit is available" command -v xinit
check "xset is available" command -v xset
check "chromium or chromium-browser is available" bash -c 'command -v chromium || command -v chromium-browser'
check "kiosk user exists" id kiosk
check "orangecore user exists" id orangecore
check "kiosk user is not uid 0" bash -c '[ "$(id -u kiosk)" -ne 0 ]'
check "kiosk browser script exists" test -x /usr/local/bin/orangecore-kiosk-browser.sh
check "edge binary exists" test -x /opt/orangecore/bin/orangecore-edge
check "web index exists" test -f /opt/orangecore/web/index.html
check "IO disabled configuration example exists" test -f /opt/orangecore/config/io.env.example
check "edge service binds local health endpoint" curl -fsS http://127.0.0.1:8080/api/health
check "device status endpoint reachable" curl -fsS http://127.0.0.1:8080/api/device/status
check "iolibn.service is installed" systemctl cat iolibn.service
check "iolibn.service is active" systemctl is-active --quiet iolibn.service
check "edge starts after iolibn without requiring it" bash -c '
  after="$(systemctl show orangecore-edge.service -p After --value)"
  requires="$(systemctl show orangecore-edge.service -p Requires --value)"
  printf "%s\n" "$after" | grep -qw iolibn.service && ! printf "%s\n" "$requires" | grep -qw iolibn.service
'
check "edge unit does not enable a private IPC namespace" bash -c '! systemctl cat orangecore-edge.service | grep -Eq "^[[:space:]]*PrivateIPC=(true|yes|1)[[:space:]]*$"'
check "edge and iolibn share the same IPC namespace" bash -c '
  edge_pid="$(systemctl show orangecore-edge.service -p MainPID --value)"
  io_pid="$(systemctl show iolibn.service -p MainPID --value)"
  [ "$edge_pid" -gt 0 ] && [ "$io_pid" -gt 0 ] &&
  [ "$(readlink "/proc/$edge_pid/ns/ipc")" = "$(readlink "/proc/$io_pid/ns/ipc")" ]
'
check "IO status endpoint reachable" curl -fsS http://127.0.0.1:8080/api/io/status
check "IO transport is readable through the SysV ABI" check_io_transport
check "Xorg display :0 is running as kiosk" pgrep -u kiosk -f 'Xorg :0'
check "Chromium kiosk process is running as kiosk" pgrep -u kiosk -f 'chromium.*--kiosk'
check "Chromium was sized from the active X display" bash -c '
  size="$(runuser -u kiosk -- env DISPLAY=:0 XDG_RUNTIME_DIR=/run/orangecore-kiosk xrandr --current 2>/dev/null | sed -n "s/.* current \([0-9][0-9]*\) x \([0-9][0-9]*\),.*/\1,\2/p" | head -n 1)"
  [ -n "$size" ] && pgrep -u kiosk -af "chromium.*--window-size=$size" >/dev/null
'
check "X display :0 responds" runuser -u kiosk -- env DISPLAY=:0 XDG_RUNTIME_DIR=/run/orangecore-kiosk xset q
warn_check "display-manager.service is inactive or absent" bash -c '! systemctl is-active --quiet display-manager.service'
warn_check "kiosk user has video group" bash -c 'id -nG kiosk | grep -qw video'
warn_check "kiosk user has input group" bash -c 'id -nG kiosk | grep -qw input'
warn_check "kiosk user has render group" bash -c 'id -nG kiosk | grep -qw render'
warn_check "DRI device nodes are visible" test -e /dev/dri
warn_check "input device nodes are visible" test -e /dev/input

if [ ! -f /opt/orangecore/config/io.env ] || grep -Eq '^ORANGECORE_IO_ENABLED=(false|0|no|off)$' /opt/orangecore/config/io.env; then
  check "IO writes are disabled by default" check_io_writes_disabled
else
  printf 'WARN IO writes are enabled; physical load acceptance is required\n'
  warnings=$((warnings + 1))
fi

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
echo "For a shareable acceptance record, run: sudo orangecore-kiosk-collect-evidence"
