#!/bin/bash
# One-line installation of EverHub for systemd distributions without an EverHub package:
#
#   curl -fsSL https://raw.githubusercontent.com/accola88/everhub/main/packaging/linux/get-everhub.sh | bash
#
# Downloads the newest EverHub release for x86_64, checks it against the SHA256SUMS of the release and runs its install.sh
# (options are passed on: ... | bash -s -- --no-linger). Questions are asked on the terminal.
set -euo pipefail

REPO=accola88/everhub
API="https://api.github.com/repos/$REPO/releases/latest"

say() { printf '\033[1mEverHub:\033[0m %s\n' "$*"; }
die() { printf '\033[1;31mEverHub:\033[0m %s\n' "$*" >&2; exit 1; }

for tool in curl tar sha256sum; do command -v "$tool" >/dev/null 2>&1 || die "$tool is needed"; done
[ "$(uname -m)" = x86_64 ] || die "EverHub downloads are for x86_64 (64-bit PC); this system is $(uname -m)"

TMP=$(mktemp -d)
trap 'rm -rf -- "$TMP"' EXIT

say "looking for the newest release of $REPO"
json=$(curl -fsSL -H 'Accept: application/vnd.github+json' "$API") || die "GitHub could not be reached"
url_of() { grep -o "\"browser_download_url\": *\"[^\"]*$1\"" <<<"$json" | head -n1 | sed 's/.*"\(https:[^"]*\)"$/\1/'; }
TAR_URL=$(url_of 'linux-x86_64\.tar\.gz')
SUM_URL=$(url_of 'SHA256SUMS')
[ -n "$TAR_URL" ] && [ -n "$SUM_URL" ] || die "the newest release has no download for this system"
NAME=${TAR_URL##*/}

say "downloading $NAME"
curl -fL --progress-bar -o "$TMP/$NAME" "$TAR_URL" || die "the download failed"
curl -fsSL -o "$TMP/SHA256SUMS" "$SUM_URL" || die "the checksums could not be downloaded"
line=$(grep -E "[[:space:]]\*?$NAME\$" "$TMP/SHA256SUMS" || true)
[ -n "$line" ] || die "SHA256SUMS has no line for $NAME"
(cd "$TMP" && sha256sum -c --quiet - <<<"$line") || die "the checksum of $NAME does not match; nothing was installed"
say "checksum ok"

tar -C "$TMP" -xzf "$TMP/$NAME"
[ -x "$TMP/everhub/install.sh" ] || die "the download has no install.sh"
bash "$TMP/everhub/install.sh" "$@"
