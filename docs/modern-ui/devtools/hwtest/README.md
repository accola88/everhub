# Hardware test of the fork

    sudo bash hwtest.sh        # everything (~10 min)
    sudo bash hwtest.sh lcd    # short: only the LCD with GIF + overlays and the memory after 2.5 minutes

Single new devices (SCUF OMEGA) are tested WITHOUT stopping the installed service:

    sudo bash singletest.sh omega|omegalive|omegacable|omegaremap|omegasettings|omegainfo

It runs the fork next to the service on port 27020, on a copy in which every device except the OMEGA is
excluded (memory, motherboard, OpenRGB and the virtual gamepad off), and only stops the fork at the end.

For the OMEGA the installed udev rule needs its ids once, in the same format as all other devices:
`sudo bash omega-udev.sh` (adds 3a28 / 3a29 / 3a2a to /etc/udev/rules.d/99-openlinkhub.rules, keeps a .bak-omega copy).

1. Measures the installed service for 30 s (GET only) and notes its devices (`hw-original.json`).
2. Copies `/var/lib/openlinkhub` to `/var/lib/openlinkhub-forktest` and adds the fork's files there (static, web,
   keyboard layouts, languages, the binary as `olh-fork`). The original folder is only read.
3. Stops `openlinkhub.service`, starts the fork as user `openlinkhub` on the copy.
4. `hwtest.py run`: read checks, fans Normal -> Performance -> back (pump untouched), hub rainbow, RAM LED order
   (asks), K100 all red (asks), LCD GIF with clock + CPU overlay (asks), CPU / memory of the fork, image delete guard.
   Watchdog every second: pump < 1000 rpm (3 s), coolant > 45 °C, CPU > 90 °C or fork unreachable (5 s) -> stop.
5. Always stops the fork and starts `openlinkhub.service` again (end, error, Ctrl+C, 20 minute limit).

Output: `hwtest.log`, `hwtest-result.json`, `fork.out`. Build the binary first:
`go build -ldflags "-X OpenLinkHub/src/version.Version=0.9.4-fork-test" -o docs/modern-ui/devtools/hwtest/openlinkhub-fork .`
Dry run of the flow without hardware: `HWBASE=http://127.0.0.1:27014 python3 hwtest.py snapshot x.json` and `... run x.json`.
