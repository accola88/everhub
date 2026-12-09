#!/bin/bash
# Builds the EverHub download for distributions without a package (Ubuntu, Linux Mint, Debian, Fedora, Bazzite, SteamOS):
#
#   packaging/linux/build-release.sh
#
# Result in packaging/linux/out/ (ignored by git):
#   everhub-<version>-linux-x86_64.tar.gz   one folder everhub/ with the program, static/, web/, database/, the udev rules (99-everhub.rules, 72-everhub-battery.rules),
#                                           the user units and install.sh / uninstall.sh
#   SHA256SUMS                              its checksum (the one-line installer checks it)
#
# The program is built in a Docker container with Ubuntu 22.04 (Dockerfile.build) so it needs glibc 2.35 at most; a build
# on Arch would need 2.38 and would not start on Ubuntu 22.04 or Linux Mint 21. Go comes from the host and is mounted into
# the container, as is the Go module cache (nothing is downloaded by Go):
#   EVERHUB_GO      Go toolchain directory (default: ~/.cache/olh-go/go, else the one of `go env GOROOT`)
#   EVERHUB_MODS    module cache (default: `go env GOMODCACHE` of that toolchain)
# Like packaging/arch/PKGBUILD the working tree is taken as it is (tracked and new files, not what git ignores), the version
# comes from `git describe` (tag everhub-<version>), and only the templates of web/ the program needs are shipped.
set -euo pipefail

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd "$HERE/../.." && pwd)
OUT="$HERE/out"
IMAGE=everhub-build:22.04
MAX_GLIBC=2.35

GO_DIR=${EVERHUB_GO:-}
if [ -z "$GO_DIR" ]; then
	if [ -x "$HOME/.cache/olh-go/go/bin/go" ]; then GO_DIR="$HOME/.cache/olh-go/go"; else GO_DIR=$(go env GOROOT); fi
fi
MODS=${EVERHUB_MODS:-$("$GO_DIR/bin/go" env GOMODCACHE)}
[ -x "$GO_DIR/bin/go" ] || { echo "no Go toolchain in $GO_DIR (set EVERHUB_GO)" >&2; exit 1; }
[ -d "$MODS" ] || { echo "no Go module cache in $MODS (set EVERHUB_MODS)" >&2; exit 1; }

# version as in the PKGBUILD: everhub-0.6.0 -> 0.6.0, three commits later 0.6.0.r3.g<commit>
describe=$(git -C "$REPO" describe --tags --long --match 'everhub-*' 2>/dev/null \
	|| git -C "$REPO" describe --tags --long --match '[0-9]*' 2>/dev/null \
	|| echo "0.0.0-0-g$(git -C "$REPO" rev-parse --short HEAD)")
VERSION=$(sed -e 's/^everhub-//' -e 's/-\([0-9]*\)-g/.r\1.g/' -e 's/-/./g' -e 's/\.r0\.g[0-9a-f]*$//' <<<"$describe")
UPSTREAM=$(git -C "$REPO" describe --tags --abbrev=0 --match '[0-9]*' 2>/dev/null || true)
COMMIT=$(git -C "$REPO" rev-parse --short=8 HEAD 2>/dev/null || true)
MODIFIED=false
[ -n "$(git -C "$REPO" status --porcelain --untracked-files=no 2>/dev/null)" ] && MODIFIED=true
NAME="everhub-$VERSION-linux-x86_64"
echo "EverHub $VERSION (upstream $UPSTREAM, commit $COMMIT, modified $MODIFIED)"

# the build folder inside out/ (ignored by git): Docker Desktop mounts only the folders it shares (the home, not /tmp)
mkdir -p "$OUT"
WORK=$(mktemp -d "$OUT/.build.XXXXXX")
trap 'rm -rf -- "$WORK"' EXIT
SRC="$WORK/src"
mkdir -p "$SRC"

# 1. a copy of the working tree (as the PKGBUILD takes it)
git -C "$REPO" ls-files -z --cached --others --exclude-standard -- . ':!artifacts' \
	| tar -C "$REPO" --null -T - --ignore-failed-read -cf - 2>/dev/null \
	| tar -C "$SRC" -xf -
[ -f "$SRC/main.go" ] && [ -d "$SRC/static/ui" ] || { echo "the copy of $REPO is incomplete" >&2; exit 1; }

# 2. build in the container (as the user who runs this script, so the files belong to them)
docker build -q -t "$IMAGE" -f "$HERE/Dockerfile.build" "$HERE" >/dev/null
docker run --rm --network none --user "$(id -u):$(id -g)" \
	-v "$GO_DIR:/usr/local/go:ro" -v "$MODS:/gomod:ro" -v "$SRC:/src" -w /src \
	-e HOME=/tmp -e GOCACHE=/tmp/gocache -e GOMODCACHE=/gomod -e GOPROXY=off -e GOFLAGS='-mod=mod -buildmode=pie -trimpath' \
	-e GOTOOLCHAIN=local -e CGO_ENABLED=1 -e CGO_CFLAGS_ALLOW='-fno-strict-overflow' \
	"$IMAGE" /usr/local/go/bin/go build -o everhub \
	-ldflags "-linkmode=external -X OpenLinkHub/src/version.Version=$VERSION -X OpenLinkHub/src/version.UpstreamVersion=$UPSTREAM -X OpenLinkHub/src/version.Commit=$COMMIT -X OpenLinkHub/src/version.CommitModified=$MODIFIED" .

# 3. the program must not need a newer glibc than Ubuntu 22.04 has
need=$(docker run --rm --network none -v "$SRC:/src:ro" "$IMAGE" objdump -T /src/everhub | grep -o 'GLIBC_[0-9.]*' | sed 's/GLIBC_//' | sort -V | tail -1)
if [ "$(printf '%s\n%s\n' "$need" "$MAX_GLIBC" | sort -V | tail -1)" != "$MAX_GLIBC" ]; then
	echo "the program needs glibc $need, more than $MAX_GLIBC" >&2; exit 1
fi
echo "needs glibc $need (at most $MAX_GLIBC allowed)"

# 4. the folder everhub/: what the program reads at run time (relative to its working directory) and the install files
PKG="$WORK/pkg/everhub"
mkdir -p "$PKG/web"
install -m755 "$SRC/everhub" "$PKG/everhub"
cp -r "$SRC/static" "$PKG/static"
cp -r "$SRC/database" "$PKG/database"
# the templates of web/ the program needs: the same function as the PKGBUILD (one place decides)
web_templates=$(cd "$SRC" && bash -c "source <(sed -n '/^_web_templates() {/,/^}/p' packaging/arch/PKGBUILD); _web_templates")
for f in $web_templates; do cp "$SRC/web/$f" "$PKG/web/$f"; done
# udev rules: the rules of the repository, the devices go to the group everhub (a user service has no owner of its own)
sed 's/OWNER="openlinkhub"/GROUP="everhub"/' "$SRC/99-openlinkhub.rules" > "$PKG/99-everhub.rules"
if grep -qi 'openlinkhub' "$PKG/99-everhub.rules" || ! grep -q 'GROUP="everhub"' "$PKG/99-everhub.rules"; then
	echo "99-openlinkhub.rules has a form the group replacement does not cover" >&2; exit 1
fi
install -m644 "$SRC/72-everhub-battery.rules" "$PKG/72-everhub-battery.rules"   # battery in the taskbar (no owner in it)
# the files a user may have edited: kept on an update (the same list as the backup array of the PKGBUILD)
sed -n '/^backup=(/,/)/p' "$SRC/packaging/arch/PKGBUILD" | grep -o "'var/lib/everhub/[^']*'" | tr -d "'" | sed 's#^var/lib/everhub/##' > "$PKG/.keep-on-update"
[ -s "$PKG/.keep-on-update" ] || { echo "no backup list in the PKGBUILD" >&2; exit 1; }
install -m755 "$HERE/install.sh" "$HERE/uninstall.sh" "$PKG/"
install -m644 "$HERE/everhub.service" "$HERE/everhub-autostart.service" "$PKG/"
install -m755 "$SRC/packaging/arch/migrate-from-openlinkhub.sh" "$PKG/migrate-from-openlinkhub.sh"
install -m644 "$SRC/LICENSE" "$PKG/LICENSE"
install -m644 "$HERE/README-download.md" "$PKG/README.md"
echo "$VERSION" > "$PKG/VERSION"
find "$PKG" -name .gitkeep -delete
find "$PKG" -type d -exec chmod 755 {} +
find "$PKG" -type f ! -name everhub ! -name '*.sh' -exec chmod 644 {} +

# 5. archive and checksum
rm -f "$OUT/$NAME.tar.gz" "$OUT/SHA256SUMS"
tar -C "$WORK/pkg" --owner=0 --group=0 --sort=name -czf "$OUT/$NAME.tar.gz" everhub
(cd "$OUT" && sha256sum "$NAME.tar.gz" > SHA256SUMS)
echo "built $OUT/$NAME.tar.gz ($(du -h "$OUT/$NAME.tar.gz" | cut -f1))"
