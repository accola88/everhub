#!/bin/bash
# Test of migrate-from-openlinkhub.sh against temporary fake directory trees (no real path is touched, no root needed):
#   bash packaging/arch/test-migrate.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$HERE/migrate-from-openlinkhub.sh"
TMP=$(mktemp -d)
trap 'rm -rf -- "$TMP"' EXIT
export EVERHUB_OWNER=""   # no chown: the test does not run as root
fail=0; n=0
ok() { n=$((n + 1)); }
bad() { n=$((n + 1)); fail=$((fail + 1)); echo "FAIL: $*"; }
has() { [ -f "$1" ] && ok || bad "missing: ${1#"$TMP"/}"; }
hasnot() { [ ! -e "$1" ] && ok || bad "must not exist: ${1#"$TMP"/}"; }
same() { [ "$(cat "$1" 2>/dev/null)" = "$2" ] && ok || bad "${1#"$TMP"/} is '$(cat "$1" 2>/dev/null)', want '$2'"; }
snapshot() { (cd "$1" && find . -print0 | sort -z | xargs -0 -r stat -c '%n %s %Y %a' && find . -type f -print0 | sort -z | xargs -0 -r sha256sum); }

# a fake OpenLinkHub data directory, a fake package tree as the package installs it
mk_src() {
	local s=$1
	mkdir -p "$s"/{static/js,web,certificates,database/{profiles,rgb,temperatures,macros,key-assignments,led,apps,lcd/images,keyboard,language,external,applications}}
	echo '{"listenPort":27003,"marker":"user-config"}' > "$s/config.json"
	echo '{"languageCode":"de_DE"}' > "$s/dashboard.json"
	echo '{"x":1}' > "$s/display.json"
	echo 'log text' > "$s/stdout.log"
	echo shipped-js > "$s/static/js/app.js"
	echo shipped-html > "$s/web/index.html"
	echo cert > "$s/certificates/cert.pem"
	echo '{"user":"profile"}' > "$s/database/profiles/My Profile.json"      # a name with a space
	echo '{"user":"rgb"}' > "$s/database/rgb/mine.json"
	echo '{"user":"curve"}' > "$s/database/temperatures/curve.json"
	echo '{"user":"macro"}' > "$s/database/macros/1.json"
	echo '{"user":"keys"}' > "$s/database/key-assignments/k100.json"
	echo '{"user":"led"}' > "$s/database/led/x.json"
	echo '{"user":"app"}' > "$s/database/apps/game.json"
	echo '{"sched":true}' > "$s/database/scheduler.json"
	echo '{"audio":true}' > "$s/database/audio.json"
	echo '{"arc":true}' > "$s/database/lcd/arc.json"
	echo gif-by-user > "$s/database/lcd/images/mine.gif"
	echo OLD-SHIPPED > "$s/database/lcd/images/openlinkhub.gif"             # also shipped by the package
	echo OLD-SHIPPED > "$s/database/rgb.json"
	echo OLD-LAYOUT > "$s/database/keyboard/k100.json"
	echo OLD-LANG > "$s/database/language/en_US.json"
	echo OLD-EXT > "$s/database/external/lsh.json"
	echo user-app-def > "$s/database/applications/mygame.json"             # a definition the user added
	touch "$s/database/profiles/.gitkeep"
}
mk_dst() {   # what the package has installed already: shipped files only
	local d=$1
	mkdir -p "$d"/{static/js,web,database/{profiles,rgb,temperatures,macros,key-assignments,led,apps,lcd/images,keyboard,language,external,applications}}
	echo NEW-JS > "$d/static/js/app.js"
	echo NEW-HTML > "$d/web/login.html"
	echo NEW-SHIPPED > "$d/database/lcd/images/openlinkhub.gif"
	echo NEW-SHIPPED > "$d/database/rgb.json"
	echo NEW-LAYOUT > "$d/database/keyboard/k100.json"
	echo NEW-LANG > "$d/database/language/en_US.json"
	echo NEW-EXT > "$d/database/external/lsh.json"
}

# ---- 1. migration copies the user data and nothing else
S=$TMP/t1/openlinkhub; D=$TMP/t1/everhub; mk_src "$S"; mk_dst "$D"
before=$(snapshot "$S")
out=$(bash "$SCRIPT" "$S" "$D" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "exit status $rc: $out"
for f in config.json dashboard.json display.json certificates/cert.pem database/profiles/My\ Profile.json database/rgb/mine.json \
         database/temperatures/curve.json database/macros/1.json database/key-assignments/k100.json database/led/x.json \
         database/apps/game.json database/scheduler.json database/audio.json database/lcd/arc.json database/lcd/images/mine.gif \
         database/applications/mygame.json; do
	has "$D/$f"
done
same "$D/config.json" '{"listenPort":27003,"marker":"user-config"}'
same "$D/database/profiles/My Profile.json" '{"user":"profile"}'
hasnot "$D/stdout.log"                       # not user data
hasnot "$D/database/profiles/.gitkeep"
same "$D/static/js/app.js" NEW-JS            # shipped files are not replaced by the old ones
same "$D/web/login.html" NEW-HTML
hasnot "$D/web/index.html"
same "$D/database/rgb.json" NEW-SHIPPED
same "$D/database/lcd/images/openlinkhub.gif" NEW-SHIPPED
same "$D/database/keyboard/k100.json" NEW-LAYOUT
same "$D/database/language/en_US.json" NEW-LANG
same "$D/database/external/lsh.json" NEW-EXT
[ "$(snapshot "$S")" = "$before" ] && ok || bad "the source directory changed"
case "$out" in *"left untouched"*) ok ;; *) bad "output does not say the source was left untouched: $out" ;; esac
case "$out" in *config.json*) ok ;; *) bad "output does not list what was copied: $out" ;; esac

# ---- 2. a second run does nothing (EverHub has data now), and user data of EverHub is never overwritten
echo '{"marker":"changed-in-everhub"}' > "$D/config.json"
echo '{"user":"edited"}' > "$D/database/profiles/My Profile.json"
out=$(bash "$SCRIPT" "$S" "$D" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "second run: exit status $rc"
same "$D/config.json" '{"marker":"changed-in-everhub"}'
same "$D/database/profiles/My Profile.json" '{"user":"edited"}'
case "$out" in *"has data already"*) ok ;; *) bad "second run: $out" ;; esac

# ---- 3. no source, empty source, source without config.json
D=$TMP/t3/everhub; mk_dst "$D"
out=$(bash "$SCRIPT" "$TMP/t3/does-not-exist" "$D" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "no source: exit status $rc"; hasnot "$D/config.json"
mkdir -p "$TMP/t3/empty"
out=$(bash "$SCRIPT" "$TMP/t3/empty" "$D" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "empty source: exit status $rc"; hasnot "$D/config.json"
mk_src "$TMP/t3/noconfig"; rm "$TMP/t3/noconfig/config.json"
out=$(bash "$SCRIPT" "$TMP/t3/noconfig" "$D" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "source without config.json: exit status $rc"; hasnot "$D/config.json"; hasnot "$D/dashboard.json"

# ---- 4. a target directory that does not exist yet is created
S=$TMP/t4/openlinkhub; mk_src "$S"
out=$(bash "$SCRIPT" "$S" "$TMP/t4/new/everhub" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "new target: exit status $rc: $out"; has "$TMP/t4/new/everhub/config.json"; has "$TMP/t4/new/everhub/database/profiles/My Profile.json"

# ---- 5. the same directory twice (also through a symbolic link): its config.json is there, so nothing is copied or changed
S=$TMP/t5/openlinkhub; mk_src "$S"; ln -s "$S" "$TMP/t5/link"; before=$(snapshot "$S")
out=$(bash "$SCRIPT" "$S" "$TMP/t5/link" 2>&1); rc=$?
[ "$rc" = 0 ] && ok || bad "same directory: exit status $rc"
[ "$(snapshot "$S")" = "$before" ] && ok || bad "same directory: the data changed"

# ---- 6. a symbolic link in the old data is not followed
S=$TMP/t6/openlinkhub; D=$TMP/t6/everhub; mk_src "$S"; mk_dst "$D"
echo secret > "$TMP/t6/outside.txt"
ln -s "$TMP/t6/outside.txt" "$S/database/profiles/link.json"
ln -s "$TMP/t6/outside.txt" "$S/linked.json"
bash "$SCRIPT" "$S" "$D" >/dev/null 2>&1
hasnot "$D/database/profiles/link.json"; hasnot "$D/linked.json"; has "$D/config.json"

# ---- 7. an unwritable target is reported, not hidden
if [ "$(id -u)" != 0 ]; then
	S=$TMP/t7/openlinkhub; D=$TMP/t7/everhub; mk_src "$S"; mk_dst "$D"; chmod 555 "$D"
	out=$(bash "$SCRIPT" "$S" "$D" 2>&1); rc=$?
	chmod 755 "$D"
	[ "$rc" != 0 ] && ok || bad "unwritable target: exit status $rc, want an error"
fi

# ---- 8. the sign-in page title: upstream's default becomes EverHub in the copy, a chosen title stays, the source is unchanged
S=$TMP/t8/openlinkhub; D=$TMP/t8/everhub; mk_src "$S"; mk_dst "$D"
echo '{"languageCode":"de_DE","pageTitle": "OPENLINKHUB WebUI"}' > "$S/dashboard.json"
bash "$SCRIPT" "$S" "$D" >/dev/null 2>&1
grep -q '"pageTitle": "EverHub"' "$D/dashboard.json" && ok || bad "default page title not renamed: $(cat "$D/dashboard.json")"
grep -q 'OPENLINKHUB WebUI' "$S/dashboard.json" && ok || bad "source dashboard.json was changed"
S=$TMP/t9/openlinkhub; D=$TMP/t9/everhub; mk_src "$S"; mk_dst "$D"
echo '{"pageTitle":"Mein PC"}' > "$S/dashboard.json"
bash "$SCRIPT" "$S" "$D" >/dev/null 2>&1
grep -q '"pageTitle":"Mein PC"' "$D/dashboard.json" && ok || bad "a chosen page title was changed"

echo "$n checks, $fail failed"
[ "$fail" = 0 ]
