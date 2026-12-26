#!/bin/bash
# Usage: ./flash.sh FILE.bin          write the firmware to the scope
#        ./flash.sh --check FILE.bin  check the file and the scope only
set -euo pipefail
mode=-w
[ "${1:-}" = --check ] && { mode=; shift; }
[ $# -eq 1 ] && [ -f "$1" ] || { sed -n '2,3s/^# //p' "$0"; exit 1; }
[ "$(uname)" = Darwin ] || { echo "This script is for macOS only."; exit 1; }
xcode-select -p >/dev/null 2>&1 || { echo "Install the Command Line Tools first: xcode-select --install"; exit 1; }
dir=$(cd "$(dirname "$0")" && pwd)
file=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
cc -O2 -o "$dir/nomount" "$dir/nomount.c" -framework CoreFoundation -framework DiskArbitration
if [ -z "$mode" ]; then exec /usr/bin/python3 "$dir/flash.py" "$file"; fi
echo "Charge the scope, unplug the probe, keep a stock BIN for recovery."
echo "Switch the scope off and unplug USB before you continue."
exec sudo /usr/bin/python3 "$dir/flash.py" "$file" -w
