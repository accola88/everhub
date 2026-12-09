#!/bin/bash
# Test of install.sh and uninstall.sh against a fake home with stub commands (systemctl, sudo, udevadm, loginctl, the group
# tools, getent, id): no real unit, rule, group or file outside a temporary directory is touched, no root is needed.
#   bash packaging/linux/test-install.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../.." && pwd)
TMP=$(mktemp -d)
trap 'rm -rf -- "$TMP"' EXIT
fail=0; n=0
ok() { n=$((n + 1)); }
bad() { n=$((n + 1)); fail=$((fail + 1)); echo "FAIL: $*"; }
has() { [ -e "$1" ] && ok || bad "missing: ${1#"$TMP"/}"; }
hasnot() { [ ! -e "$1" ] && ok || bad "must not exist: ${1#"$TMP"/}"; }
same() { [ "$(cat "$1" 2>/dev/null)" = "$2" ] && ok || bad "${1#"$TMP"/} is '$(cat "$1" 2>/dev/null)', want '$2'"; }
logged() { grep -qF -- "$1" "$LOG" && ok || bad "not called: $1"; }
notlogged() { ! grep -qF -- "$1" "$LOG" && ok || bad "called but must not be: $1"; }

STATE="$TMP/state"; LOG="$TMP/calls.log"; BIN="$TMP/bin"; RULES="$TMP/rules.d"; MODULES="$TMP/modules-load.d"
export HOME="$TMP/home" XDG_CONFIG_HOME="" EVERHUB_RULES_DIR="$RULES" EVERHUB_MODULES_DIR="$MODULES" EVERHUB_PACKAGE_BIN="$TMP/no-package/everhub"
unset XDG_CONFIG_HOME
mkdir -p "$STATE" "$BIN" "$RULES" "$HOME"
REAL_ID=$(command -v id)

# ---------------------------------------------------------------- stubs ----------------------------------------------------------------
stub() { printf '#!/bin/bash\n%s\n' "$2" >"$BIN/$1"; chmod +x "$BIN/$1"; }
stub systemctl 'echo "systemctl $*" >>"'"$LOG"'"
S="'"$STATE"'"
case "$*" in
  "--user show-environment") exit 0 ;;
  "--user is-active --quiet "*) [ -e "$S/user-active-${4}" ] ;;
  "--user disable --now "*) rm -f "$S/user-active-${4}"; exit 0 ;;
  "--user stop "*) rm -f "$S/user-active-${3}"; exit 0 ;;
  "--user start "*) : >"$S/user-active-${3}"; exit 0 ;;
  "is-enabled --quiet "*|"is-active --quiet "*) [ -e "$S/sys-${3}" ] ;;
  "show -p WorkingDirectory --value "*) cat "$S/sys-dir-${5}" 2>/dev/null ;;
  "disable --now "*) rm -f "$S/sys-${3}"; exit 0 ;;
  "cat everhub.service") [ -e "$S/sys-package" ] ;;
  *) exit 0 ;;
esac'
stub sudo 'echo "sudo $1" >>"'"$LOG"'"; exec "$@"'
stub udevadm 'echo "udevadm $*" >>"'"$LOG"'"'
stub modprobe 'echo "modprobe $*" >>"'"$LOG"'"'
stub loginctl 'echo "loginctl $*" >>"'"$LOG"'"
S="'"$STATE"'"
case "$1" in
  show-user) [ -e "$S/linger" ] && echo yes || echo no ;;
  enable-linger) : >"$S/linger" ;;
  disable-linger) rm -f "$S/linger" ;;
esac'
stub groupadd 'echo "groupadd $*" >>"'"$LOG"'"; : >"'"$STATE"'/group"'
stub groupdel 'echo "groupdel $*" >>"'"$LOG"'"; rm -f "'"$STATE"'/group"'
stub usermod 'echo "usermod $*" >>"'"$LOG"'"; : >"'"$STATE"'/member"'
stub gpasswd 'echo "gpasswd $*" >>"'"$LOG"'"; rm -f "'"$STATE"'/member"'
stub getent '[ "$1 $2" = "group everhub" ] && [ -e "'"$STATE"'/group" ] && echo "everhub:x:990:"'
# id: the real one, except the groups: the database (id -nG USER) and the groups this session already has (id -nG)
stub id 'S="'"$STATE"'"
if [ "$1" = -nG ]; then
  g=$("'"$REAL_ID"'" -un)
  if [ $# -gt 1 ]; then [ -e "$S/member" ] && g="$g everhub"; else [ -e "$S/session" ] && g="$g everhub"; fi
  echo "$g"
else exec "'"$REAL_ID"'" "$@"; fi'
export PATH="$BIN:$PATH"

# ---------------------------------------------------------- a fake download ----------------------------------------------------------
mk_download() {
	local d=$1
	mkdir -p "$d/static/ui" "$d/web" "$d/database/keyboard" "$d/database/profiles"
	printf '#!/bin/sh\necho fake everhub\n' >"$d/everhub"; chmod 755 "$d/everhub"
	echo "ui-$2" >"$d/static/ui/index.html"
	echo "login-$2" >"$d/web/login.html"
	echo "rgb-shipped-$2" >"$d/database/rgb.json"
	echo "layout-$2" >"$d/database/keyboard/layout.json"
	echo 'database/rgb.json' >"$d/.keep-on-update"
	echo "$2" >"$d/VERSION"
	echo 'KERNEL=="uinput", GROUP="everhub"' >"$d/99-everhub.rules"
	echo 'SUBSYSTEM=="input", TAG-="uaccess"' >"$d/72-everhub-battery.rules"
	cp "$HERE/install.sh" "$HERE/uninstall.sh" "$HERE/everhub.service" "$HERE/everhub-autostart.service" "$d/"
	cp "$REPO/packaging/arch/migrate-from-openlinkhub.sh" "$d/"
}
DEST="$HOME/.local/share/everhub"
UNITS="$HOME/.config/systemd/user"

# 1. first installation, no OpenLinkHub, no questions
mk_download "$TMP/dl1" 1.0
: >"$LOG"
out=$(bash "$TMP/dl1/install.sh" --yes 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "first install exited $rc: $out"
has "$DEST/everhub"; same "$DEST/static/ui/index.html" ui-1.0; same "$DEST/web/login.html" login-1.0
[ -d "$DEST/database/profiles" ] && ok || bad "the empty folder database/profiles was not created"
same "$DEST/database/rgb.json" rgb-shipped-1.0; has "$DEST/uninstall.sh"; same "$DEST/VERSION" 1.0
has "$UNITS/everhub.service"; has "$UNITS/everhub-autostart.service"
same "$RULES/99-everhub.rules" 'KERNEL=="uinput", GROUP="everhub"'
same "$RULES/72-everhub-battery.rules" 'SUBSYSTEM=="input", TAG-="uaccess"'; same "$MODULES/everhub.conf" uhid; logged "modprobe uhid"
[ "$(grep -n -e '^modprobe uhid' -e '^udevadm trigger' "$LOG" | head -1 | cut -d: -f2-)" = "modprobe uhid" ] && ok \
	|| bad "uhid must be loaded before udevadm trigger (so /dev/uhid gets its rights at once)"
logged "groupadd --system everhub"; logged "usermod -aG everhub"; logged "udevadm control --reload-rules"; logged "udevadm trigger"
logged "loginctl enable-linger"; logged "systemctl --user enable everhub-autostart.service"
has "$DEST/.group-by-everhub"; has "$DEST/.linger-by-everhub"; hasnot "$DEST/.openlinkhub-rules-by-everhub"
notlogged "systemctl --user start everhub.service"   # the session does not have the group yet: restart first
grep -q "Restart the computer" <<<"$out" && ok || bad "no restart note: $out"

# 2. update: the edited shipped file stays (new version next to it), the other shipped files and the program are replaced,
#    what the program wrote is untouched; the session has the group now, so the service is started again
echo "rgb-edited" >"$DEST/database/rgb.json"
echo '{"user":true}' >"$DEST/config.json"
echo 'mine' >"$DEST/database/profiles/mine.json"
echo 'old' >"$DEST/static/ui/old-file.js"
: >"$STATE/session"; : >"$STATE/user-active-everhub.service"
mk_download "$TMP/dl2" 2.0
: >"$LOG"
out=$(bash "$TMP/dl2/install.sh" --yes 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "update exited $rc: $out"
same "$DEST/database/rgb.json" rgb-edited; same "$DEST/database/rgb.json.new" rgb-shipped-2.0
same "$DEST/database/keyboard/layout.json" layout-2.0; same "$DEST/static/ui/index.html" ui-2.0
hasnot "$DEST/static/ui/old-file.js"; same "$DEST/config.json" '{"user":true}'; same "$DEST/database/profiles/mine.json" mine
logged "systemctl --user stop everhub.service"; logged "systemctl --user start everhub.service"
notlogged "groupadd"; notlogged "loginctl enable-linger"    # the group exists, lingering is on already
has "$DEST/.group-by-everhub"   # still remembered from the first installation

# 3. removal, settings kept: units, rules and program go, what install.sh added as root is taken back
: >"$LOG"
out=$(bash "$DEST/uninstall.sh" --yes 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "uninstall exited $rc: $out"
hasnot "$UNITS/everhub.service"; hasnot "$UNITS/everhub-autostart.service"; hasnot "$RULES/99-everhub.rules"
hasnot "$RULES/72-everhub-battery.rules"; hasnot "$MODULES/everhub.conf"; hasnot "$DEST/72-everhub-battery.rules"
hasnot "$DEST/everhub"; hasnot "$DEST/static"; hasnot "$DEST/uninstall.sh"
same "$DEST/config.json" '{"user":true}'; same "$DEST/database/profiles/mine.json" mine
logged "systemctl --user disable --now everhub-autostart.service"; logged "groupdel everhub"; logged "loginctl disable-linger"

# 4. installation over a running OpenLinkHub (user install of upstream's scripts): stopped, disabled, its rules set aside,
#    its data copied once
rm -rf "$DEST" "$STATE"/*; : >"$LOG"
OLH="$HOME/OpenLinkHub"; mkdir -p "$OLH/database/profiles" "$UNITS"
echo '{"listenPort":27003,"olh":true}' >"$OLH/config.json"
echo 'olh-profile' >"$OLH/database/profiles/p.json"
printf '[Service]\nWorkingDirectory=%s\nExecStart=%s/OpenLinkHub\n' "$OLH" "$OLH" >"$UNITS/OpenLinkHub.service"
: >"$STATE/user-active-OpenLinkHub.service"
echo 'OWNER-olh' >"$RULES/99-openlinkhub.rules"
mk_download "$TMP/dl3" 3.0
out=$(bash "$TMP/dl3/install.sh" --yes 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "install over OpenLinkHub exited $rc: $out"
logged "systemctl --user disable --now OpenLinkHub.service"
hasnot "$STATE/user-active-OpenLinkHub.service"
hasnot "$RULES/99-openlinkhub.rules"; same "$RULES/99-openlinkhub.rules.off-by-everhub" OWNER-olh
same "$DEST/config.json" '{"listenPort":27003,"olh":true}'; same "$DEST/database/profiles/p.json" olh-profile
same "$OLH/config.json" '{"listenPort":27003,"olh":true}'   # OpenLinkHub's files stay
has "$DEST/.openlinkhub-rules-by-everhub"

# 5. removal with --purge: everything goes, OpenLinkHub's rules come back
: >"$LOG"
out=$(bash "$DEST/uninstall.sh" --yes --purge 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "purge exited $rc: $out"
hasnot "$DEST"; same "$RULES/99-openlinkhub.rules" OWNER-olh; hasnot "$RULES/99-openlinkhub.rules.off-by-everhub"

# 6. an installed Arch package: refused, nothing installed
rm -rf "$DEST" "$STATE"/*; : >"$LOG"
mkdir -p "$TMP/pkg"; : >"$TMP/pkg/everhub"
out=$(EVERHUB_PACKAGE_BIN="$TMP/pkg/everhub" bash "$TMP/dl1/install.sh" --yes 2>&1); rc=$?
[ "$rc" != 0 ] && ok || bad "install next to the package must fail"
grep -q "installed as a package" <<<"$out" && ok || bad "no package note: $out"
hasnot "$DEST"

# 7. an incomplete download: refused
rm -f "$TMP/dl1/.keep-on-update"
out=$(bash "$TMP/dl1/install.sh" --yes 2>&1); rc=$?
[ "$rc" != 0 ] && grep -q "not a complete EverHub download" <<<"$out" && ok || bad "incomplete download accepted: $out"
hasnot "$DEST"

# 8. OpenLinkHub as a system service (upstream's install.sh / .deb / .rpm): disabled with sudo, its data copied once
mk_download "$TMP/dl8" 8.0
rm -rf "$DEST" "$STATE"/* "$UNITS/OpenLinkHub.service"; : >"$LOG"
OPT="$TMP/opt/OpenLinkHub"; mkdir -p "$OPT/database/temperatures"
echo '{"sys":true}' >"$OPT/config.json"; echo 'curve' >"$OPT/database/temperatures/c.json"
: >"$STATE/sys-OpenLinkHub.service"; echo "$OPT" >"$STATE/sys-dir-OpenLinkHub.service"
out=$(bash "$TMP/dl8/install.sh" --yes 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "install over a system OpenLinkHub exited $rc: $out"
logged "sudo systemctl"; logged "systemctl disable --now OpenLinkHub.service"; hasnot "$STATE/sys-OpenLinkHub.service"
same "$DEST/config.json" '{"sys":true}'; same "$DEST/database/temperatures/c.json" curve

echo "test-install: $n checks, $fail failed"
[ "$fail" = 0 ]
