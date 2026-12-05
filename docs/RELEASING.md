# Versions and releases

## Version numbers

EverHub uses [semantic versioning](https://semver.org): `MAJOR.MINOR.PATCH`.

- **PATCH** (0.2.**1**): fixes only.
- **MINOR** (0.**3**.0): new functions, new devices or pages, a merge of an OpenLinkHub release that brings new functions.
- **MAJOR** (**1**.0.0): the version from which EverHub counts as stable (every driver tested on its hardware). Before
  that, 0.x versions may change behaviour between minor versions.

The OpenLinkHub release a version is based on is shown separately (the package builds it into the program; "About
EverHub" in the settings shows both).

## Tags

A release is an **annotated tag** `everhub-X.Y.Z` on `main` (the prefix keeps it apart from OpenLinkHub's tags such as
`0.9.6`). The package takes its version from the newest such tag: a commit after it is built as
`X.Y.Z.r<commits>.g<hash>`, so test builds need no tag of their own.

    git tag -a everhub-0.2.0 -m "EverHub 0.2.0" -m "<the summary of CHANGES.md>"
    git push origin main everhub-0.2.0

A pushed tag is not moved or deleted any more; a mistake is fixed by the next PATCH version.

## Before a tag

1. `CHANGES.md`: the section of the version complete, "unreleased" replaced by the date.
2. `go build ./...`, `go vet ./src/...`, `go test -race ./...`.
3. The interface checks of `docs/modern-ui/devtools`: `pw/actall.py` over all placeholder devices (0 pages with
   problems), `scan_all.py`, `pw/langcheck.js`.
4. `packaging/arch`: `makepkg` (its checks: templates, migration, install scripts).
5. `packaging/linux`: `bash test-install.sh` (install, update, OpenLinkHub takeover, removal against a fake home),
   `build-release.sh` (the download, built in an Ubuntu 22.04 container; it stops when the program needs a newer glibc
   than 2.35) and `smoke-test.sh` (the download starts and answers on Ubuntu 22.04 / 24.04, Debian 12, Fedora 41 in
   containers that see no device).
6. The package installed on real hardware: every connected device shows up, a short look at each page.

## GitHub release

One release per tag, with the section of `CHANGES.md` as its text. Attached: the download for other distributions and
its checksums from `packaging/linux/out/`, built from the tag (the one-line installer `get-everhub.sh` looks for exactly
these two files in the newest release):

    packaging/linux/build-release.sh
    gh release create everhub-X.Y.Z packaging/linux/out/everhub-X.Y.Z-linux-x86_64.tar.gz packaging/linux/out/SHA256SUMS \
        --title "EverHub X.Y.Z" --notes-file <the section of CHANGES.md>

The Arch package is not attached: it is built from the repository with `makepkg` (see `packaging/arch/README.md`).
