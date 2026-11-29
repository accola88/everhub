#!/usr/bin/env bash
# Adds the SCUF OMEGA ids to the installed OpenLinkHub udev rule, in the same format as all other devices:
#   sudo bash omega-udev.sh
# 3a28 = controller on the cable, 3a29 = receiver without controller, 3a2a = receiver with controller (PC mode).
# A copy of the rule file is kept as 99-openlinkhub.rules.bak-omega (udev only reads *.rules).
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "Bitte mit sudo starten: sudo bash $0"; exit 1; }
RULES=/etc/udev/rules.d/99-openlinkhub.rules
[ -f "$RULES" ] || { echo "$RULES fehlt – ist OpenLinkHub installiert?"; exit 1; }

cp -a "$RULES" "$RULES.bak-omega"
added=0
for pid in 3a28 3a29 3a2a; do
  if ! grep -q "ATTRS{idProduct}==\"$pid\"" "$RULES"; then
    echo "SUBSYSTEMS==\"usb\", ATTRS{idVendor}==\"1b1c\", ATTRS{idProduct}==\"$pid\", MODE=\"0660\", OWNER=\"openlinkhub\"" >> "$RULES"
    added=$((added + 1))
  fi
done
echo "$added Zeile(n) ergänzt, Sicherung: $RULES.bak-omega"

udevadm control --reload-rules
udevadm trigger --action=change --subsystem-match=hidraw
sleep 1
for h in /sys/class/hidraw/hidraw*; do
  if grep -qiE "HID_ID=.*:00001B1C:00003A2[89A]" "$h/device/uevent" 2>/dev/null; then
    ls -l "/dev/$(basename "$h")"
  fi
done
