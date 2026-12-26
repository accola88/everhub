# EverHub

Control cooling, lighting and peripherals on Linux from one local web dashboard. EverHub works with compatible
Corsair and SCUF hardware and the AVerMedia Live Gamer Ultra 2.1. It runs as a system service and serves the dashboard
at [localhost:27003](http://127.0.0.1:27003).

EverHub is based on [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub) by Nikola Jurković and its
contributors. It is an independent fan project. It is not made, endorsed or supported by Corsair, SCUF or AVerMedia,
and it does not work with these companies ([details](#independent-fan-project)).

[What EverHub adds](#what-everhub-adds-to-openlinkhub) · [Install on Arch Linux](#install-on-arch-linux) · [Other distributions](#install-on-other-distributions) · [Supported hardware](#supported-hardware) · [Screenshots](#screenshots) · [Build from source](#build-from-source) · [Based on OpenLinkHub](#based-on-openlinkhub)

![EverHub overview with cooling channels, temperatures and power supply readings](docs/screenshots/overview.png)

## What EverHub adds to OpenLinkHub

OpenLinkHub provides the device drivers and the REST API. EverHub keeps them, follows every OpenLinkHub release and
adds the following. It is installed by an Arch Linux package (a system service) or, on other distributions, by a
download with an install script (a user service); both take over the settings of an installed OpenLinkHub.

### Drivers

- **Three more devices.** Own drivers for the CORSAIR SABRE v3 PRO (ergo), the SCUF OMEGA (cable and wireless
  receiver) and the AVerMedia Live Gamer Ultra 2.1 ([Supported hardware](#supported-hardware)).
- **SCUF OMEGA as a PS5 controller.** With the Arch Linux package, games see the OMEGA as a DualSense with a working
  touchpad, and rumble goes back to the controller. Games that only know Xbox controllers get one through Steam Input or
  GE-Proton 11-8 or newer. With the download for other distributions the OMEGA stays an Xbox controller.
- **AIO coolant protection** on the iCUE LINK hub. Above 57 °C coolant every fan and pump runs at 100 % until every AIO
  is below 52 °C again. It replaces OpenLinkHub's protection, which a second, cool AIO could clear.
- **Fan identification.** Press and hold a fan or an RGB port and its LEDs blink (iCUE LINK hub, iCUE COMMANDER CORE /
  CORE XT / DUO, COMMANDER PRO, LIGHTING NODE CORE / PRO, ELITE and PLATINUM coolers).
- **Battery levels** of the SABRE v3 PRO and the SCUF OMEGA in the battery list that the tray and the battery widgets of
  the XENEON EDGE and iCUE NEXUS read.
- **Less load on the system.** Measured with the interface closed: EverHub 0.2.0 2.0 % CPU and 89 MB, OpenLinkHub
  0.9.6 2.2 % and 97 MB on the same machine.

### Display

- **A new web interface.** It replaces the pages of OpenLinkHub and is available in 17 languages.
- **A drawing of every device.** Keyboards with the keys of their layout (ISO and US), mice in top and side view,
  controllers, headsets, pump heads and LCD modules, the iCUE NEXUS and the XENEON EDGE, mouse pads, the ST100 and LT100,
  memory modules and the capture card. A device without its own drawing gets a neutral one, built from the keys,
  buttons or light zones it has.
- **Choose on the drawing.** Keys, buttons, LEDs and light zones are picked where they sit on the device.
- **Live preview.** Lighting effects play on the drawing before they are saved; the sticks, triggers and buttons of a
  controller move with the real controller.
- **Compact and Studio.** Keyboard, mouse, controller, headset and lighting pages come as a compact list or as a studio
  view with the drawing, effect tiles and assignment categories.
- **Readable values.** Temperature colours follow the limits of each sensor (a CPU at 60 °C is not red), battery
  levels are shown as a traffic light.

### Settings

What EverHub sets that the interface of OpenLinkHub does not offer:

- **SCUF OMEGA.** Every remappable button as a controller button, an audio function on the PC, a keyboard key with up to
  three modifiers or a macro; the controller stores all of them in its profiles, so they work without EverHub.
  Stick and trigger curves, dead zones and calibration, lighting, polling rate of the controller and the receiver,
  SOCD, touchpad, sleep and the pairing of a new receiver.
- **CORSAIR SABRE v3 PRO.** DPI stages with their colours, polling rate, lift height, angle snapping, surface preset,
  motion sync, ripple control, sleep, LED brightness and the buttons stored in the mouse.
- **AVerMedia Live Gamer Ultra 2.1.** Capture format and frame rate, image controls, EDID, HDR to SDR, audio levels,
  the 4K120/144 mode and 14 lighting effects.
- **Start with the system.** A switch in the settings turns the start at boot on and off without root rights.
- **Battery in the taskbar.** Wireless mice, headsets and controllers appear with their battery level in the battery
  indicator of the desktop (KDE Plasma, GNOME), see [below](#battery-in-the-taskbar).
- **Fans and temperatures in the system monitor.** A switch for OpenLinkHub's `uhwmon` integration, with a note when the
  kernel module is missing, see [below](#fans-and-temperatures-in-the-system-monitor).

## What you can control

- **Cooling.** Set fan and pump profiles and edit temperature curves. Each curve can follow the CPU, the GPU, an AIO's
  coolant or another sensor, and you can apply it to one fan or to all of them. Identify mode finds a single RGB fan.
  An AIO protection runs every fan and pump at full speed while the coolant is too warm.
- **Lighting.** Assign RGB effects per channel, zone or key and preview them on the drawing. This covers fans, pump
  heads, memory modules, the ST100 stand, the LT100 towers, mouse pads, keyboards, mice and headsets.
- **Keyboards.** Every supported keyboard is drawn with the keys of its active layout (ISO and US). You can colour
  single keys, rows or the whole board, assign actions to keys and set the actuation point on keyboards that have one.
- **Mice.** Edit button assignments on the drawing of the mouse. Set DPI stages, the polling rate and the light zones.
- **Controllers and headsets.** Remap buttons (on the SCUF OMEGA also to keyboard keys and macros) and adjust sticks,
  triggers, vibration, lighting or equaliser bands, depending on the model.
- **Displays and capture.** Choose what the pump LCD or the iCUE NEXUS shows. On the capture card, check the HDMI
  signal and adjust the video format, image controls, EDID, HDR conversion, audio and lighting.

## Screenshots

The screenshots show simulated devices on the EverHub development server.

### Cooling and lighting

![Fan curve editor with AIO coolant as the temperature source, editable points and a live reading](docs/screenshots/fan-curve.png)

*Choose the temperature source, shape the curve and apply it to one fan or all fans.*

| Fans and pumps | iCUE LINK lighting |
| --- | --- |
| [![LINK hub fan and pump list with speeds, temperatures and curves](docs/screenshots/fans.png)](docs/screenshots/fans.png) | [![LINK hub lighting with every fan previewed in its effect](docs/screenshots/lighting.png)](docs/screenshots/lighting.png) |
| Live readings and the curve of every channel. | Preview effects on the fans and set them per channel. |

| Pump display | LT100 towers |
| --- | --- |
| [![iCUE LINK AIO pump head with its LCD and the display modes](docs/screenshots/lcd.png)](docs/screenshots/lcd.png) | [![Two LT100 towers with their LED bars and bases](docs/screenshots/lt100.png)](docs/screenshots/lt100.png) |
| Choose what the pump LCD shows. | Pick a tower and its effect; the LED bars preview it. |

### Keyboards

![CORSAIR K100 RGB drawing with per-key lighting, the light bar and the effect controls](docs/screenshots/keyboard.png)

*Each key and each LED of the light bar can be picked on the drawing.*

| Key assignments | Keyboard Studio |
| --- | --- |
| [![K100 key assignment page with the changed keys listed under the drawing](docs/screenshots/keyboard-keys.png)](docs/screenshots/keyboard-keys.png) | [![K100 in Studio view with a selected key and the assignment palette](docs/screenshots/keyboard-studio.png)](docs/screenshots/keyboard-studio.png) |
| Changed keys are listed under the keyboard. | Pick a key and choose its action from the palette. |

### Mice

| CORSAIR SCIMITAR ELITE | CORSAIR DARKSTAR |
| --- | --- |
| [![SCIMITAR ELITE top and side views with the twelve side buttons named](docs/screenshots/mouse-keys.png)](docs/screenshots/mouse-keys.png) | [![DARKSTAR drawing with its light zones and the effect controls](docs/screenshots/mouse-lighting.png)](docs/screenshots/mouse-lighting.png) |
| Select a button on the drawing to change what it does. | Light zones are picked on the drawing. |

| CORSAIR SABRE v3 PRO · DPI | CORSAIR SABRE v3 PRO · Buttons |
| --- | --- |
| [![SABRE v3 PRO DPI stages on a scale in Studio view](docs/screenshots/mouse.png)](docs/screenshots/mouse.png) | [![SABRE v3 PRO top and side views with labelled buttons](docs/screenshots/sabre-v3-pro.png)](docs/screenshots/sabre-v3-pro.png) |
| Drag the DPI stages on the scale. | Assign the buttons the mouse stores itself. |

### Controllers and headsets

| SCUF OMEGA · Sticks | SCUF OMEGA · Buttons |
| --- | --- |
| [![SCUF OMEGA left and right stick settings with live positions](docs/screenshots/controller.png)](docs/screenshots/controller.png) | [![SCUF OMEGA front and rear views with G1 selected and the keyboard keys to assign](docs/screenshots/scuf-omega-keys.png)](docs/screenshots/scuf-omega-keys.png) |
| Tune stick response, dead zones and calibration. | Give a button a controller button, an audio function or a keyboard key with modifiers. |

| SCUF OMEGA · Macros | SCUF OMEGA · Device |
| --- | --- |
| [![SCUF OMEGA macro editor with recorded key presses, pauses and a controller button](docs/screenshots/scuf-omega-macro.png)](docs/screenshots/scuf-omega-macro.png) | [![SCUF OMEGA device page with connection, polling rates, SOCD, sleep, audio and receiver pairing](docs/screenshots/scuf-omega-device.png)](docs/screenshots/scuf-omega-device.png) |
| Record a macro from the keyboard or build it from keys, controller buttons and pauses. The controller stores it. | Connection, polling rates, SOCD, touchpad, sleep, audio and receiver pairing in one place. |

| SCUF Envision Pro | HS80 RGB WIRELESS |
| --- | --- |
| [![SCUF Envision Pro front and rear views with A chosen and the controller buttons it can take](docs/screenshots/envision.png)](docs/screenshots/envision.png) | [![HS80 RGB WIRELESS drawing with its light zones](docs/screenshots/headset-lighting.png)](docs/screenshots/headset-lighting.png) |
| Buttons, paddles and G keys on the drawing. | The lights of the headset on its drawing. |

### Capture, memory and more

| AVerMedia Live Gamer Ultra 2.1 · Video | AVerMedia Live Gamer Ultra 2.1 · RGB |
| --- | --- |
| [![Capture card video page with the capture format and image controls](docs/screenshots/capture.png)](docs/screenshots/capture.png) | [![Capture card drawing with the lighting effects](docs/screenshots/capture-rgb.png)](docs/screenshots/capture-rgb.png) |
| Image controls change the picture without interrupting the video. | Effects previewed on the card. |

| Memory | Headset equaliser |
| --- | --- |
| [![DOMINATOR PLATINUM RGB modules with their LEDs](docs/screenshots/memory.png)](docs/screenshots/memory.png) | [![VIRTUOSO XT equaliser bands](docs/screenshots/headset.png)](docs/screenshots/headset.png) |
| Effects for the modules, previewed on their LEDs. | Adjust the equaliser of the headset. |

More views: [power supply readings](docs/screenshots/psu.png), [dashboard settings](docs/screenshots/settings.png).

## Supported hardware

EverHub supports the devices of OpenLinkHub: see the [OpenLinkHub compatibility list](docs/supported-devices.md).
EverHub adds drivers for these devices:

| Device | USB id | What EverHub controls |
| --- | --- | --- |
| CORSAIR SABRE v3 PRO (ergo) | `1b1c:2b3f` (cable), `1b1c:2b42` (receiver) | DPI stages and their colours, polling rate, lift height, angle snapping, surface preset, motion sync, ripple control, sleep, LED brightness, buttons stored in the mouse, battery |
| CORSAIR SABRE v3 PRO PureVector (symmetrical) | `1b1c:2b43` (cable), `1b1c:2b42` (receiver) | the same driver as the ergo model (same properties and button files); settings the mouse does not report are hidden. Not tested on this model: reports are welcome |
| SCUF OMEGA | `1b1c:3a28` (cable), `1b1c:3a29` / `1b1c:3a2a` (receiver) | button remapping (controller buttons, audio, keyboard keys, macros) and profiles, sticks and triggers with calibration, lighting, polling rates, SOCD, touchpad, sleep, receiver pairing, battery |
| AVerMedia Live Gamer Ultra 2.1 (GC553G2) | `07ca:2553` (card), `07ca:d553` (lighting) | HDMI input, capture format, image controls, EDID, HDR to SDR, audio levels, 4K120/144 mode, lighting effects |

Device notes: [SABRE v3 PRO](docs/devices/sabrev3pro/README.md), [AVerMedia GC553G2](docs/devices/gc553g2/README.md).
Some commands of the capture card briefly interrupt the video capture; EverHub asks before it sends them.

Most devices are tested on real hardware. Device drawings show the model where one exists; a device without its own
drawing is shown on a neutral drawing built from the keys, buttons or zones it has.

## Install on Arch Linux

The package builds EverHub from this checkout. It replaces an installed `openlinkhub-bin`, `openlinkhub` or
`openlinkhub-git`, because both drive the same devices and cannot run side by side.

    cd packaging/arch
    makepkg
    sudo pacman -U everhub-*.pkg.tar.zst
    sudo systemctl enable --now everhub-autostart

`everhub-autostart` starts EverHub now and with every boot. You can turn the start at boot off and on again without
root rights with the switch "Start with the system" in the settings (Backup, System start). When it is off, start
EverHub yourself with `sudo systemctl start everhub`. An upgrade from a version that had `everhub.service` enabled
moves that setting to `everhub-autostart` by itself.

On the first install the package copies your settings and profiles from `/var/lib/openlinkhub` to `/var/lib/everhub`
and leaves `/var/lib/openlinkhub` untouched, so you can go back at any time. Details (what is copied, how to switch back,
upgrades): [packaging/arch/README.md](packaging/arch/README.md).

Afterwards open <http://127.0.0.1:27003>. The settings are in `/var/lib/everhub/config.json`.

## Install on other distributions

For Ubuntu 22.04 or newer, Linux Mint 21 or newer, Debian 12, Fedora, Bazzite, SteamOS and other distributions with
systemd on a 64-bit PC (x86_64), every release has a ready-built download. It installs EverHub as a systemd user service
in your home folder, which also works on the read-only systems SteamOS and Bazzite. Run it as your normal user:

    curl -fsSL https://raw.githubusercontent.com/accola88/everhub/main/packaging/linux/get-everhub.sh | bash

The command downloads the newest release, checks it against the release's `SHA256SUMS` and starts its `install.sh`. You
can also do that yourself: download `everhub-<version>-linux-x86_64.tar.gz` from the
[releases](https://github.com/accola88/everhub/releases), unpack it and run `./install.sh` in the folder `everhub`.

The script asks for your password once (sudo or run0) for the udev rules that give EverHub access to the devices, the
group `everhub` and the start at boot (lingering; `--no-linger` starts EverHub at login instead). If OpenLinkHub runs, it
offers to stop and disable it and copies its settings to EverHub once. After the first installation restart the
computer once (the new group takes effect then) and open <http://127.0.0.1:27003>.

- update: run the `install.sh` of a newer download, or the command above again; settings, profiles and curves stay
- remove: `~/.local/share/everhub/uninstall.sh` (asks whether your settings stay)
- logs: `journalctl --user -u everhub`; the settings are in `~/.local/share/everhub/config.json`

Details: [packaging/linux/README.md](packaging/linux/README.md). The scripts `install.sh`, `install-user-space.sh` and
`remote-install.sh` in the root of this repository are OpenLinkHub's, kept unchanged: they install OpenLinkHub, not
EverHub.

## Opening EverHub under another name

EverHub refuses requests that other web pages make through your browser, and it answers only to IP addresses,
`localhost` and the name of the computer (also with `.local`). If you open it under another name, for example through a
reverse proxy or a name in your local network, add that name to the environment variable `EVERHUB_ALLOWED_HOSTS` of the
service (several names separated by commas): `sudo systemctl edit everhub` (Arch package) or
`systemctl --user edit everhub` (download), then

    [Service]
    Environment=EVERHUB_ALLOWED_HOSTS=hub.example.lan

and restart the service. Scripts and other programs that are not browsers are not affected.

## Battery in the taskbar

EverHub reports the battery of wireless mice, headsets and controllers (SABRE, SCUF OMEGA and the other wireless devices
it drives) to the desktop, so they appear in its battery indicator next to a laptop battery, and the desktop warns
when one runs low. It is on by default; the switch is in the settings under General → Desktop. EverHub uses the
battery integration of OpenLinkHub for this: one virtual device per battery, made through the kernel module `uhid`.
The Arch package and the download installation (also on an update) give EverHub access to it (`/dev/uhid`) and load
the module now and at every start. These virtual devices carry only the battery: the desktop does not use them as an
extra mouse, keyboard or controller, and Steam and games do not list them (`72-everhub-battery.rules`).

KDE Plasma draws these batteries with the icons of your icon theme. Optional icons in the Breeze style (a mouse, a
controller, a headset and a keyboard from the drawings of EverHub) can be added for your user:
[extras/kde-battery-icons](extras/kde-battery-icons/README.md).

## Fans and temperatures in the system monitor

EverHub can hand the temperatures and the fan and pump speeds of its devices to the hardware monitoring of the kernel
(hwmon), so `sensors` (lm-sensors) and the KDE System Monitor list them next to the sensors of the mainboard. It uses
OpenLinkHub's `uhwmon` integration, which needs the kernel module [uhwmon](https://github.com/jurkovic-nikola/uhwmon)
by the author of OpenLinkHub. The module is not part of EverHub; it is off until you install it and switch it on:

1. Install the module with DKMS as its README describes (it needs the headers of your kernel; with Secure Boot the
   module has to be signed). Load it now and at every start:

       sudo modprobe uhwmon
       echo uhwmon | sudo tee /etc/modules-load.d/uhwmon.conf

2. Access to `/dev/uhwmon`: the Arch package gives it to EverHub's service by itself (`99-everhub.rules`, owner
   `everhub`). The download installation runs EverHub as your user: add yourself to the group `uhwmon` as the module's
   README describes (`sudo usermod -aG uhwmon "$USER"`, then log out and in again). Then apply the rules to the new
   device once (or restart the computer):

       sudo udevadm trigger --subsystem-match=misc --sysname-match=uhwmon

3. Switch it on in the settings under General → Desktop → "Fans and temperatures in the system monitor". The setting
   says so when the module is not loaded or EverHub may not open it. The sensors appear within a few seconds:

       sensors | awk '/^openlinkhub_/{show=1} show; /^$/{show=0}'

## Build from source

Requirements: Go 1.26 or newer, a C compiler, `pkg-config`, and the development files of `libpipewire-0.3` and
`libudev` (`libpipewire` and `systemd-libs` on Arch).

    CGO_CFLAGS_ALLOW='-fno-strict-overflow' go build -ldflags "-X OpenLinkHub/src/version.Version=1.2.3 -X OpenLinkHub/src/version.UpstreamVersion=0.9.8" -o everhub .

The Go module is still called `OpenLinkHub`, so the paths in the `-X` flags keep that name. Without the flags the
version shows as a development build. The program reads `static/`, `web/` and `database/` from its working directory
and writes `config.json` and its data there. The udev rules are in `99-openlinkhub.rules`; the packages install them as
`99-everhub.rules` (the Arch package with the owner `everhub`, the download for other distributions with the group
`everhub`).

## Versions

What changed in each version: [CHANGES.md](CHANGES.md). Versions follow semantic versioning and are tagged
`everhub-X.Y.Z`. How a release is made: [docs/RELEASING.md](docs/RELEASING.md).

## Based on OpenLinkHub

EverHub is a modified version of [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub), copyright Nikola
Jurković and its contributors. The device drivers, the REST API and the upstream device support come from OpenLinkHub;
without that work EverHub would not exist. The current version is based on OpenLinkHub 0.9.8, and the version each
EverHub release is based on is named in [CHANGES.md](CHANGES.md) and under "About EverHub" in the settings.

EverHub follows OpenLinkHub: every upstream release is merged into this repository, and EverHub's own work lives in its
own files so that a merge stays small. How that works, and which upstream files EverHub changes and why:
[docs/FORK.md](docs/FORK.md). The unchanged README of OpenLinkHub, with its installation notes and feature list, is kept
in [docs/upstream-README.md](docs/upstream-README.md) (links inside it refer to the root of the repository).

Problems with EverHub belong in this repository, not in OpenLinkHub's.

## Independent fan project

I started EverHub after moving my workstations to Linux and wanting one place to control my cooling, lighting and
peripherals. EverHub is a fan project, made in free time:

- It is not an official product of Corsair, SCUF or AVerMedia. These companies do not make, endorse or support it, and
  EverHub does not work with them.
- The devices, their names, logos and designs belong to their manufacturers. EverHub claims no rights to them. Corsair,
  iCUE, SCUF, AVerMedia and all product names are trademarks of their respective owners; they are used here only to say
  which hardware EverHub works with.
- The device drawings are the project's own artwork and contain no manufacturer logos.
- **Use EverHub at your own risk.** It talks to your hardware directly and comes without any warranty.

## Licence

EverHub is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as
published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version. It is
distributed in the hope that it will be useful, but without any warranty; without even the implied warranty of
merchantability or fitness for a particular purpose. See [LICENSE](LICENSE) for the licence text.

The changes made by the EverHub project are marked by the history of this repository (the upstream history is kept; the
fork's work starts with the commit "EverHub 0.1.0" of 2026-11-29).

Fonts: Barlow (`static/ui/fonts`, licence in `static/ui/fonts/LICENSE`) and Teko (`static/fonts/teko.ttf`, licence in
`static/fonts/OFL-Teko.txt`) are licensed under the SIL Open Font License 1.1.
