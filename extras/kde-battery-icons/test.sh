#!/bin/bash
# Test of kde-battery-icons against a fake home and fake system themes (stub kreadconfig6 / plasma-apply-icontheme):
# nothing outside a temporary directory is touched.   bash extras/kde-battery-icons/test.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
TMP=$(mktemp -d)
trap 'rm -rf -- "$TMP"' EXIT
fail=0; n=0
ok() { n=$((n + 1)); }
bad() { n=$((n + 1)); fail=$((fail + 1)); echo "FAIL: $*"; }
has() { [ -e "$1" ] && ok || bad "missing: ${1#"$TMP"/}"; }
hasnot() { [ ! -e "$1" ] && ok || bad "must not exist: ${1#"$TMP"/}"; }

export HOME="$TMP/home" XDG_DATA_HOME="$TMP/home/.local/share" XDG_STATE_HOME="$TMP/home/.local/state" \
	XDG_CACHE_HOME="$TMP/home/.cache" XDG_DATA_DIRS="$TMP/sys"
mkdir -p "$TMP/bin" "$XDG_DATA_HOME/icons" "$XDG_CACHE_HOME" "$TMP/sys/icons/breeze-dark"
printf '[Icon Theme]\nName=Breeze Dark\nDirectories=devices/22\n\n[devices/22]\nSize=22\nContext=Devices\nType=Fixed\n' \
	>"$TMP/sys/icons/breeze-dark/index.theme"
cat >"$TMP/bin/kreadconfig6" <<'EOF'
#!/bin/bash
cat "$HOME/theme" 2>/dev/null
EOF
cat >"$TMP/bin/plasma-apply-icontheme" <<'EOF'
#!/bin/bash
echo "$1" >"$HOME/theme"; echo "apply $1" >>"$HOME/calls"
EOF
chmod +x "$TMP/bin/"*
export PATH="$TMP/bin:$PATH"
T="$HERE/kde-battery-icons"

# 1. a theme in the home folder: the icons go into it, three folders in its index.theme, taken out again exactly
mkdir -p "$XDG_DATA_HOME/icons/Mine"
orig=$'[Icon Theme]\nName=Mine\nInherits=breeze-dark\nDirectories=devices/16,devices/22\n\n[devices/16]\nSize=16\nContext=Devices\nType=Fixed\n\n[devices/22]\nSize=22\nContext=Devices\nType=Fixed\n'
printf '%s' "$orig" >"$XDG_DATA_HOME/icons/Mine/index.theme"
echo Mine >"$HOME/theme"; : >"$XDG_CACHE_HOME/icon-cache.kcache"
python3 "$T" install >/dev/null || bad "install into the own theme failed"
for s in 16 22 24; do for i in input-mouse-battery input-gaming-battery audio-headset-battery input-keyboard-battery; do
	has "$XDG_DATA_HOME/icons/Mine/everhub-battery/$s/$i.svg"; has "$XDG_DATA_HOME/icons/Mine/everhub-battery/$s/$i-symbolic.svg"
done; done
grep -qx 'Directories=devices/16,devices/22,everhub-battery/16,everhub-battery/22,everhub-battery/24' "$XDG_DATA_HOME/icons/Mine/index.theme" \
	&& ok || bad "Directories: $(grep '^Directories' "$XDG_DATA_HOME/icons/Mine/index.theme")"
grep -q '^\[everhub-battery/24\]' "$XDG_DATA_HOME/icons/Mine/index.theme" && ok || bad "no section for 24"
hasnot "$XDG_CACHE_HOME/icon-cache.kcache"; hasnot "$HOME/calls"
python3 "$T" install >/dev/null || bad "second install failed"
[ "$(grep -c 'everhub-battery/16' "$XDG_DATA_HOME/icons/Mine/index.theme")" = 2 ] && ok || bad "second install added the folders twice"
python3 "$T" uninstall >/dev/null || bad "uninstall from the own theme failed"
hasnot "$XDG_DATA_HOME/icons/Mine/everhub-battery"
[ "$(cat "$XDG_DATA_HOME/icons/Mine/index.theme")" = "$(printf '%s' "$orig")" ] && ok || bad "index.theme not as before: $(cat "$XDG_DATA_HOME/icons/Mine/index.theme")"
hasnot "$XDG_STATE_HOME/everhub-kde-battery-icons.json"

# 2. a theme of the system: not touched; a small theme in the home folder that inherits it, switched on and back
echo breeze-dark >"$HOME/theme"
sys_before=$(cat "$TMP/sys/icons/breeze-dark/index.theme")
python3 "$T" install >/dev/null || bad "install over the system theme failed"
O="$XDG_DATA_HOME/icons/breeze-dark-everhub"
has "$O/everhub-battery/22/input-gaming-battery.svg"
grep -qx 'Inherits=breeze-dark,hicolor' "$O/index.theme" && ok || bad "overlay does not inherit breeze-dark"
grep -qx 'Directories=everhub-battery/16,everhub-battery/22,everhub-battery/24' "$O/index.theme" && ok || bad "overlay Directories"
[ "$(cat "$HOME/theme")" = breeze-dark-everhub ] && ok || bad "overlay not switched on"
[ "$(cat "$TMP/sys/icons/breeze-dark/index.theme")" = "$sys_before" ] && ok || bad "the system theme was changed"
python3 "$T" uninstall >/dev/null || bad "uninstall of the overlay failed"
hasnot "$O"; [ "$(cat "$HOME/theme")" = breeze-dark ] && ok || bad "theme not switched back"

# 3. nothing installed: uninstall changes nothing; an unknown theme: install changes nothing
python3 "$T" uninstall >/dev/null || bad "uninstall without installation failed"
echo nosuchtheme >"$HOME/theme"
python3 "$T" install >/dev/null 2>&1 && bad "install with an unknown theme succeeded" || ok
hasnot "$XDG_STATE_HOME/everhub-kde-battery-icons.json"

echo "kde-battery-icons: $n checks, $fail failed"
[ "$fail" -eq 0 ]
