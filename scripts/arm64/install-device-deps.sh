#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo bash scripts/arm64/install-device-deps.sh" >&2
  exit 1
fi

if ! command -v apt-get >/dev/null 2>&1; then
  echo "ERROR: This helper currently supports Debian/Ubuntu/Rockchip/Armbian systems with apt-get." >&2
  exit 1
fi

echo "OrangeCore dependency preflight:"
echo "  arch: $(uname -m)"
echo "  os:   $(. /etc/os-release 2>/dev/null && echo "${PRETTY_NAME:-unknown}" || echo unknown)"

apt-get update
apt-get install -y --no-install-recommends \
  ca-certificates \
  curl \
  dbus-x11 \
  fonts-noto-cjk \
  unclutter \
  x11-xserver-utils \
  xinit \
  xserver-xorg

if apt-cache show chromium 2>/dev/null | grep -q '^Package: chromium$'; then
  apt-get install -y --no-install-recommends chromium
elif apt-cache show chromium-browser 2>/dev/null | grep -q '^Package: chromium-browser$'; then
  apt-get install -y --no-install-recommends chromium-browser
else
  echo "WARN: chromium package not found. Please install Chromium manually for this OS image." >&2
  echo "      Verify with: command -v chromium || command -v chromium-browser" >&2
fi

if ! command -v xinit >/dev/null 2>&1; then
  echo "ERROR: xinit was not installed correctly." >&2
  exit 1
fi

if ! command -v chromium >/dev/null 2>&1 && ! command -v chromium-browser >/dev/null 2>&1; then
  echo "WARN: Chromium is still not available. Kiosk service cannot start until it is installed." >&2
fi

echo "Device dependencies installed. Run setup-textmode-kiosk.sh only after build artifacts are present."
