# Battery icons for KDE Plasma (optional)

EverHub shows the battery of wireless mice, headsets, controllers and keyboards in the battery list of the desktop
([Battery in the taskbar](../../README.md#battery-in-the-taskbar)). KDE Plasma draws them with the icons of your icon
theme. These icons are an optional alternative in the style of Breeze: a mouse (from the drawing of the SABRE v3 PRO), a
controller (SCUF OMEGA), a headset and a keyboard without cable, each with the battery bolt.

| Mouse | Controller | Headset | Keyboard |
|---|---|---|---|
| ![](icons/24/input-mouse-battery.svg) | ![](icons/24/input-gaming-battery.svg) | ![](icons/24/audio-headset-battery.svg) | ![](icons/24/input-keyboard-battery.svg) |

KDE picks the icon by the kind of device, not by the model: with these icons installed, every mouse with a battery shows
the mouse icon (also one EverHub does not drive), every controller the controller icon, and so on.

## Install

Run it as your normal user (no root), from a copy of this folder:

    ./kde-battery-icons install

- **An icon theme in your home folder** (`~/.local/share/icons/...`): the icons are added to it in a folder of their own,
  `everhub-battery/`, and its `index.theme` gets that folder.
- **A theme of the system** (Breeze, Breeze Dark ...): it is not changed. A small theme `<theme>-everhub` is made in
  `~/.local/share/icons`; it takes every other icon from your theme and is switched on.

Plasma shows the new icons after a restart of the panel (`systemctl --user restart plasma-plasmashell`) or the next login.

## Remove

    ./kde-battery-icons uninstall

takes back exactly what `install` did. If it made a theme of its own, that theme goes and your theme is switched on again.
`./kde-battery-icons status` says what is installed.

The icons are made by `docs/modern-ui/devtools/art/trayicons.py` from the drawings of the modern UI; `test.sh` tests the
script against a temporary home folder.
