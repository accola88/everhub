#!/bin/bash
# EverHub installer for systemd distributions without an EverHub package (Ubuntu, Linux Mint, Debian, Fedora, Bazzite,
# SteamOS ...). Run it as your normal user from the unpacked download (it asks for sudo where it needs it):
#
#   ./install.sh [--yes] [--no-linger]
#
#   --yes        no questions: every question gets its default answer
#   --no-linger  start EverHub when you log in instead of at boot
#
# What it does:
#   1. copies the program to ~/.local/share/everhub; an update replaces the program and keeps settings, profiles and
#      the shipped files you may have edited (the new version of such a file is put next to it as <file>.new)
#   2. a running OpenLinkHub (both drive the same devices and use the same port): after asking, it is stopped and
#      disabled, its udev rules are set aside, and its data is copied to EverHub once (OpenLinkHub's files stay)
#   3. with sudo (or run0), in one step: the group everhub with you in it, the udev rules
#      /etc/udev/rules.d/99-everhub.rules (the devices belong to that group) and 72-everhub-battery.rules, the kernel
#      module uhid (loaded now and at every start, /etc/modules-load.d/everhub.conf; the battery in the taskbar needs it),
#      and lingering, so your systemd user units and with them EverHub start at boot
#   4. the systemd user units everhub.service and everhub-autostart.service; the start helper is enabled
# ~/.local/share/everhub/uninstall.sh removes it again.
#
# For tests the system paths can be changed: EVERHUB_RULES_DIR (default /etc/udev/rules.d), EVERHUB_MODULES_DIR (default
# /etc/modules-load.d), EVERHUB_PACKAGE_BIN (the program of the Arch package, default /usr/bin/everhub).
set -euo pipefail

SRC=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
DEST="$HOME/.local/share/everhub"
UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
RULES_DIR=${EVERHUB_RULES_DIR:-/etc/udev/rules.d}
MODULES_DIR=${EVERHUB_MODULES_DIR:-/etc/modules-load.d}
PACKAGE_BIN=${EVERHUB_PACKAGE_BIN:-/usr/bin/everhub}
GROUP=everhub
PORT=27003
YES=0
LINGER=1

for arg in "$@"; do
	case "$arg" in
		--yes|-y) YES=1 ;;
		--no-linger) LINGER=0 ;;
		-h|--help) sed -n '2,23p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
		*) echo "unknown option: $arg (see --help)" >&2; exit 2 ;;
	esac
done

say() { printf '\033[1mEverHub:\033[0m %s\n' "$*"; }
die() { printf '\033[1;31mEverHub:\033[0m %s\n' "$*" >&2; exit 1; }
# ask QUESTION DEFAULT(y|n): true for yes. Questions go to the terminal also when the script is piped (curl | bash);
# without a terminal, or with --yes, the default is taken.
ask() {
	local answer hint=y/N
	[ "$2" = y ] && hint=Y/n
	if [ "$YES" = 1 ] || ! { : </dev/tty; } 2>/dev/null; then [ "$2" = y ]; return; fi
	read -r -p "EverHub: $1 [$hint] " answer </dev/tty || answer=
	answer=${answer:-$2}
	[[ $answer =~ ^[YyJj] ]]
}
# priv COMMAND...: as root, with sudo or else run0
priv() {
	if [ "$(id -u)" = 0 ]; then "$@"
	elif command -v sudo >/dev/null 2>&1; then sudo "$@"
	elif command -v run0 >/dev/null 2>&1; then run0 "$@"
	else die "neither sudo nor run0 is available; they are needed for the udev rules and the group"
	fi
}

# ------------------------------------------------------------------ checks ------------------------------------------------------------------
[ "$(id -u)" != 0 ] || die "run install.sh as your normal user, not as root (it asks for sudo where it needs it)"
[ "$(uname -m)" = x86_64 ] || die "this download is for x86_64 (64-bit PC); this system is $(uname -m)"
for f in everhub static web database 99-everhub.rules 72-everhub-battery.rules everhub.service everhub-autostart.service uninstall.sh migrate-from-openlinkhub.sh .keep-on-update; do
	[ -e "$SRC/$f" ] || die "$SRC is not a complete EverHub download ($f is missing)"
done
[ "$SRC" != "$DEST" ] || die "run install.sh from the unpacked download, not from the installed folder"
if [ -e "$PACKAGE_BIN" ] || systemctl cat everhub.service >/dev/null 2>&1; then
	die "EverHub is installed as a package already ($PACKAGE_BIN). Update it with the package; this installer is for systems without one."
fi
systemctl --user show-environment >/dev/null 2>&1 \
	|| die "there is no systemd user session; run install.sh in your desktop session (or log in on a console first)"
VERSION=$(cat "$SRC/VERSION" 2>/dev/null || echo "?")
UPDATE=0
[ -x "$DEST/everhub" ] && UPDATE=1
if [ "$UPDATE" = 1 ]; then say "updating EverHub in $DEST to $VERSION"; else say "installing EverHub $VERSION to $DEST"; fi

# ----------------------------------------------------------- OpenLinkHub --------------------------------------------------------------
# a user install (upstream's install-user-space.sh / remote-install.sh) or a system service (install.sh, .deb, .rpm)
OLH_USER="" OLH_SYS="" OLH_DATA=""
for unit in OpenLinkHub.service openlinkhub.service; do
	if [ -f "$UNIT_DIR/$unit" ] || systemctl --user is-active --quiet "$unit" 2>/dev/null; then
		OLH_USER=$unit
		OLH_DATA=$(sed -n 's/^WorkingDirectory=//p' "$UNIT_DIR/$unit" 2>/dev/null | head -n1)
		break
	fi
done
for unit in OpenLinkHub.service openlinkhub.service; do
	if systemctl is-enabled --quiet "$unit" 2>/dev/null || systemctl is-active --quiet "$unit" 2>/dev/null; then
		OLH_SYS=$unit
		[ -n "$OLH_DATA" ] || OLH_DATA=$(systemctl show -p WorkingDirectory --value "$unit" 2>/dev/null || true)
		break
	fi
done
OLH_RULES=0
[ -f "$RULES_DIR/99-openlinkhub.rules" ] && OLH_RULES=1
if [ -n "$OLH_USER$OLH_SYS" ]; then
	say "OpenLinkHub is installed (${OLH_USER:+user service $OLH_USER}${OLH_USER:+${OLH_SYS:+, }}${OLH_SYS:+system service $OLH_SYS})."
	say "EverHub and OpenLinkHub drive the same devices and use the same port ($PORT); only one of them can run."
	ask "Stop and disable OpenLinkHub and set its udev rules aside? Its files stay; its settings are copied to EverHub once." y \
		|| die "nothing was changed. Stop OpenLinkHub first if you want to install EverHub."
	if [ -n "$OLH_USER" ]; then systemctl --user disable --now "$OLH_USER" >/dev/null 2>&1 || true; fi
	if [ -n "$OLH_SYS" ]; then priv systemctl disable --now "$OLH_SYS" >/dev/null 2>&1 || true; fi
	say "OpenLinkHub is stopped and disabled."
elif [ "$OLH_RULES" = 1 ]; then
	# rules without a running OpenLinkHub: they come after 99-everhub.rules and would give the devices to openlinkhub
	ask "The udev rules of OpenLinkHub ($RULES_DIR/99-openlinkhub.rules) would override EverHub's. Set them aside?" y || OLH_RULES=0
fi

# --------------------------------------------------------------- files ---------------------------------------------------------------
if systemctl --user is-active --quiet everhub.service 2>/dev/null; then
	systemctl --user stop everhub.service
fi
mkdir -p "$DEST"
# program and interface: replaced as a whole (a half copied folder is never left behind)
for d in static web; do
	rm -rf -- "$DEST/$d.new"
	cp -r -- "$SRC/$d" "$DEST/$d.new"
	rm -rf -- "${DEST:?}/$d"
	mv -- "$DEST/$d.new" "$DEST/$d"
done
install -m755 "$SRC/everhub" "$DEST/everhub.new"
mv -f -- "$DEST/everhub.new" "$DEST/everhub"
# database/: the shipped files; one listed in .keep-on-update that is there already stays (you may have edited it), its
# new version goes next to it as .new. What the program writes itself (profiles, curves, macros ...) is not shipped.
kept=()
# every folder of database/, also the empty ones the program writes into (profiles, temperatures, macros ...)
while IFS= read -r -d '' d; do mkdir -p -- "$DEST/$d"; done < <(cd "$SRC" && find database -type d -print0)
while IFS= read -r -d '' f; do
	target="$DEST/$f"
	if [ -e "$target" ] && grep -qxF -- "$f" "$SRC/.keep-on-update"; then
		if ! cmp -s -- "$SRC/$f" "$target"; then cp -- "$SRC/$f" "$target.new"; kept+=("$f"); fi
		continue
	fi
	mkdir -p -- "$(dirname -- "$target")"
	cp -- "$SRC/$f" "$target"
done < <(cd "$SRC" && find database -type f -print0)
for f in uninstall.sh migrate-from-openlinkhub.sh; do install -m755 "$SRC/$f" "$DEST/$f"; done
for f in 99-everhub.rules 72-everhub-battery.rules everhub.service everhub-autostart.service .keep-on-update VERSION LICENSE README.md; do
	[ -e "$SRC/$f" ] && install -m644 "$SRC/$f" "$DEST/$f"
done
for f in "${kept[@]}"; do say "kept your $f; the new version is $f.new"; done

# OpenLinkHub's data, once (only while EverHub has no config.json of its own)
if [ -n "$OLH_DATA" ] && [ -d "$OLH_DATA" ] && [ ! -f "$DEST/config.json" ]; then
	if [ -r "$OLH_DATA/config.json" ]; then
		EVERHUB_OWNER="" "$DEST/migrate-from-openlinkhub.sh" "$OLH_DATA" "$DEST" || say "some of OpenLinkHub's files could not be copied (see above)"
	else
		# a system install keeps its data readable by its own user only: copied as root, then handed to you
		EVERHUB_OWNER="$(id -un):$(id -gn)" priv "$DEST/migrate-from-openlinkhub.sh" "$OLH_DATA" "$DEST" \
			|| say "some of OpenLinkHub's files could not be copied (see above)"
	fi
fi

# ------------------------------------------------------- group, udev, lingering -------------------------------------------------------
# remembered in the installation, so uninstall.sh takes back what this script added (and nothing else)
LINGER_ON=0
if [ "$LINGER" = 1 ] && [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null || echo no)" != yes ]; then
	if ask "Start EverHub at boot, before you log in (lingering of your user)? Otherwise it starts when you log in." y; then LINGER_ON=1; fi
fi
NEW_GROUP=0
getent group "$GROUP" >/dev/null 2>&1 || NEW_GROUP=1
what="group $GROUP, udev rules"
[ "$LINGER_ON" = 1 ] && what+=", lingering"
say "the next step needs administrator rights ($what)"
# shellcheck disable=SC2016
priv bash -c '
	set -e
	user=$1 group=$2 rules=$3 dir=$4 linger=$5 oldrules=$6 battery=$7 modules=$8
	getent group "$group" >/dev/null 2>&1 || groupadd --system "$group"
	id -nG "$user" | tr " " "\n" | grep -qx "$group" || usermod -aG "$group" "$user"
	if [ "$oldrules" = 1 ] && [ -f "$dir/99-openlinkhub.rules" ]; then
		mv -f "$dir/99-openlinkhub.rules" "$dir/99-openlinkhub.rules.off-by-everhub"
	fi
	mkdir -p "$dir"
	install -m644 "$rules" "$dir/99-everhub.rules"
	install -m644 "$battery" "$dir/72-everhub-battery.rules"
	mkdir -p "$modules"
	echo uhid >"$modules/everhub.conf"
	modprobe uhid || true
	udevadm control --reload-rules
	udevadm trigger
	if [ "$linger" = 1 ]; then loginctl enable-linger "$user"; fi
' everhub-install "$(id -un)" "$GROUP" "$DEST/99-everhub.rules" "$RULES_DIR" "$LINGER_ON" "$OLH_RULES" \
	"$DEST/72-everhub-battery.rules" "$MODULES_DIR"
[ "$NEW_GROUP" = 1 ] && : >"$DEST/.group-by-everhub"
[ "$LINGER_ON" = 1 ] && : >"$DEST/.linger-by-everhub"
[ "$OLH_RULES" = 1 ] && : >"$DEST/.openlinkhub-rules-by-everhub"

# ---------------------------------------------------------------- units ----------------------------------------------------------------
mkdir -p "$UNIT_DIR"
install -m644 "$SRC/everhub.service" "$UNIT_DIR/everhub.service"
install -m644 "$SRC/everhub-autostart.service" "$UNIT_DIR/everhub-autostart.service"
systemctl --user daemon-reload
systemctl --user enable everhub-autostart.service >/dev/null 2>&1

# the devices belong to the group everhub: a session that does not have the group yet cannot reach them before a restart
if id -nG | tr ' ' '\n' | grep -qx "$GROUP"; then
	systemctl --user start everhub.service
	say "EverHub $VERSION is running: open http://127.0.0.1:$PORT"
else
	say "EverHub $VERSION is installed. Restart the computer once: you are now in the group $GROUP, which gives"
	say "EverHub access to the devices, and that takes effect with the next start. Then open http://127.0.0.1:$PORT"
fi
say "logs: journalctl --user -u everhub   ·   remove: $DEST/uninstall.sh"
