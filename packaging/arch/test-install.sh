#!/bin/bash
# Test of the upgrade and removal steps of everhub.install (the move of the autostart from everhub.service to
# everhub-autostart.service) against a fake systemctl and a temporary directory (no root, no real unit is touched):
#   bash packaging/arch/test-install.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf -- "$TMP"' EXIT
fail=0; n=0
ok() { n=$((n + 1)); }
bad() { n=$((n + 1)); fail=$((fail + 1)); echo "FAIL: $*"; }

# fake commands in front of PATH: every call is logged; `systemctl disable everhub.service` removes the legacy symlink
# unless FAKE_DISABLE_REFUSES is set (systemd may refuse a unit without [Install])
mkdir -p "$TMP/bin"
for c in udevadm systemd-sysusers systemd-tmpfiles modprobe; do printf '#!/bin/bash\necho "%s $*" >> "$LOG"\n' "$c" > "$TMP/bin/$c"; done
cat > "$TMP/bin/systemctl" <<'FAKE'
#!/bin/bash
echo "systemctl $*" >> "$LOG"
if [ "$1" = disable ] && [ "$2" = everhub.service ]; then
	[ -n "${FAKE_DISABLE_REFUSES:-}" ] && exit 1
	rm -f -- "$LINK"
fi
[ "$1" = enable ] && [ -n "${FAKE_ENABLE_FAILS:-}" ] && exit 1
exit 0
FAKE
chmod +x "$TMP"/bin/*
export PATH="$TMP/bin:$PATH" LOG="$TMP/log" LINK="$TMP/wants/everhub.service"

# the functions of the install script, with the symlink moved into the temporary directory
source "$HERE/everhub.install"
_legacy_link() { echo "$LINK"; }

fresh() { rm -rf "$TMP/wants" "$LOG"; mkdir -p "$TMP/wants"; : > "$LOG"; unset FAKE_DISABLE_REFUSES FAKE_ENABLE_FAILS; }
legacy() { ln -s /usr/lib/systemd/system/everhub.service "$LINK"; }
logged() { grep -qxF -- "$1" "$LOG" && ok || bad "$2: not called: $1"; }
notlogged() { grep -qF -- "$1" "$LOG" && bad "$2: must not be called: $1" || ok; }
nolink() { [ ! -e "$LINK" ] && [ ! -L "$LINK" ] && ok || bad "$1: the symlink is still there"; }
haslink() { [ -L "$LINK" ] && ok || bad "$1: the symlink is gone"; }

# 1. upgrade, everhub.service was enabled: enablement moved, nothing started or restarted
fresh; legacy
post_upgrade >"$TMP/out" 2>&1
nolink "upgrade of an enabled service"
logged "systemctl enable everhub-autostart.service" "upgrade of an enabled service"
grep -qE '^systemctl (start|restart|stop|reload-or-restart) |--now' "$LOG" && bad "upgrade of an enabled service: a running service must not be touched" || ok
grep -q "everhub-autostart.service" "$TMP/out" && ok || bad "upgrade of an enabled service: no message"

# 2. the same, `systemctl disable` refuses: the symlink is removed by the script
fresh; legacy; export FAKE_DISABLE_REFUSES=1
post_upgrade >/dev/null 2>&1
nolink "disable refuses"
logged "systemctl enable everhub-autostart.service" "disable refuses"

# 3. a second upgrade (no symlink any more): nothing is enabled or disabled
fresh
post_upgrade >"$TMP/out" 2>&1
notlogged "systemctl enable" "second upgrade"
notlogged "systemctl disable" "second upgrade"
grep -q "autostart" "$TMP/out" && bad "second upgrade: autostart message without a reason" || ok

# 4. everhub.service was never enabled and the helper was disabled on purpose: stays as it is
fresh
post_upgrade >/dev/null 2>&1
notlogged "everhub-autostart" "never enabled"

# 5. a symlink to something else, and a regular file: not touched
fresh; ln -s /somewhere/else.service "$LINK"
post_upgrade >/dev/null 2>&1
haslink "a link to another unit"
notlogged "systemctl enable" "a link to another unit"
fresh; echo "own file" > "$LINK"
post_upgrade >/dev/null 2>&1
[ -f "$LINK" ] && [ ! -L "$LINK" ] && ok || bad "a regular file was touched"
notlogged "systemctl enable" "a regular file"

# 6. enabling the helper fails: the upgrade still ends, the message says what to run
fresh; legacy; export FAKE_ENABLE_FAILS=1
post_upgrade >"$TMP/out" 2>&1; rc=$?
[ $rc -eq 0 ] && ok || bad "enable fails: post_upgrade exits $rc"
grep -q "sudo systemctl enable everhub-autostart" "$TMP/out" && ok || bad "enable fails: no hint"

# 7. removal: the helper is disabled, the service is stopped, an old enablement is dropped; no failure
fresh; legacy
pre_remove >/dev/null 2>&1; rc=$?
[ $rc -eq 0 ] && ok || bad "pre_remove exits $rc"
logged "systemctl disable everhub-autostart.service" "removal"
logged "systemctl stop everhub.service" "removal"
nolink "removal"
fresh; export FAKE_DISABLE_REFUSES=1; legacy
pre_remove >/dev/null 2>&1
nolink "removal, disable refuses"
logged "systemctl stop everhub.service" "removal, disable refuses"

# 8. the texts and the units
grep -q "sudo systemctl enable --now everhub-autostart" "$HERE/everhub.install" && ok || bad "post_install does not name the enable command"
grep -q '^\[Install\]' "$HERE/everhub.service" && bad "everhub.service still has an [Install] section" || ok
grep -qx 'ConditionPathExists=!/var/lib/everhub/autostart-off' "$HERE/everhub-autostart.service" && ok || bad "everhub-autostart.service: condition"
grep -qx 'Type=oneshot' "$HERE/everhub-autostart.service" && ok || bad "everhub-autostart.service: type"
grep -qx 'ExecStart=/usr/bin/systemctl start --no-block everhub.service' "$HERE/everhub-autostart.service" && ok || bad "everhub-autostart.service: ExecStart"
grep -qx 'WantedBy=multi-user.target' "$HERE/everhub-autostart.service" && ok || bad "everhub-autostart.service: WantedBy"
grep -q 'everhub-autostart.service' "$HERE/PKGBUILD" && ok || bad "PKGBUILD does not install everhub-autostart.service"

# 9. battery in the taskbar: uhid is loaded and /dev/uhid gets its rights on install and upgrade, the package ships the
#    module list and the second rules file
for step in post_upgrade; do
	fresh; $step >/dev/null 2>&1
	logged "modprobe uhid" "$step"
	logged "udevadm trigger --action=add --subsystem-match=misc --sysname-match=uhid" "$step"
done
grep -q '^\s*_uhid$' <(sed -n '/^post_install() {/,/^}/p' "$HERE/everhub.install") && ok || bad "post_install does not load uhid"
grep -q 'modules-load.d/everhub.conf' "$HERE/PKGBUILD" && ok || bad "PKGBUILD does not ship modules-load.d/everhub.conf"
grep -q '72-everhub-battery.rules' "$HERE/PKGBUILD" && ok || bad "PKGBUILD does not install 72-everhub-battery.rules"
grep -q '72-everhub-omega.rules' "$HERE/PKGBUILD" && ok || bad "PKGBUILD does not install 72-everhub-omega.rules"
grep -q '^RuntimeDirectory=everhub$' "$HERE/everhub.service" && ok || bad "everhub.service has no /run/everhub (72-everhub-omega.rules tests it)"

echo "$n checks, $fail failed"
[ "$fail" -eq 0 ]
