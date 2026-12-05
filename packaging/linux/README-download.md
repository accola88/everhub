# EverHub

Control for Corsair and SCUF hardware and the AVerMedia Live Gamer Ultra 2.1, based on
[OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub). Licence: GPL-3.0 (see `LICENSE`). Source code and
documentation: <https://github.com/accola88/everhub>.

This download is for systemd distributions without an EverHub package (Ubuntu 22.04 or newer, Linux Mint 21 or newer,
Debian 12, Fedora, Bazzite, SteamOS …) on x86_64. On Arch Linux, CachyOS, EndeavourOS and Manjaro use the package.

## Install

Run as your normal user (not with sudo) in this folder:

    ./install.sh

The script installs EverHub to `~/.local/share/everhub` as a systemd user service and asks for your password once
(sudo or run0) for the udev rules that give EverHub access to the devices, the group `everhub` and the start at boot.
If OpenLinkHub runs, it offers to stop it and to take over its settings. After the first installation restart the
computer once, then open <http://127.0.0.1:27003>.

Options: `--no-linger` (start EverHub at login instead of at boot), `--yes` (no questions).

## Update

Unpack the new download and run its `./install.sh` again. Settings, profiles and curves stay.

## Remove

    ~/.local/share/everhub/uninstall.sh

It asks whether your settings should be kept.

## Logs

    journalctl --user -u everhub
