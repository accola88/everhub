#!/bin/sh
# Builds and starts the LCD dev harness on 127.0.0.1:27011 (foreground, stop with Ctrl+C).
#   ./run.sh                     fresh copy of the repository's database/lcd, then serve
#   KEEP=1 ./run.sh              keep the data directory of the previous run (uploads and saved layouts survive)
#   BUILD_ONLY=1 ./run.sh        only build ./lcdharness
#   LISTEN=127.0.0.1:27012 DATA=data2 ./run.sh   second instance on another port with its own data directory
#   ./run.sh -upstream off       fixed placeholder sensor values instead of live ones
#   ./run.sh -upstream http://127.0.0.1:27003    (default) read live values from the installed service, GET only
set -e
HERE=$(cd "$(dirname "$0")" && pwd)
REPO=${OLH_REPO:-$(cd "$HERE/../../../.." && pwd)}
# Go toolchain: GO_BIN, else ~/.cache/olh-go/go/bin when present, else go from PATH
GOROOT_BIN=${GO_BIN:-$HOME/.cache/olh-go/go/bin}
LISTEN=${LISTEN:-127.0.0.1:27011}
DATA=${DATA:-data}
case "$DATA" in /*) DATA_DIR=$DATA ;; *) DATA_DIR=$HERE/$DATA ;; esac
export PATH="$GOROOT_BIN:$PATH"
export CGO_CFLAGS_ALLOW='-fno-strict-overflow'
export GOFLAGS=-mod=mod GOPROXY=off GONOSUMDB='*'

cd "$HERE"

# The server package gets one extra file (HarnessLcdHandler) through -overlay, the repository stays untouched
cat > overlay.json <<JSON
{"Replace": {"$REPO/src/server/zz_lcdharness.go": "$HERE/overlay/zz_lcdharness.go"}}
JSON
go build -overlay "$HERE/overlay.json" -o "$HERE/lcdharness.new" .
mv -f "$HERE/lcdharness.new" "$HERE/lcdharness"
[ -n "$BUILD_ONLY" ] && exit 0

# A running instance uses its data directory, do not replace it underneath
if ss -ltn 2>/dev/null | grep -q "[ :]${LISTEN##*:} "; then
  echo "$LISTEN is already in use: stop the running harness first (or use LISTEN= and DATA= for a second one)" >&2
  exit 1
fi

# Data directory: the harness runs with it as working directory, so every path the lcd package derives from the
# working directory (database/lcd, static/fonts) points at the copy
if [ -z "$KEEP" ] || [ ! -d "$DATA_DIR" ]; then
  rm -rf "$DATA_DIR"
  mkdir -p "$DATA_DIR/database" "$DATA_DIR/static/fonts" "$DATA_DIR/static/css/themes"
  cp -r "$REPO/database/lcd" "$DATA_DIR/database/lcd"
  cp "$REPO/static/fonts/teko.ttf" "$DATA_DIR/static/fonts/teko.ttf"
fi
[ -e "$DATA_DIR/web" ] || ln -s "$REPO/web" "$DATA_DIR/web"

cd "$DATA_DIR"
exec "$HERE/lcdharness" -listen "$LISTEN" "$@"
