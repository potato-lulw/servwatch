#!/bin/sh
# Builds dist/servwatch_*.deb for servers and dist/servwatch-tray_*.deb for your desktop.
# Usage: scripts/build.sh [amd64|arm64]
set -eu
cd "$(dirname "$0")/.."

version=${VERSION:-0.1.0}
architecture=${1:-amd64}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p dist

build_binary() {
    CGO_ENABLED=0 GOOS=linux GOARCH="$architecture" go build -trimpath -ldflags="-s -w" -o "$1" "$2"
}

write_control() {
    mkdir -p "$2/DEBIAN"
    sed -e "s/VERSION/$version/" -e "s/ARCHITECTURE/$architecture/" "$1" > "$2/DEBIAN/control"
}

agent="$work/agent"
write_control packaging/agent/control "$agent"
for script in postinst prerm postrm; do
    install -m 755 "packaging/agent/$script" "$agent/DEBIAN/$script"
done
build_binary "$agent/usr/bin/servwatch" ./cmd/servwatch
install -D -m 644 packaging/agent/servwatch.service "$agent/usr/lib/systemd/system/servwatch.service"

tray="$work/tray"
write_control packaging/tray/control "$tray"
build_binary "$tray/usr/bin/servwatch-tray" ./cmd/servwatch-tray
install -D -m 644 packaging/tray/servwatch-tray.desktop "$tray/usr/share/applications/servwatch-tray.desktop"

chmod -R go-w "$agent" "$tray"
# xz can be opened by older servers too.
dpkg-deb -Zxz --root-owner-group --build "$agent" "dist/servwatch_${version}_${architecture}.deb"
dpkg-deb --root-owner-group --build "$tray" "dist/servwatch-tray_${version}_${architecture}.deb"
