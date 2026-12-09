#!/bin/bash
# Removes EverHub as install.sh set it up (~/.local/share/everhub, the systemd user units, the udev rules):
#
#   ~/.local/share/everhub/uninstall.sh [--yes] [--purge]
#
#   --yes    no questions: every question gets its default answer (settings are kept)
#   --purge  also remove your settings, profiles and curves (the whole folder ~/.local/share/everhub)
#
# Only what install.sh added is taken back: the group everhub and lingering only if install.sh created / turned them on,
# OpenLinkHub's udev rules are put back if install.sh had set them aside. OpenLinkHub itself stays disabled.
# For tests the system paths can be changed: EVERHUB_RULES_DIR (default /etc/udev/rules.d), EVERHUB_MODULES_DIR (default
# /etc/modules-load.d).
set -euo pipefail

DEST="$HOME/.local/share/everhub"
UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
RULES_DIR=${EVERHUB_RULES_DIR:-/etc/udev/rules.d}
MODULES_DIR=${EVERHUB_MODULES_DIR:-/etc/modules-load.d}
GROUP=everhub
YES=0
PURGE=0

for arg in "$@"; do
	case "$arg" in
		--yes|-y) YES=1 ;;
		--purge) PURGE=1 ;;
		-h|--help) sed -n '2,12p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
		*) echo "unknown option: $arg (see --help)" >&2; exit 2 ;;
	esac
done

say() { printf '\033[1mEverHub:\033[0m %s\n' "$*"; }
die() { printf '\033[1;31mEverHub:\033[0m %s\n' "$*" >&2; exit 1; }
ask() {
	local answer hint=y/N
	[ "$2" = y ] && hint=Y/n
	if [ "$YES" = 1 ] || ! { : </dev/tty; } 2>/dev/null; then [ "$2" = y ]; return; fi
	read -r -p "EverHub: $1 [$hint] " answer </dev/tty || answer=
	answer=${answer:-$2}
	[[ $answer =~ ^[YyJj] ]]
}
priv() {
	if [ "$(id -u)" = 0 ]; then "$@"
	elif command -v sudo >/dev/null 2>&1; then sudo "$@"
	elif command -v run0 >/dev/null 2>&1; then run0 "$@"
	else die "neither sudo nor run0 is available; they are needed to remove the udev rules"
	fi
}

[ "$(id -u)" != 0 ] || die "run uninstall.sh as your normal user, not as root"
[ -d "$DEST" ] || [ -f "$UNIT_DIR/everhub.service" ] || die "EverHub is not installed in $DEST"
ask "Remove EverHub from $DEST?" y || die "nothing was changed."

# 1. units
systemctl --user disable --now everhub-autostart.service >/dev/null 2>&1 || true
systemctl --user stop everhub.service >/dev/null 2>&1 || true
rm -f -- "$UNIT_DIR/everhub.service" "$UNIT_DIR/everhub-autostart.service"
systemctl --user daemon-reload >/dev/null 2>&1 || true

# 2. what install.sh added as root (remembered by marker files in the installation)
GROUP_DEL=0 LINGER_OFF=0 OLH_BACK=0
[ -f "$DEST/.group-by-everhub" ] && GROUP_DEL=1
[ -f "$DEST/.linger-by-everhub" ] && LINGER_OFF=1
[ -f "$DEST/.openlinkhub-rules-by-everhub" ] && [ -f "$RULES_DIR/99-openlinkhub.rules.off-by-everhub" ] && OLH_BACK=1
if [ -f "$RULES_DIR/99-everhub.rules" ] || [ -f "$RULES_DIR/72-everhub-battery.rules" ] || [ -f "$MODULES_DIR/everhub.conf" ] \
	|| [ "$GROUP_DEL$LINGER_OFF$OLH_BACK" != 000 ]; then
	what="udev rules"
	[ "$GROUP_DEL" = 1 ] && what+=", group $GROUP"
	[ "$LINGER_OFF" = 1 ] && what+=", lingering"
	say "the next step needs administrator rights ($what)"
	# shellcheck disable=SC2016
	priv bash -c '
		user=$1 group=$2 dir=$3 groupdel=$4 linger=$5 olhback=$6 modules=$7
		rm -f "$dir/99-everhub.rules" "$dir/72-everhub-battery.rules" "$modules/everhub.conf"
		if [ "$olhback" = 1 ]; then mv -f "$dir/99-openlinkhub.rules.off-by-everhub" "$dir/99-openlinkhub.rules"; fi
		udevadm control --reload-rules || true
		udevadm trigger || true
		if [ "$groupdel" = 1 ]; then gpasswd -d "$user" "$group" >/dev/null 2>&1 || true; groupdel "$group" >/dev/null 2>&1 || true; fi
		if [ "$linger" = 1 ]; then loginctl disable-linger "$user" || true; fi
	' everhub-uninstall "$(id -un)" "$GROUP" "$RULES_DIR" "$GROUP_DEL" "$LINGER_OFF" "$OLH_BACK" "$MODULES_DIR"
fi

# 3. files: the program always, the settings only when asked
if [ "$PURGE" = 1 ] || ask "Also remove your settings, profiles and curves?" n; then
	rm -rf -- "${DEST:?}"
	say "EverHub is removed, with its settings."
else
	for f in everhub static web uninstall.sh migrate-from-openlinkhub.sh 99-everhub.rules 72-everhub-battery.rules everhub.service everhub-autostart.service \
		.keep-on-update .group-by-everhub .linger-by-everhub .openlinkhub-rules-by-everhub VERSION LICENSE README.md; do
		rm -rf -- "${DEST:?}/$f"
	done
	say "EverHub is removed. Your settings stay in $DEST (an installation later takes them up again)."
fi
[ "$OLH_BACK" = 1 ] && say "OpenLinkHub's udev rules are back; OpenLinkHub itself stays disabled (systemctl --user enable --now OpenLinkHub)."
exit 0
