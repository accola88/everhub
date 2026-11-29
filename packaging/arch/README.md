# EverHub package for Arch Linux

`PKGBUILD` builds the package `everhub` from the checkout it lives in (this repository), not from a remote. It is meant
for local use: build it, install it with `pacman -U`.

## Build

    cd packaging/arch
    makepkg

Needs `base-devel`, `git`, `pkgconf`, `libpipewire`, `systemd-libs` and Go 1.26 or newer. The Go modules are fetched on the first
build (afterwards they come from the module cache). `makepkg` copies the working tree (tracked and new files, without what
git ignores and without `artifacts/`), builds `everhub` from the copy and runs three checks (the template set of the package,
the migration test and the test of the install script). Committed or not, what is in the working tree is what gets packaged.

- another checkout: `EVERHUB_REPO=/path/to/checkout makepkg`
- Go is not installed through pacman (for example a toolchain in your home directory): put it on `PATH` and run
  `makepkg -d` (`-d` only skips pacman's dependency check; nothing is installed)
- version: the newest tag `everhub-<version>` (`everhub-0.1.0` on that commit gives `0.1.0`, three commits later
  `0.1.0.r3.g<commit>`); without such a tag the newest upstream tag is used (`0.9.5.r19.g544c6842`). The version, the upstream
  release EverHub is based on and the commit are built into the program ("About EverHub" in the settings).

The result is `everhub-<version>-1-x86_64.pkg.tar.zst` in this directory. `makepkg` writes `src/`, `pkg/` and the package here;
all of it is ignored by git.

## Install

    sudo pacman -U everhub-*.pkg.tar.zst
    sudo systemctl enable --now everhub-autostart

EverHub and OpenLinkHub drive the same devices and listen on the same port (27003), so only one of them can be installed.
The package declares `conflicts` with `openlinkhub`, `openlinkhub-bin` and `openlinkhub-git`; if one of them is installed,
pacman asks whether to remove it (answer `y`; the default is no). **You do not have to stop anything yourself:** the removal
of `openlinkhub-bin` stops and disables `openlinkhub.service` (its own uninstall script does that) before EverHub is
installed. Afterwards the devices stay in their hardware mode until you start EverHub, which the second command does (a
package does not enable a service by itself). Open <http://127.0.0.1:27003>.

### Start with the system

`everhub.service` has no `[Install]` section and is not enabled itself. What is enabled is the small unit
`everhub-autostart.service`: at boot it starts `everhub.service`, unless the file `/var/lib/everhub/autostart-off` exists
(`ConditionPathExists=!/var/lib/everhub/autostart-off`). The reason: EverHub runs as the user `everhub` and has no right to
enable or disable systemd units (no polkit rule, no sudo), but it can create and remove a file in its own data directory.
That file is what the switch **Start with the system** in the settings (Backup, System start) does; the page also shows a
warning when `everhub-autostart.service` is not enabled, because the switch has no effect then
(`sudo systemctl enable everhub-autostart` fixes it).

With the switch off EverHub does not start at boot: fans and pumps run on their hardware curve and the lighting in device
mode, until you start it with `sudo systemctl start everhub`. A running EverHub is not stopped by the switch.

An **upgrade** from a version that had `everhub.service` enabled does the move once: the old enablement (the link
`/etc/systemd/system/multi-user.target.wants/everhub.service`) is removed and `everhub-autostart.service` is enabled, not
started; the running service keeps running. A service that was never enabled stays as it is. The package scripts are tested
by `test-install.sh`.

An OpenLinkHub that was not installed through pacman (tarball in `/opt/OpenLinkHub`, `install.sh`, a user service) is not
removed by pacman: stop and disable it first, for example `sudo systemctl disable --now OpenLinkHub`, and remove its
`/etc/udev/rules.d/99-openlinkhub.rules` (it would set the device owner back to `openlinkhub`, because it sorts after
`99-everhub.rules`).

### Your data

EverHub keeps its data in `/var/lib/everhub` (the working directory of the service, like `/var/lib/openlinkhub` for the
OpenLinkHub package): `config.json`, `dashboard.json`, `database/` (profiles, RGB profiles, fan curves, macros, key assignments,
LCD layouts and images ...), `static/` and `web/` (come with the package).

**First installation:** when `/var/lib/openlinkhub` exists, has a `config.json` and `/var/lib/everhub` has none yet, the
package copies the user data once (`/usr/lib/everhub/migrate-from-openlinkhub`) and prints what it copied:

- copied: `config.json` and the other `*.json` files next to it, `certificates/`, `database/apps`, `key-assignments`, `led`, `macros`,
  `profiles`, `rgb`, `temperatures` completely, and every other file in `database/` that the package does not ship itself
  (`scheduler.json`, `audio.json`, LCD layouts and uploaded images ...);
- not copied: `static/`, `web/` and the database files that come with the package (they stay in the version of the package), logs;
- `/var/lib/openlinkhub` is only read and stays as it is, so you can go back (see below).

The copy is owned by `everhub:everhub`. It runs only when EverHub has no `config.json` yet; to run it by hand:
`sudo /usr/lib/everhub/migrate-from-openlinkhub [source [target]]`.

**Upgrades never overwrite your data.** What the program writes itself is not part of the package, so an upgrade, a
reinstall and a removal do not touch it. The few shipped definition files you could have edited (`database/rgb.json`,
`motherboard`, `nexus`, `xeneon`, `external/*.json`) are in the `backup` list: pacman keeps an edited file and puts the new
one next to it as `.pacnew`. After an upgrade restart the service: `sudo systemctl restart everhub`.

**Removing EverHub** (`sudo pacman -R everhub`) stops the service, disables `everhub-autostart` and removes the files of the package. Your
data in `/var/lib/everhub` and the user `everhub` stay; delete them yourself for a clean slate
(`sudo rm -r /var/lib/everhub`).

## Switch back to OpenLinkHub

    sudo pacman -S openlinkhub-bin          # from the AUR with your AUR helper, or:
    sudo pacman -U /var/cache/pacman/pkg/openlinkhub-bin-*.pkg.tar.zst   # if it is still in the cache
    sudo systemctl enable --now openlinkhub

Pacman asks to remove `everhub` (conflict, answer `y`); that stops EverHub's service. The data in `/var/lib/openlinkhub` was never
changed by EverHub, so OpenLinkHub continues with the state of the day you switched. What you changed in EverHub since then is
not carried back (the copy only goes one way); `/var/lib/everhub` stays and can be used again later.

## What the package contains

| Path | |
| --- | --- |
| `/usr/bin/everhub` | the program (built with the version, the upstream release and the commit) |
| `/usr/lib/systemd/system/everhub.service` | the service: user `everhub`, working directory `/var/lib/everhub`; like upstream's unit it re-applies the udev rules to the plugged-in devices before it starts (Corsair `1b1c`, AVerMedia `07ca`); no further sandboxing |
| `/usr/lib/systemd/system/everhub-autostart.service` | the unit that is enabled: starts `everhub.service` at boot unless `/var/lib/everhub/autostart-off` exists (the switch "Start with the system" in the settings) |
| `/usr/lib/sysusers.d/everhub.conf`, `/usr/lib/tmpfiles.d/everhub.conf` | the system user (member of the group `i2c` for the memory modules and of the group `video` for the video node of the capture card) and the owner of `/var/lib/everhub` |
| `/usr/lib/udev/rules.d/99-everhub.rules` | made at build time from `99-openlinkhub.rules` of the repository by replacing the owner `openlinkhub` with `everhub` |
| `/usr/lib/everhub/migrate-from-openlinkhub` | the one-time copy of the OpenLinkHub data |
| `/var/lib/everhub/{static,web,database}` | files the program reads at run time; `web/` has only the sign-in page, the XENEON EDGE kiosk page with its widgets and the error page (every other page of the old interface leads to the modern UI) |
| `/usr/share/licenses/everhub/LICENSE`, `/usr/share/doc/everhub/` | GPL-3.0 text, README, upstream's README, docs/FORK.md |

## Tests

    bash test-migrate.sh        # the migration against fake directory trees; no root, no real path
    bash test-install.sh        # the upgrade and removal steps of everhub.install against a fake systemctl; no root

`makepkg` runs both in `check()` as well. `namcap PKGBUILD everhub-*.pkg.tar.zst` is worth a look if `namcap` is installed.
