# Contributing to EverHub

EverHub is based on [OpenLinkHub](https://github.com/jurkovic-nikola/OpenLinkHub) and adds a new web interface, drivers
of its own and packages. It is about Corsair and SCUF hardware and the AVerMedia Live Gamer Ultra 2.1 on Linux.
OpenLinkHub's own guide is kept unchanged in [docs/upstream-CONTRIBUTING.md](docs/upstream-CONTRIBUTING.md).

## Where a change belongs

- **OpenLinkHub's drivers and devices** (everything in OpenLinkHub's
  [list of supported devices](docs/supported-devices.md)): fixes and new devices are best sent to OpenLinkHub itself.
  EverHub takes over every OpenLinkHub release.
- **EverHub's own parts**, here:
  - the web interface (`static/ui`)
  - the drivers of the CORSAIR SABRE v3 PRO ergo, the SCUF OMEGA and the AVerMedia Live Gamer Ultra 2.1
  - the packages (`packaging/arch`, `packaging/linux`)
- [docs/FORK.md](docs/FORK.md) lists the OpenLinkHub files EverHub changes and how merges are kept simple.

## Issues

Please include:

- the device (name, USB id from `lsusb`), the EverHub version (Settings → About EverHub), the distribution and how
  EverHub is installed (Arch package or the download)
- the log: `journalctl -u everhub` (Arch package) or `journalctl --user -u everhub` (download)
- what you did, what you expected and what happened; for the interface a screenshot

## Pull requests

- Search existing issues and pull requests first. For a larger feature, open an issue and discuss it before writing it.
- **Keep changes small and focused.** No unrelated refactoring, formatting or cleanups with a fix.
- Use the existing code and structure instead of new abstractions, dependencies or stored state. Add new code in new
  files rather than large edits of OpenLinkHub's files (see docs/FORK.md).
- Explain **what** the change fixes and **why**.
- Test it, on real hardware when device behaviour is involved, and say what you tested.
- Comment what is not obvious, not every line.
- Every device keeps its own driver; shared helpers are fine, device logic stays in its driver.
- New interface texts go into `static/ui/lang/en.json` and `de.json`; the other languages follow.

Unclear, out-of-scope or untested pull requests may be closed without a line-by-line review.

## Licence

EverHub is licensed under the GPL-3.0, like OpenLinkHub. Contributions are accepted under the same licence.
