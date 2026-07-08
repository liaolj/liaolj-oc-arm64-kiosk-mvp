#!/usr/bin/env bash
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo bash scripts/arm64/install-device-deps.sh" >&2
  exit 1
fi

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

if apt-cache show chromium >/dev/null 2>&1; then
  apt-get install -y --no-install-recommends chromium
elif apt-cache show chromium-browser >/dev/null 2>&1; then
  apt-get install -y --no-install-recommends chromium-browser
else
  echo "WARN: chromium package not found. Please install Chromium manually for this OS image." >&2
fi

echo "Device dependencies installed."
