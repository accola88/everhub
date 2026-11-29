#!/bin/bash
# Copies the user data of an installed OpenLinkHub to EverHub, once. The package runs it after the first installation.
#
#   migrate-from-openlinkhub [SOURCE [TARGET]]
#
#   SOURCE  data directory of OpenLinkHub (default /var/lib/openlinkhub); it is only read, never changed
#   TARGET  data directory of EverHub (default /var/lib/everhub)
#   EVERHUB_OWNER  owner of the copied files, default everhub:everhub; empty: do not change owners (tests)
#
# Nothing is copied when SOURCE does not exist or has no config.json (OpenLinkHub never ran), or when TARGET has a
# config.json already (EverHub has data of its own; it is never overwritten). That also covers SOURCE and TARGET being
# the same directory.
#
# What is copied (user data):
#   config.json and every other *.json next to it (dashboard, display, the UI layout ...), certificates/,
#   database/{apps,key-assignments,led,macros,profiles,rgb,temperatures}/   (everything in them: profiles, macros ...),
#   every other file below database/ that the package does not ship itself (scheduler.json, audio.json, lcd/*.json,
#   uploaded LCD images ...). A file the package ships keeps the shipped version.
# What is not copied: static/, web/ and the shipped database files; EverHub brings its own.
set -u

SRC=${1:-/var/lib/openlinkhub}
DST=${2:-/var/lib/everhub}
OWNER=${EVERHUB_OWNER-everhub:everhub}

say() { printf 'EverHub: %s\n' "$*"; }

# directories below database/ that hold nothing but user data: every file in them is copied
USER_DIRS="apps key-assignments led macros profiles rgb temperatures"

if [ ! -d "$SRC" ]; then
	say "no OpenLinkHub data in $SRC, nothing to migrate."
	exit 0
fi
if [ ! -f "$SRC/config.json" ]; then
	say "$SRC has no config.json (OpenLinkHub never ran), nothing to migrate."
	exit 0
fi
if [ -f "$DST/config.json" ]; then
	say "$DST has data already, nothing copied. $SRC stays as it is."
	exit 0
fi
mkdir -p "$DST" || exit 1

failed=0
copied_root=()
declare -A copied_dir=()

# copy_file SRC-FILE DST-FILE: regular files only (a symbolic link in the old data is not followed), parents are created
copy_file() {
	[ -f "$1" ] && [ ! -L "$1" ] || return 0
	mkdir -p -- "$(dirname -- "$2")" && cp -p -- "$1" "$2" || { say "could not copy $1"; failed=1; return 1; }
}

# 1. config.json and the other *.json files next to it
for f in "$SRC"/*.json; do
	[ -f "$f" ] && [ ! -L "$f" ] || continue
	copy_file "$f" "$DST/$(basename -- "$f")" && copied_root+=("$(basename -- "$f")")
done
# the page title of the sign-in page: the copy gets the new name while it still has upstream's default (a title the
# user chose stays); only the copy in the new directory is changed
if [ -f "$DST/dashboard.json" ]; then
	sed -E -i 's/("pageTitle"[[:space:]]*:[[:space:]]*)"OPENLINKHUB WebUI"/\1"EverHub"/' -- "$DST/dashboard.json" \
		|| { say "could not set the page title in $DST/dashboard.json"; failed=1; }
fi

# 2. certificates (the key of the optional sign-in)
if [ -d "$SRC/certificates" ] && [ ! -L "$SRC/certificates" ]; then
	while IFS= read -r -d '' f; do
		rel=${f#"$SRC"/}
		copy_file "$f" "$DST/$rel" && copied_dir[certificates]=$(( ${copied_dir[certificates]:-0} + 1 ))
	done < <(find "$SRC/certificates" -type f -print0)
fi

# 3. database/: the user directories completely, everything else only when the target has not got the file
if [ -d "$SRC/database" ] && [ ! -L "$SRC/database" ]; then
	while IFS= read -r -d '' f; do
		rel=${f#"$SRC/database"/}
		top=${rel%%/*}
		target="$DST/database/$rel"
		keep=0
		case " $USER_DIRS " in *" $top "*) ;; *) [ -e "$target" ] && keep=1 ;; esac
		[ "$keep" = 1 ] && continue
		[ "$(basename -- "$f")" = .gitkeep ] && continue
		if copy_file "$f" "$target"; then
			case " $USER_DIRS " in *" $top "*) group="database/$top" ;; *) group="database (other)" ;; esac
			copied_dir[$group]=$(( ${copied_dir[$group]:-0} + 1 ))
		fi
	done < <(find "$SRC/database" -type f -print0)
fi

# 4. owner: the service user must be able to write what was copied
if [ -n "$OWNER" ]; then
	if id "${OWNER%%:*}" >/dev/null 2>&1; then
		chown -R "$OWNER" -- "$DST" || { say "could not set the owner $OWNER on $DST"; failed=1; }
	else
		say "the user ${OWNER%%:*} does not exist yet; the owner is repaired when systemd-tmpfiles runs (next boot)."
	fi
fi

say "copied the data of OpenLinkHub from $SRC to $DST:"
if [ "${#copied_root[@]}" -gt 0 ]; then say "  ${copied_root[*]}"; fi
for group in "${!copied_dir[@]}"; do say "  ${copied_dir[$group]} file(s) in $group"; done | sort
say "$SRC was left untouched (only read)."
[ "$failed" = 0 ] || { say "some files could not be copied, see above."; exit 1; }
exit 0
