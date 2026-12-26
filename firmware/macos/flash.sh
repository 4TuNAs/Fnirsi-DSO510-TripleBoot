#!/bin/bash
# Usage: ./flash.sh [--check] [--stock-version X.Y.Z] [--accept-calibration-risk] FILE.bin
#   --check                    check the file and the scope, write nothing
#   --stock-version X.Y.Z      version read in About on the scope; asked for if omitted
#   --accept-calibration-risk  the owner agreed to put V2.0.5 on a V1.0.x scope
# Agents: ask the owner for the version, never guess it. See docs/install.md.
set -euo pipefail
usage() { sed -n '2,6s/^# //p' "$0"; exit 2; }
file= mode=-w args=()
while [ $# -gt 0 ]; do
  case $1 in
    --check) mode= ;;
    --stock-version) [ $# -ge 2 ] || usage; args+=("$1" "$2"); shift ;;
    --accept-calibration-risk) args+=("$1") ;;
    -*) usage ;;
    *) [ -z "$file" ] || usage; file=$1 ;;
  esac
  shift
done
[ -f "$file" ] || usage
[ "$(uname)" = Darwin ] || { echo "This script is for macOS only."; exit 1; }
xcode-select -p >/dev/null 2>&1 || { echo "Install the Command Line Tools first: xcode-select --install"; exit 1; }
dir=$(cd "$(dirname "$0")" && pwd)
cc -O2 -o "$dir/nomount" "$dir/nomount.c" -framework CoreFoundation -framework DiskArbitration
if [ -n "$mode" ]; then
  echo "Charge the scope, unplug the probe, keep a stock BIN for recovery."
  echo "Switch the scope off and unplug USB before you continue."
fi
exec /usr/bin/python3 "$dir/flash.py" "$file" $mode ${args[@]+"${args[@]}"}
