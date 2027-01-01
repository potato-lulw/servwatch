#!/bin/sh
# Installs the latest release of servwatch.
# Usage: install.sh server    on each server you want to watch
#        install.sh desktop   on your own Ubuntu computer
set -eu

downloads=https://github.com/potato-lulw/servwatch/releases/latest/download
architecture=$(dpkg --print-architecture)

case "${1:-}" in
    server) package=servwatch ;;
    desktop) package=servwatch-tray ;;
    *)
        echo "Usage: install.sh server|desktop"
        exit 1
        ;;
esac

if [ "$(id -u)" -ne 0 ]; then
    echo "Please run this with sudo."
    exit 1
fi

folder=$(mktemp -d)
trap 'rm -rf "$folder"' EXIT
chmod 755 "$folder"

file="$folder/$package.deb"
curl -fsSL -o "$file" "$downloads/${package}_${architecture}.deb"

if [ "$package" = servwatch ]; then
    # dpkg installs only this package. apt could also restart other services on a server.
    dpkg -i "$file"
    echo "Now run: sudo servwatch setup"
else
    apt-get install -y "$file"
    echo "Done. Open servwatch from your applications."
fi
