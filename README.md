# EverHub

EverHub is a Linux program that controls Corsair and SCUF hardware (cooling, lighting, keyboards, mice, headsets,
controllers, memory, power supplies) and the AVerMedia Live Gamer Ultra 2.1 capture card from a web interface on your own
machine. It runs as a system service and answers on `http://127.0.0.1:27003`.

EverHub is based on [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub) by Nikola Jurković and keeps its
drivers and its REST API. What EverHub changes:

- a new web interface (the only one; the old interface is not served any more), with one page per device group,
  device drawings, a live lighting preview and a language choice;
- more devices: the **SABRE v3 PRO ergo** (cable and wireless receiver), the **SCUF OMEGA** (cable and wireless receiver)
  and the **AVerMedia Live Gamer Ultra 2.1 (GC553G2)**;
- a package for Arch Linux that takes over the data of an installed OpenLinkHub.

> EverHub is not an official product of Corsair, SCUF or AVerMedia and is not connected to these companies. All product
> names and trademarks belong to their respective owners. Use it at your own risk.

![Overview](docs/screenshots/overview.png)

## Why EverHub

EverHub started out of necessity: after moving my workstations completely to Linux, I needed a way to control fans,
pumps, lighting and peripherals there. I take no responsibility for this code at all — use it at your own risk.
Most of the devices are tested on real hardware.

Take care and have fun!

## Screenshots

All pictures show placeholder devices of the development server, not a real machine.

| | |
| --- | --- |
| ![Fans and pump of an iCUE LINK hub with a fan curve](docs/screenshots/fans.png) <br> Fans and pump with curves | ![Lighting of an iCUE LINK hub](docs/screenshots/lighting.png) <br> Lighting with live preview |
| ![LCD of an AIO pump head](docs/screenshots/lcd.png) <br> LCD of a pump head | ![K100 keyboard lighting](docs/screenshots/keyboard.png) <br> Keyboard lighting, key by key |
| ![K100 key assignment](docs/screenshots/keyboard-keys.png) <br> Key assignment | ![SABRE v3 PRO DPI stages](docs/screenshots/mouse.png) <br> Mouse DPI stages |
| ![SCUF OMEGA sticks and triggers](docs/screenshots/controller.png) <br> Controller sticks and triggers | ![Headset equalizer](docs/screenshots/headset.png) <br> Headset equalizer |
| ![HX1000i power supply](docs/screenshots/psu.png) <br> Power supply rails | ![AVerMedia Live Gamer Ultra 2.1](docs/screenshots/capture.png) <br> Capture card settings |
| ![Settings](docs/screenshots/settings.png) <br> Settings | |

## Supported devices

Every device OpenLinkHub supports, see [docs/supported-devices.md](docs/supported-devices.md) (the list is upstream's
and is kept as it is), plus:

| Device | USB id | What EverHub controls |
| --- | --- | --- |
| CORSAIR SABRE v3 PRO (ergo) | `1b1c:2b3f` (cable), `1b1c:2b42` (receiver) | DPI stages, polling rate, buttons stored in the mouse, lighting, battery |
| SCUF OMEGA | `1b1c:3a28` (cable), `1b1c:3a29` / `1b1c:3a2a` (receiver) | button remapping and profiles, sticks and triggers with calibration, lighting, polling rate, battery |
| AVerMedia Live Gamer Ultra 2.1 (GC553G2) | `07ca:2553` (card), `07ca:d553` (lighting) | HDMI input state, EDID, HDR to SDR, audio levels, 4K120/144 mode, lighting |

Device notes: [SABRE v3 PRO](docs/devices/sabrev3pro/README.md), [AVerMedia GC553G2](docs/devices/gc553g2/README.md).
The capture card needs a short interruption of the video capture for some commands; EverHub asks before it does that.

## Install (Arch Linux, local package)

The package builds EverHub from this checkout. It replaces an installed `openlinkhub-bin`, `openlinkhub` or
`openlinkhub-git`, because both drive the same devices and cannot run side by side.

    cd packaging/arch
    makepkg
    sudo pacman -U everhub-*.pkg.tar.zst
    sudo systemctl enable --now everhub-autostart

`everhub-autostart` starts EverHub now and with every boot. The switch "Start with the system" in the settings
(Backup, System start) turns the start at boot off and on again without root rights; with it off, start EverHub yourself
with `sudo systemctl start everhub`. An upgrade from a version that had `everhub.service` enabled moves that enablement
to `everhub-autostart` by itself.

On the first install the package copies your settings and profiles from `/var/lib/openlinkhub` to `/var/lib/everhub`
and leaves `/var/lib/openlinkhub` untouched, so you can go back at any time. Details (what is copied, how to switch back,
upgrades): [packaging/arch/README.md](packaging/arch/README.md).

Afterwards open <http://127.0.0.1:27003>. The settings are in `/var/lib/everhub/config.json`.

## Build from source

Requirements: Go 1.26 or newer, a C compiler, `pkg-config`, the development files of `libpipewire-0.3` and `libudev`
(`libpipewire` and `systemd-libs` on Arch).

    CGO_CFLAGS_ALLOW='-fno-strict-overflow' go build -ldflags "-X OpenLinkHub/src/version.Version=1.2.3 -X OpenLinkHub/src/version.UpstreamVersion=0.9.6" -o everhub .

The Go module is still called `OpenLinkHub`, so the paths in the `-X` flags keep that name. Without the flags the version
shows as a development build. The program reads `static/`, `web/` and `database/` from its working directory and writes
`config.json` and its data there; the udev rules are in `99-openlinkhub.rules` (the package installs them as
`99-everhub.rules` with the owner `everhub`).

## Based on OpenLinkHub

EverHub is a modified version of [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub), copyright Nikola Jurković
and its contributors. The unchanged README of OpenLinkHub, with its installation notes and feature list, is kept in
[docs/upstream-README.md](docs/upstream-README.md) (links inside it refer to the root of the repository).

EverHub follows OpenLinkHub: every upstream release is merged into this repository, and the fork's own work lives in its
own files so that a merge stays small. How that works, which upstream files EverHub changes and why:
[docs/FORK.md](docs/FORK.md).

## Licence

EverHub is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as
published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version. It is
distributed in the hope that it will be useful, but without any warranty; without even the implied warranty of
merchantability or fitness for a particular purpose. See [LICENSE](LICENSE) for the licence text.

The changes made by the EverHub project are marked by the history of this repository.

Fonts: Barlow (`static/ui/fonts`, licence in `static/ui/fonts/LICENSE`) and Teko (`static/fonts/teko.ttf`, licence in
`static/fonts/OFL-Teko.txt`) are licensed under the SIL Open Font License 1.1. The EverHub name, logo and device drawings
are the project's own artwork; they contain no manufacturer logos.
