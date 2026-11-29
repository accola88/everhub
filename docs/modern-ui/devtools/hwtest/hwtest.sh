#!/usr/bin/env bash
# Hardware test of the modern UI fork:  sudo bash hwtest.sh
#
#  1. measures the installed service (GET only, 30 s) and notes its devices
#  2. copies /var/lib/openlinkhub to /var/lib/openlinkhub-forktest and adds the fork's files to the COPY
#  3. stops openlinkhub.service and starts the fork as user openlinkhub on the copy
#  4. runs hwtest.py (watchdog: pump, coolant, CPU temperature, fork reachable; at most 20 minutes)
#  5. ALWAYS stops the fork and starts openlinkhub.service again: at the end, on errors, on Ctrl+C
#
# Your data in /var/lib/openlinkhub is only read. The copy stays for a look afterwards and is replaced next time.
set -uo pipefail
# "sudo bash hwtest.sh lcd": short run, only the LCD with a GIF + overlays and its memory after 2.5 minutes
export HWONLY="${1:-}"
case "$HWONLY" in omega*) echo "OMEGA-Tests nur noch mit singletest.sh (dein Dienst bleibt dabei an): sudo bash $(dirname "$0")/singletest.sh $HWONLY"; exit 1 ;; esac

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../../../.." && pwd)
ORIG=/var/lib/openlinkhub
TEST=/var/lib/openlinkhub-forktest
SERVICE=openlinkhub.service
RUNAS=openlinkhub
LOG="$HERE/hwtest.log"
RESULT="$HERE/hwtest-result.json"
FORK_PID=""
RESTORED=0

say() { echo "$(date +%H:%M:%S) $*" | tee -a "$LOG"; }

[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten: sudo bash $0"; exit 1; }
[ -x "$HERE/openlinkhub-fork" ] || { echo "Fork fehlt: $HERE/openlinkhub-fork"; exit 1; }
systemctl is-active --quiet "$SERVICE" || { echo "$SERVICE läuft nicht – Test nur mit laufendem Original-Dienst"; exit 1; }
id "$RUNAS" >/dev/null 2>&1 || { echo "Benutzer $RUNAS fehlt"; exit 1; }
: > "$LOG"

restore() {
  [ "$RESTORED" = 1 ] && return
  RESTORED=1
  trap - EXIT INT TERM
  say "== Zurück zum Original-Dienst"
  if [ -n "$FORK_PID" ]; then
    pkill -TERM -x olh-fork 2>/dev/null
    for _ in $(seq 1 20); do pgrep -x olh-fork >/dev/null || break; sleep 0.5; done
    pkill -KILL -x olh-fork 2>/dev/null
  fi
  systemctl start "$SERVICE"
  for _ in $(seq 1 40); do
    if systemctl is-active --quiet "$SERVICE" && curl -s -o /dev/null http://127.0.0.1:27003/api/devices/; then break; fi
    sleep 1
  done
  if systemctl is-active --quiet "$SERVICE"; then say "Original-Dienst läuft wieder."; else say "!! $SERVICE startet nicht – bitte: sudo systemctl start $SERVICE"; fi
  cp -f "$TEST/fork.out" "$HERE/fork.out" 2>/dev/null
  [ -n "${SUDO_USER:-}" ] && chown "$SUDO_USER": "$LOG" "$RESULT" "$HERE/fork.out" "$HERE/hw-original.json" 2>/dev/null
}
trap restore EXIT INT TERM

say "== 1 Original-Dienst messen (nur lesen, 30 s)"
HWLOG="$LOG" python3 "$HERE/hwtest.py" snapshot "$HERE/hw-original.json" || { say "Messung fehlgeschlagen – nichts geändert."; trap - EXIT; exit 1; }

say "== 2 Kopie der Daten anlegen: $TEST"
if [ "$TEST" = /var/lib/openlinkhub-forktest ] && [ -d "$TEST" ]; then rm -rf -- /var/lib/openlinkhub-forktest; fi
cp -a "$ORIG" "$TEST" || { say "Kopie fehlgeschlagen – nichts geändert."; trap - EXIT; exit 1; }
# the fork's files into the COPY: web pages, static files (new UI), keyboard layouts, languages
cp -r "$REPO/static/." "$TEST/static/" && cp -r "$REPO/web/." "$TEST/web/" \
  && cp "$REPO"/database/keyboard/*.json "$TEST/database/keyboard/" && cp "$REPO"/database/language/*.json "$TEST/database/language/" \
  && install -m 755 "$HERE/openlinkhub-fork" "$TEST/olh-fork" || { say "Kopieren der Fork-Dateien fehlgeschlagen – nichts geändert."; trap - EXIT; exit 1; }
chown -R "$RUNAS:$RUNAS" "$TEST"

say "== 3 Original-Dienst anhalten, Fork starten"
systemctl stop "$SERVICE"
runuser -u "$RUNAS" -- bash -c "cd '$TEST' && exec ./olh-fork" > "$TEST/fork.out" 2>&1 &
FORK_PID=$!
say "Fork läuft (PID $FORK_PID). Abbruch jederzeit mit Strg+C – danach läuft sofort wieder das Original."

say "== 4 Tests"
REPO="$REPO" HWLOG="$LOG" HWRESULT="$RESULT" timeout --foreground 1200 python3 "$HERE/hwtest.py" run "$HERE/hw-original.json"
CODE=$?
case $CODE in
  0) say "Tests durchgelaufen." ;;
  3) say "Vom Wächter abgebrochen." ;;
  124) say "Zeitgrenze (20 min) erreicht – abgebrochen." ;;
  *) say "Tests mit Fehler beendet (Code $CODE)." ;;
esac
restore
say "Protokoll: $LOG  –  Ergebnis: $RESULT"
exit $CODE
