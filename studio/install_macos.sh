#!/bin/bash
# Usage: ./install_macos.sh          install the app from downloads/
#        ./install_macos.sh --build  build it from source first
set -euo pipefail
cd "$(dirname "$0")"
name="DSO-510 Studio.app"
zip=../downloads/DSO510_Studio_macOS.zip
dest="${APPDIR:-/Applications}"
[ "$(uname)" = Darwin ] || { echo "This script is for macOS only."; exit 1; }
if pgrep -xq DSO510_Studio; then echo "Quit DSO-510 Studio first."; exit 1; fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
case "${1:-}" in
  --build) ./build_macos.sh; ditto "dist/$name" "$tmp/$name" ;;
  "") (cd ../downloads && shasum -a 256 -c DSO510_Studio_macOS.zip.sha256); ditto -x -k "$zip" "$tmp" ;;
  *) sed -n '2,3s/^# //p' "$0"; exit 1 ;;
esac
codesign --verify --strict "$tmp/$name"
rm -rf "${dest:?}/$name"
ditto "$tmp/$name" "$dest/$name"
echo "Installed: $dest/$name"
