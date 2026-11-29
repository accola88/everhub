#!/usr/bin/env bash
# Safe test of ONE new device (SCUF OMEGA) – the installed OpenLinkHub service is NEVER stopped or touched:
#   sudo bash singletest.sh omega|omegalive|omegacable|omegaremap|omegasettings|omegainfo
#   sudo bash singletest.sh omegaui   – only start the fork (OMEGA only, port 27020) to try the modern UI by hand
#   sudo bash singletest.sh sabreui   – only start the fork (SABRE v3 PRO only, port 27020), read-only stage 1
#
#  1. copies /var/lib/openlinkhub to /var/lib/openlinkhub-singletest (the original is only read)
#  2. in the COPY: every device except the ids of the device under test is excluded, memory / motherboard / OpenRGB /
#     virtual gamepad are off, the copy listens on port 27020
#  3. starts the fork on the copy as user openlinkhub NEXT TO the running service and runs hwtest.py against it
#  4. at the end (also on errors or Ctrl+C) only the fork is stopped – nothing else to switch back
set -uo pipefail
MODE="${1:-omega}"
case "$MODE" in omega|omegalive|omegacable|omegaremap|omegasettings|omegainfo|omegaui|sabreui) ;; *) echo "Modus? omega|omegalive|omegacable|omegaremap|omegasettings|omegainfo|omegaui|sabreui"; exit 1 ;; esac
# ids of the device under test (everything else is excluded in the copy)
case "$MODE" in
  sabre*) KEEP="11071,11074"; DEVNAME="SABRE v3 PRO" ;;        # cable (2b3f), receiver (2b42)
  *)      KEEP="14888,14889,14890"; DEVNAME="SCUF OMEGA" ;;   # cable, receiver, receiver with controller
esac

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../../../.." && pwd)
ORIG=/var/lib/openlinkhub
TEST=/var/lib/openlinkhub-singletest
RUNAS=openlinkhub
PORT=27020
LOG="$HERE/singletest.log"
RESULT="$HERE/singletest-result.json"
FORK_PID=""

say() { echo "$(date +%H:%M:%S) $*" | tee -a "$LOG"; }

[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten: sudo bash $0 $MODE"; exit 1; }
[ -x "$HERE/openlinkhub-fork" ] || { echo "Fork fehlt: $HERE/openlinkhub-fork"; exit 1; }
id "$RUNAS" >/dev/null 2>&1 || { echo "Benutzer $RUNAS fehlt"; exit 1; }
if curl -s -o /dev/null "http://127.0.0.1:$PORT/"; then echo "Port $PORT ist belegt – läuft noch ein Test?"; exit 1; fi
: > "$LOG"

stop_fork() {
  trap - EXIT INT TERM
  if [ -n "$FORK_PID" ]; then
    kill -TERM "$FORK_PID" 2>/dev/null
    for _ in $(seq 1 20); do kill -0 "$FORK_PID" 2>/dev/null || break; sleep 0.5; done
    kill -KILL "$FORK_PID" 2>/dev/null
    pkill -TERM -f "$TEST/olh-fork" 2>/dev/null
    say "Testkopie beendet. Dein OpenLinkHub-Dienst lief die ganze Zeit unverändert weiter."
  fi
  cp -f "$TEST/fork.out" "$HERE/singletest-fork.out" 2>/dev/null
  [ -n "${SUDO_USER:-}" ] && chown "$SUDO_USER": "$LOG" "$RESULT" "$HERE/singletest-fork.out" 2>/dev/null
}
trap stop_fork EXIT INT TERM

say "== 1 Kopie der Daten anlegen: $TEST (Original nur gelesen)"
[ -d "$TEST" ] && rm -rf -- /var/lib/openlinkhub-singletest
cp -a "$ORIG" "$TEST" || { say "Kopie fehlgeschlagen – nichts geändert."; exit 1; }
cp -r "$REPO/static/." "$TEST/static/" && cp -r "$REPO/web/." "$TEST/web/" \
  && cp "$REPO"/database/language/*.json "$TEST/database/language/" \
  && install -m 755 "$HERE/openlinkhub-fork" "$TEST/olh-fork" || { say "Kopieren der Fork-Dateien fehlgeschlagen."; exit 1; }

say "== 2 Kopie auf $DEVNAME beschränken (alle anderen Geräte ausgeschlossen, Port $PORT)"
python3 -I - "$REPO/src/devices/devices.go" "$TEST/config.json" "$PORT" "$KEEP" <<'EOF' || { say "Konfiguration der Kopie fehlgeschlagen."; exit 1; }
import json, re, sys
src, cfg_path, port = sys.argv[1], sys.argv[2], int(sys.argv[3])
code = open(src).read()
table = code[code.index('var deviceRegisterMap'):]
table = table[:table.index('\n}\n')]
ids = {int(m) for m in re.findall(r'^\s*(\d+):\s*\{', table, re.M)}
legacy = re.search(r'legacyDevices\s*=\s*\[\]uint16\{([^}]*)\}', code)
if legacy:
    ids |= {int(x) for x in re.findall(r'\d+', legacy.group(1))}
keep = {int(x) for x in sys.argv[4].split(',')}
if not keep <= ids:
    raise SystemExit(f'ids {sorted(keep - ids)} not found in devices.go')
cfg = json.load(open(cfg_path))
cfg.update({'listenPort': port, 'memory': False, 'enableMotherboard': False, 'enableOpenRGBTargetServer': False,
            'enableGamepad': False, 'exclude': sorted(ids - keep)})
json.dump(cfg, open(cfg_path, 'w'), indent=2)
print(f'{len(ids - keep)} Gerätekennungen ausgeschlossen, nur {sorted(keep)} erlaubt')
EOF
chown -R "$RUNAS:$RUNAS" "$TEST"

say "== 3 Testkopie neben deinem Dienst starten"
runuser -u "$RUNAS" -- bash -c "cd '$TEST' && exec ./olh-fork" > "$TEST/fork.out" 2>&1 &
FORK_PID=$!
for _ in $(seq 1 30); do curl -s -o /dev/null "http://127.0.0.1:$PORT/api/devices/" && break; sleep 1; done
say "Testkopie läuft (PID $FORK_PID) auf Port $PORT."

if [ "$MODE" = omegaui ] || [ "$MODE" = sabreui ]; then
  say "== 4 Oberfläche zum Ausprobieren: http://127.0.0.1:$PORT/ui/  (nur $DEVNAME, dein Dienst läuft weiter auf 27003)"
  read -r -p "Zum Beenden Enter drücken … " _
  stop_fork
  say "Protokoll: $LOG, Ausgabe des Forks: $HERE/singletest-fork.out"
  exit 0
fi

say "== 4 Test $MODE"
HWBASE="http://127.0.0.1:$PORT" HWSAFE=1 HWONLY="$MODE" REPO="$REPO" HWLOG="$LOG" HWRESULT="$RESULT" \
  timeout --foreground 1200 python3 "$HERE/hwtest.py" run /dev/null
CODE=$?
stop_fork
say "Protokoll: $LOG"
exit $CODE
