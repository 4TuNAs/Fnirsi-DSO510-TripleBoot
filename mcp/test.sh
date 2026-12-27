#!/bin/bash
# Tests the server against a simulated DSO-510 built from the real Open Firmware sources (Linux / WSL).
# Needs firmware/upstream with both patches applied, Go and the ziglang package from firmware/requirements.txt.
set -euo pipefail
cd "$(dirname "$0")"
F=../firmware/upstream/fw
[ -f "$F/core/remote.c" ] || { echo "Prepare firmware/upstream first: see README.md"; exit 1; }
# clang, not gcc: stream_poll() relies on arguments being evaluated from left to right
python3 -m ziglang cc -O2 -I$F/app -I$F/core -I$F/common -I$F/storage sim/sim.c $F/app/stream.c $F/core/*.c -lm -o sim/sim
go vet . && go test -count=1 .
