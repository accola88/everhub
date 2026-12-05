# EverHub download for other distributions

The files here make the download that every release has for distributions without an EverHub package (Ubuntu 22.04 or
newer, Linux Mint 21 or newer, Debian 12, Fedora, Bazzite, SteamOS …, x86_64), and install it as a systemd **user**
service. On Arch Linux and the distributions based on it use the package (`packaging/arch`).

| File | What it is |
| --- | --- |
| `build-release.sh` | builds `out/everhub-<version>-linux-x86_64.tar.gz` and `out/SHA256SUMS` |
| `Dockerfile.build` | the build environment: Ubuntu 22.04 (glibc 2.35), so the program also starts on Ubuntu 22.04 and Mint 21 |
| `install.sh`, `uninstall.sh` | the installation in the download (and `uninstall.sh` in the installed folder) |
| `everhub.service`, `everhub-autostart.service` | the systemd user units |
| `get-everhub.sh` | the one-line installer: newest release, checked against `SHA256SUMS`, then its `install.sh` |
| `README-download.md` | the README of the download |
| `test-install.sh` | test of `install.sh` / `uninstall.sh` against a fake home with stub commands |
| `smoke-test.sh` | the download started on Ubuntu 22.04 / 24.04, Debian 12 and Fedora 41 in Docker containers |

## Build

    packaging/linux/build-release.sh

Needs Docker and a Go 1.26 toolchain with its module cache on the host (both are mounted into the container; Go
downloads nothing): `EVERHUB_GO` (default `~/.cache/olh-go/go`, else `go env GOROOT`), `EVERHUB_MODS` (default
`go env GOMODCACHE`). The working tree is taken as it is, like the PKGBUILD does; the version comes from `git describe`
(tag `everhub-<version>`). The script stops when the program needs a newer glibc than 2.35.

What the archive holds (one folder `everhub/`): the program, `static/`, the templates of `web/` the program needs,
`database/`, `99-everhub.rules`, the units, `install.sh`, `uninstall.sh`, `migrate-from-openlinkhub.sh` (from
`packaging/arch`), `.keep-on-update`, `VERSION`, `LICENSE`, `README.md`. The `web/` set and the list of the shipped files
a user may edit (`.keep-on-update`) are read from the PKGBUILD, so both packages ship the same.

## Checks

    bash packaging/linux/test-install.sh      # no root, nothing outside a temporary directory
    bash packaging/linux/smoke-test.sh        # after build-release.sh; pulls the distribution images

`smoke-test.sh` starts the program in containers that have their own network and see no device: no `/dev` node is passed
in and the device folders of `/sys` (Docker shows them read-only from the host) are covered by empty ones; should the
program still find a device, the test stops.

## How the installation works

- The program lives in `~/.local/share/everhub` and is also its working directory (EverHub reads and writes everything
  relative to it: `config.json`, `database/`, `stdout.log`).
- `everhub.service` runs it; `everhub-autostart.service` (enabled, `WantedBy=default.target`) starts it unless
  `~/.local/share/everhub/autostart-off` exists — the file the switch "Start with the system" in the settings creates.
  With lingering the user's units, and with them EverHub, start at boot, otherwise at login.
- The unit sets `LC_CTYPE=C.UTF-8`: in the POSIX locale the HID library stops the program when it converts the error
  message of a device that cannot be opened.
- The devices belong to the group `everhub` (`99-everhub.rules` is `99-openlinkhub.rules` with `GROUP="everhub"` instead
  of `OWNER="openlinkhub"`). The person is added to it; a session that does not have the group yet reaches the devices
  only after a restart, so the first installation asks for one and does not start the service.
- An update replaces the program, `static/` and `web/` and the shipped `database/` files; a file of `.keep-on-update`
  that is there already stays and its new version is written next to it as `<file>.new`. What the program wrote itself is
  not touched.
- OpenLinkHub (a user install of upstream's scripts or a system service): after asking it is stopped and disabled, its
  `99-openlinkhub.rules` are renamed to `99-openlinkhub.rules.off-by-everhub` (they come after `99-everhub.rules` and would
  give the devices to `openlinkhub`), and its data is copied once with `migrate-from-openlinkhub.sh` (only while EverHub has
  no `config.json`). OpenLinkHub's own files stay.
- `uninstall.sh` takes back only what the installation added (marker files in the installed folder): the group if it
  created it, lingering if it turned it on, OpenLinkHub's rules if it set them aside. Settings stay unless `--purge` or
  the answer says otherwise.
