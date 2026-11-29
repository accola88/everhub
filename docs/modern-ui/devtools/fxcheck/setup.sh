#!/bin/sh
# Copies src/rgb into ./rgb with a minimal mechanical patch: fake clock, shared PRNG shim, local common stub.
# Nothing else in the effect code is touched; `diff -r` against src/rgb shows only these lines.
set -e
SRC="$(cd "$(dirname "$0")/../../../../src" && pwd)"
HERE="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$HERE/rgb" "$HERE/common"
rm -f "$HERE"/rgb/*.go
for f in "$SRC"/rgb/*.go; do
  sed -e 's#"OpenLinkHub/src/common"#"fxcheck/common"#' \
      -e 's#"math/rand"#rand "fxcheck/shimrand"#' \
      -e 's#time\.Since(#since(#g' \
      -e 's#time\.Now()#now()#g' \
      "$f" > "$HERE/rgb/$(basename "$f")"
done
cat > "$HERE/rgb/zz_fakeclock.go" <<'GO'
package rgb

import "time"

var fakeNow = time.Unix(1000000, 0)

func SetNow(t time.Time) { fakeNow = t }
func Now() time.Time     { return fakeNow }
func now() time.Time     { return fakeNow }
func since(t time.Time) time.Duration { return fakeNow.Sub(t) }
GO
# common stub: verbatim copies of the three helpers the rgb package uses
{
  echo 'package common'
  echo
  sed -n '/^func Lerp(/,/^}/p' "$SRC/common/common.go"
  echo
  sed -n '/^func Clamp(/,/^}/p' "$SRC/common/common.go"
  echo
  sed -n '/^func FClamp(/,/^}/p' "$SRC/common/common.go"
} > "$HERE/common/common.go"
