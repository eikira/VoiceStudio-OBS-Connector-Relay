#!/bin/bash
# Builds the relay from source and assembles the download zips into ./dist
#   bash build.sh            all three systems
#   bash build.sh windows    one system only (also: mac, linux)
# Needs: Go 1.24+ and zip (or 7-Zip, `7z`, where there is no zip, e.g. a Windows machine). No other tools or downloads.
set -e
cd "$(dirname "$0")"
WHICH=${1:-all}
case "$WHICH" in all|windows|mac|linux) ;; *) echo "usage: bash build.sh [all|windows|mac|linux]"; exit 2;; esac
want() { [ "$WHICH" = all ] || [ "$WHICH" = "$1" ]; }
mkzip() { # mkzip <zip file> <folder inside dir>   (run from the directory that holds the folder)
  if command -v zip >/dev/null 2>&1; then zip -qr "$1" "$2"; else 7z a -tzip -bso0 -bsp0 "$1" "$2"; fi
}
VER=$(grep -o 'const version = "[^"]*"' main.go | cut -d'"' -f2)
NAME=VoiceStudio-OBS-Connector-Relay
LD="-s -w"
rm -rf dist; mkdir -p dist
build() { GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "$4 $LD" -o "$3" .; }

if want windows; then
W=dist/win/$NAME; mkdir -p $W
build windows amd64 $W/$NAME.exe "-H windowsgui"
build windows 386   $W/$NAME-32bit.exe "-H windowsgui"
cp packaging/windows/README.txt $W/; cp packaging/windows/Stop-Relay.vbs "$W/Stop Relay.vbs"; cp packaging/settings.txt $W/
fi

if want mac; then
M=dist/mac/$NAME; mkdir -p $M
build darwin amd64 $M/$NAME-mac-intel ""
build darwin arm64 $M/$NAME-mac-apple-silicon ""
cp packaging/macos/* $M/; cp packaging/settings.txt $M/
fi

if want linux; then
L=dist/linux/$NAME; mkdir -p $L
build linux amd64 $L/$NAME-linux-x64 ""
build linux arm64 $L/$NAME-linux-arm64 ""
cp packaging/linux/* $L/; cp packaging/settings.txt $L/
fi

for d in dist/win/$NAME dist/mac/$NAME dist/linux/$NAME; do [ -d "$d" ] && cp CHANGELOG.md LICENSE THIRD-PARTY-NOTICES.txt $d/; done
# The folder inside every zip has the same name for every version (no version number), so an update can simply replace it.
if want windows; then (cd dist/win && mkzip ../$NAME-$VER-Windows.zip $NAME); fi
if want mac; then (cd dist/mac && mkzip ../$NAME-$VER-macOS.zip $NAME); fi
if want linux; then (cd dist/linux && mkzip ../$NAME-$VER-Linux.zip $NAME); fi
ls -la dist/*.zip
