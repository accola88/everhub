# EverHub

Control cooling, lighting and peripherals on Linux from one local web dashboard. EverHub supports compatible
Corsair and SCUF hardware and the AVerMedia Live Gamer Ultra 2.1. It runs as a system service and serves the dashboard
at [localhost:27003](http://127.0.0.1:27003).

[Install on Arch Linux](#install-on-arch-linux) · [Supported hardware](#supported-hardware) · [Screenshots](#screenshots) · [Build from source](#build-from-source)

![EverHub overview showing cooling channels, temperatures and power supply readings](docs/screenshots/overview.png)

EverHub builds on [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub) by Nikola Jurković and its contributors.
It brings the upstream drivers and REST API into a new web interface, with additional device integrations and an Arch Linux package.

## What you can control

- **Cooling and lighting.** Set fan and pump profiles, edit temperature curves, group channels and assign RGB effects.
  Preview lighting in the browser. On supported controllers, use Identify mode to find an individual RGB fan.
- **Keyboards and mice.** Edit key assignments and lighting. Adjust mouse DPI stages, polling rate and other settings
  exposed by the device. Models without custom artwork use generic drawings that show the available keys, buttons or zones.
- **Controllers and headsets.** Adjust button mappings, sticks, triggers, vibration, lighting or equalizer bands,
  depending on the model.
- **Monitoring and capture.** See available temperature, speed and power readings. On the GC553G2, check the HDMI
  signal and adjust EDID, HDR conversion, audio and lighting.

## Screenshots

Screenshots use simulated devices on the EverHub development server.

### Cooling and RGB

![Fan curve editor with AIO coolant as the temperature source, editable points and a live reading](docs/screenshots/fan-curve.png)

*Choose the temperature source, adjust the curve and apply it to one fan or all fans.*

| Fan and pump overview | iCUE LINK lighting |
| --- | --- |
| [![LINK hub fan and pump list with RPM, temperatures and profile curves](docs/screenshots/fans.png)](docs/screenshots/fans.png) | [![LINK hub RGB channels and live lighting preview](docs/screenshots/lighting.png)](docs/screenshots/lighting.png) |
| See the selected profile and live readings for each channel. | Preview effects and configure lighting per channel. |

### Peripherals

| CORSAIR K100 RGB | CORSAIR SCIMITAR |
| --- | --- |
| [![K100 keyboard drawing with individually illuminated keys](docs/screenshots/keyboard.png)](docs/screenshots/keyboard.png) | [![Scimitar button assignments on a generic mouse drawing with twelve side buttons](docs/screenshots/mouse-keys.png)](docs/screenshots/mouse-keys.png) |
| Preview and edit per-key lighting. | Select a button on the drawing to edit its assignment. |

| CORSAIR SABRE v3 PRO | SCUF OMEGA |
| --- | --- |
| [![SABRE v3 PRO Studio view with adjustable DPI stages](docs/screenshots/mouse.png)](docs/screenshots/mouse.png) | [![SCUF OMEGA left and right stick controls](docs/screenshots/controller.png)](docs/screenshots/controller.png) |
| Adjust the mouse’s DPI stages in Studio view. | Tune stick response, dead zones and calibration. |

| CORSAIR SABRE v3 PRO · Button assignments | SCUF OMEGA · Button assignments |
| --- | --- |
| [![SABRE v3 PRO top and side views with labelled mouse buttons](docs/screenshots/sabre-v3-pro.png)](docs/screenshots/sabre-v3-pro.png) | [![SCUF OMEGA front and rear views with selectable controller buttons](docs/screenshots/scuf-omega-keys.png)](docs/screenshots/scuf-omega-keys.png) |
| Select a button on the model drawing and choose its action. | Select a controller button to see or change its mapping. |

#### Keyboard Studio

![CORSAIR K100 RGB in Studio mode with a selected key and the keyboard assignment palette](docs/screenshots/keyboard-studio.png)

*Select a physical key in Studio and pick an action from the assignment palette.*

### Capture and other views

| AVerMedia Live Gamer Ultra 2.1 | AIO display |
| --- | --- |
| [![GC553G2 video page with HDMI signal and EDID controls](docs/screenshots/capture.png)](docs/screenshots/capture.png) | [![LINK AIO LCD settings and preview](docs/screenshots/lcd.png)](docs/screenshots/lcd.png) |
| Inspect the HDMI signal and configure the capture card. | Choose what the pump display shows. |

More views: [keyboard assignments](docs/screenshots/keyboard-keys.png), [headset equalizer](docs/screenshots/headset.png),
[power supply readings](docs/screenshots/psu.png), [dashboard settings](docs/screenshots/settings.png).

## Supported hardware

See the [OpenLinkHub compatibility list](docs/supported-devices.md) for the upstream drivers. EverHub also includes these integrations:

| Device | USB id | What EverHub controls |
| --- | --- | --- |
| CORSAIR SABRE v3 PRO (ergo) | `1b1c:2b3f` (cable), `1b1c:2b42` (receiver) | DPI stages, polling rate, buttons stored in the mouse, lighting, battery |
| SCUF OMEGA | `1b1c:3a28` (cable), `1b1c:3a29` / `1b1c:3a2a` (receiver) | button remapping and profiles, sticks and triggers with calibration, lighting, polling rate, battery |
| AVerMedia Live Gamer Ultra 2.1 (GC553G2) | `07ca:2553` (card), `07ca:d553` (lighting) | HDMI input state, EDID, HDR to SDR, audio levels, 4K120/144 mode, lighting |

Device notes: [SABRE v3 PRO](docs/devices/sabrev3pro/README.md), [AVerMedia GC553G2](docs/devices/gc553g2/README.md).
The capture card needs a short interruption of the video capture for some commands; EverHub asks before it does that.

## Install on Arch Linux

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

## Versions

What changed in each version: [CHANGES.md](CHANGES.md). Versions follow semantic versioning and are tagged
`everhub-X.Y.Z`; how a release is made: [docs/RELEASING.md](docs/RELEASING.md).

## Project and credits

I started EverHub after moving my workstations to Linux and wanting one place to control my cooling, lighting and peripherals.
I take no responsibility for this code: **use it at your own risk.** Most of the devices are tested on real hardware.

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

EverHub is an independent project: it is not an official product of Corsair, SCUF or AVerMedia and is not connected to
these companies. All product names and trademarks belong to their respective owners.

The changes made by the EverHub project are marked by the history of this repository (the upstream history is kept; the
fork's work starts with the commit "EverHub 0.1.0" of 2026-11-29).

Fonts: Barlow (`static/ui/fonts`, licence in `static/ui/fonts/LICENSE`) and Teko (`static/fonts/teko.ttf`, licence in
`static/fonts/OFL-Teko.txt`) are licensed under the SIL Open Font License 1.1. The EverHub name, logo and device drawings
are the project's own artwork; they contain no manufacturer logos.
