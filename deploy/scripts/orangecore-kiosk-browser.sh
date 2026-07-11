#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -eq 0 ]; then
  echo "Refusing to start Chromium as root. Run this script as the kiosk user." >&2
  exit 1
fi

export DISPLAY="${DISPLAY:-:0}"
export HOME="${HOME:-/home/kiosk}"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

KIOSK_URL="${ORANGECORE_KIOSK_URL:-http://127.0.0.1:8080}"
HEALTH_URL="${ORANGECORE_HEALTH_URL:-http://127.0.0.1:8080/api/health}"
USER_DATA_DIR="${ORANGECORE_CHROMIUM_PROFILE:-$HOME/.config/chromium-kiosk}"
HEALTH_TIMEOUT_SECONDS="${ORANGECORE_HEALTH_TIMEOUT_SECONDS:-60}"

mkdir -p "$USER_DATA_DIR" "$XDG_RUNTIME_DIR"
chmod 700 "$USER_DATA_DIR" "$XDG_RUNTIME_DIR" 2>/dev/null || true

if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required to wait for OrangeCore Edge health before starting Chromium." >&2
  exit 1
fi

deadline=$((SECONDS + HEALTH_TIMEOUT_SECONDS))
until curl -fsS --max-time 2 "$HEALTH_URL" >/dev/null; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "OrangeCore Edge health check did not become ready within ${HEALTH_TIMEOUT_SECONDS}s: $HEALTH_URL" >&2
    exit 1
  fi
  sleep 1
done

if command -v xset >/dev/null 2>&1; then
  xset s off || true
  xset s noblank || true
  xset -dpms || true
fi

if command -v unclutter >/dev/null 2>&1; then
  unclutter -idle 0.5 -root >/tmp/orangecore-unclutter.log 2>&1 &
fi

CHROME_BIN=""
for candidate in chromium chromium-browser google-chrome; do
  if command -v "$candidate" >/dev/null 2>&1; then
    CHROME_BIN="$(command -v "$candidate")"
    break
  fi
done

if [ -z "$CHROME_BIN" ]; then
  echo "No Chromium-compatible browser found. Install chromium or chromium-browser." >&2
  exit 1
fi

CHROMIUM_WINDOW_ARGS=(--window-position=0,0)
if command -v xrandr >/dev/null 2>&1; then
  WINDOW_SIZE="$(xrandr --current | sed -n 's/.* current \([0-9][0-9]*\) x \([0-9][0-9]*\),.*/\1,\2/p' | head -n 1)"
  if [ -n "$WINDOW_SIZE" ]; then
    CHROMIUM_WINDOW_ARGS+=(--window-size="$WINDOW_SIZE")
  fi
fi

exec "$CHROME_BIN" \
  --kiosk "$KIOSK_URL" \
  "${CHROMIUM_WINDOW_ARGS[@]}" \
  --user-data-dir="$USER_DATA_DIR" \
  --no-first-run \
  --disable-infobars \
  --disable-session-crashed-bubble \
  --disable-translate \
  --disable-pinch \
  --overscroll-history-navigation=0 \
  --autoplay-policy=no-user-gesture-required \
  --password-store=basic
