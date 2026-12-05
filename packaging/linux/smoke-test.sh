#!/bin/bash
# Start test of the download (build-release.sh) on the distributions it is made for, in Docker containers:
#
#   packaging/linux/smoke-test.sh [ARCHIVE]        (default: the newest archive in packaging/linux/out/)
#
# Each container gets the runtime libraries of its distribution (libudev, libpipewire), unpacks the archive, starts the
# program in its folder (with the environment of the user unit: no LANG, LC_CTYPE=C.UTF-8) and checks that the interface
# answers on port 27003 and that the program did not panic. The containers have their own network (a service on the host
# is not touched) and see no device: no /dev node is passed in, and the device folders of /sys (which Docker shows
# read-only from the host) are covered by empty ones. Should the program still find a device, the test stops at once.
set -uo pipefail
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ARCHIVE=${1:-$(ls -t "$HERE"/out/everhub-*-linux-x86_64.tar.gz 2>/dev/null | head -n1)}
[ -f "$ARCHIVE" ] || { echo "no archive (run build-release.sh first)" >&2; exit 1; }
echo "testing $(basename "$ARCHIVE")"

# distribution image -> command that installs the runtime libraries and curl
declare -A PREP=(
	[ubuntu:22.04]='apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq libudev1 libpipewire-0.3-0 curl ca-certificates >/dev/null'
	[ubuntu:24.04]='apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq libudev1 libpipewire-0.3-0t64 curl ca-certificates >/dev/null'
	[debian:12]='apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq libudev1 libpipewire-0.3-0 curl ca-certificates >/dev/null'
	[fedora:41]='dnf -y -q install systemd-libs pipewire-libs curl >/dev/null'
)
# shellcheck disable=SC2016
RUN='set -e
eval "$PREP"
mkdir -p /opt/t && tar -C /opt/t -xzf /archive.tgz && cd /opt/t/everhub
ldd ./everhub | grep -q "not found" && { ldd ./everhub | grep "not found"; exit 3; }
env -u LANG -u LC_ALL LC_CTYPE=C.UTF-8 ./everhub >/tmp/out.log 2>&1 &
sleep 2
if grep -q "Processing device" stdout.log 2>/dev/null; then kill %1; echo "the container sees a device of the host, stopped"; exit 5; fi
code=000
for i in $(seq 1 40); do code=$(curl -s -o /dev/null -w "%{http_code}" http://127.0.0.1:27003/ui/ || true); [ "$code" = 200 ] && break; sleep 0.5; done
api=$(curl -s http://127.0.0.1:27003/api/ui/autostart || true)
kill %1 2>/dev/null || true; sleep 1
if grep -qiE "panic:|fatal error" /tmp/out.log stdout.log 2>/dev/null; then echo "panic:"; grep -iE -A5 "panic:|fatal error" /tmp/out.log stdout.log | head -20; exit 4; fi
echo "ui=$code autostart=$api"
[ "$code" = 200 ]'

fail=0
for image in ubuntu:22.04 ubuntu:24.04 debian:12 fedora:41; do
	out=$(timeout 600 docker run --rm --tmpfs /sys/class --tmpfs /sys/bus --tmpfs /sys/devices --tmpfs /sys/dev \
		-e PREP="${PREP[$image]}" -v "$ARCHIVE:/archive.tgz:ro" "$image" bash -c "$RUN" 2>&1)
	rc=$?
	if [ "$rc" = 0 ]; then echo "ok    $image  $(tail -n1 <<<"$out")"; else echo "FAIL  $image (exit $rc)"; tail -n 15 <<<"$out" | sed 's/^/      /'; fail=1; fi
done
exit "$fail"
