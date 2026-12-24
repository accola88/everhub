# Working with upstream

EverHub is a fork of OpenLinkHub (https://github.com/jurkovic-nikola/OpenLinkHub, remote `upstream`; this repository is `origin`) and merges
every upstream release. The fork's own work lives in its own files wherever possible, so an upstream update merges
with few or no conflicts.

## Rules

- `CHANGELOG.md` stays exactly as upstream ships it; EverHub's own changes per version go into `CHANGES.md` (versions and
  tags: `docs/RELEASING.md`). A merged upstream release is named in the heading of the next EverHub version.
- New code goes into new files: device drivers in their own packages, server endpoints in `src/server/modernui_*.go`,
  the modern UI in `static/ui/`, development tools in `docs/modern-ui/devtools/`, optional extras for the desktop in `extras/`.
- A fork device needs no classic template: its `Template` value (`sabrev3pro.html`, `scufomega.html`, `gc553g2.html`) is only an
  identifier the modern UI routes by; there is no such file in `web/`.
- Fork devices are registered in `src/devices/fork_registry.go`, never in `devices.go`. A product id upstream also
  registers is only taken over when it is listed in `forkOverrides` (with the reason);
  `TestForkRegistryOverridesAreDeclared` fails when upstream starts registering one of the fork's ids.
- Fork product types are in `src/common/fork_products.go`, never in `common.go`.
- Fork handlers never read the device list with upstream's `devices.GetDevice` / `GetDevices` / `GetDevicesEx` /
  `GetTemperatureProbes`: those range over the live map without the package lock, and Go aborts the process on a
  concurrent map iteration and write (the fork's drivers register and remove devices at run time). They use
  `devices.LookupDevice`, `SnapshotDevices`, `WithDevice` (a read of the device's own maps under the lock) and
  `SnapshotTemperatureProbes` from `src/devices/fork_snapshot.go`. `devices.go` is not changed for this.
- Upstream files are only changed with a small, documented hook (list below). Keep such changes minimal and keep
  upstream formatting, so the diff against upstream stays small.
- The Go module stays `OpenLinkHub`: renaming it would touch every import and conflict with every upstream update.
  Rebranding changes names users see (UI, package, service description, README), not the module path.
- The texts of the API answers of the fork's devices are in `src/server/fork_messages.go` (German and English, English as the
  fallback for every other language), not in `database/language/*.json`: those two files stay exactly as upstream has them.
  `TestForkMessagesAreNotInUpstreamLanguageFiles` fails when a fork key lands there.
- Version and build information: the EverHub version is upstream's `version.Version` (set by `-ldflags`); `src/version/fork_version.go`
  adds the name, `UpstreamVersion`, `Commit` and `CommitModified` (also `-ldflags`) and `GetProduct()`, which `/api/systemInfo`
  returns as `product` for "About" in the settings. The package build sets all of them; a plain `go build` reports a development build.

## Upstream update

    docs/modern-ui/devtools/upstream_check.sh        # trial merge in a temporary worktree, lists conflicts, runs tests
    git fetch upstream --tags
    git merge upstream/main                          # on main
    # resolve the conflicts (see the list below): README.md and CONTRIBUTING.md stay EverHub's, upstream's new versions go to docs/upstream-README.md and docs/upstream-CONTRIBUTING.md
    # (git show upstream/main:README.md > docs/upstream-README.md), then: go build ./..., go vet ./src/..., go test -race ./src/...,
    # docs/modern-ui/devtools/scan_all.py against the dev server with all fake devices
    # a new upstream release: tag it as upstream does ("0.9.6"); the package finds the release EverHub is based on from the tags

After the merge check what upstream changed in the backend and whether the modern UI shows it (new devices → fakes in
`docs/modern-ui/devtools/`, new device methods/fields → the matching page in `static/ui/js/pages/`, new RGB effects →
`static/ui/js/fxengine.js`, removed routes or modes).

Checks that exist for this (all of them found something or proved nothing was needed in the 0.9.5 update):
- `git diff -w <old base> upstream/main -- src/rgb`: effect changes; if there are any, `sh docs/modern-ui/devtools/fxcheck/setup.sh && go build -o fxgo .
  && node check.mjs` there compares `static/ui/js/fxengine.js` with the Go code (every effect must stay 100 % exact);
- `python3 docs/modern-ui/devtools/check_fakes.py`: the hand-written dev fakes against the driver sources (methods, RGB modes); fakes of mice,
  keyboards, controllers and receivers are generated from the sources and follow new drivers by themselves;
- validation rules that upstream moves between handlers (`src/server/requests/requests.go`, `src/macro`, `src/temperatures`) are mirrored by the
  modern pages and by the dev server emulation (`devserver.py`): read the diff of those files, not only the changelog. "Internal" profiles in 0.9.5
  are *temperature* (fan curve) profiles, not RGB profiles;
- `99-openlinkhub.rules`: upstream may add ids the fork already lists — then drop the fork line (0.9.5 brought 2b42, the fork keeps only 2b3f).

## Upstream files the fork changes

| File | Why |
|---|---|
| `src/devices/devices.go` | AVerMedia vendor id in the enumeration; `LinkedDevices` handling in `StopDirty` (wireless devices leave the list with their receiver); in both goroutines of `initializeDevice` `defer newDeviceStart(pid, serial).finish()` / `start.finish()`, and the receiver callback is `start.addDevice` instead of `addDevice` (`fork_init_guard.go`): a driver that panics while it starts (upstream's `logger.Fatal` when a device does not answer) ends the service as upstream the first time, 3 s later and once for every device that fails at that start (systemd starts it again, which heals a failure that happens once); when the same device fails again within 2 minutes (recorded in `start-failures.json` in the config folder) it is skipped and the other devices keep running, so a device that fails on every start no longer ends in a restart loop that systemd gives up after 5 starts. Wireless devices a receiver registered before its start failed leave the list, and later ones of a skipped receiver are not listed; goroutines a driver started before the failure keep running until the next restart. `go test -tags everhubsim -run TestSimRestartPolicy -v ./src/devices/` plays systemd (`everhub.service` rules) against the guard and against upstream's behaviour |
| `src/devices/k100/k100.go` | `Init` calls `forkStart` (`fork_start.go`) instead of `setSoftwareMode`, `initLeds` and `getDeviceFirmware`: it waits 1.5 s before the switch to software mode (a restart does not switch the keyboard back and forth within a second), every answer has a 2 s time limit, answers still waiting are dropped before every request and after the start, a firmware answer of 0.0.0 (an earlier answer read in its place) waits for the next one and else fails the attempt, a failed exchange is tried once more, and a keyboard that still does not answer is switched back to hardware mode, closed and skipped instead of `logger.Fatal`. The answers carry nothing that matches them to their request, so an answer that arrives later than the next request still shifts the rest. The rest of the driver is upstream's (gofmt realigned the four comment lines above the hook). `TestInitUsesForkStart` fails when a merge brings the blocking calls back; `go test -tags everhubsim -run TestSimK100 -v ./src/devices/k100/` simulates a keyboard with late, lost and foreign answers, hangs, slow writes and unplugging |
| `src/monitor/monitor.go` | hot-plug for the AVerMedia vendor id |
| `src/server/server.go` | registers the modern UI routes (`setModernUiApiRoutes`, `setModernUiPageRoutes`); `return modernUiPagesOnly(r)` at the end of `setRoutes` sends every classic page address to the modern UI (see below) and wraps every route in `refuseForeignRequests` (`fork_request_guard.go`: requests of foreign web pages and unknown Host names are refused, `EVERHUB_ALLOWED_HOSTS` adds names) |
| `src/server/requests/requests.go` | arc margin bound typo (`req.Margin > 50`) |
| `src/devices/lcd/lcd.go`, `animation.go` | hooks for the modern LCD layouts (overlays rendered by the fork's `uilayout*.go`) |
| `src/devices/lsh/lsh.go`, `cc/cc.go`, `xc7/xc7.go`, `nautilusLcd/nautilusLcd.go` | apply LCD layouts, `GetLcdImagesInUse`, `ForgetUiDevice` on stop |
| `src/devices/{lsh,cc,ccxt,cduo,cpro,lncore,lnpro,elite,platinum}/*.go` | RGB frame hooks for temporary fan identification, with the original frame restored on release |
| `src/devices/lsh/lsh.go` | **safety divergence:** upstream's `protectLiquidCooler` is replaced by the fork's AIO coolant protection in `coolant_protection.go` (above 57 °C coolant every fan / pump channel is written at 100 % at the speed write, `speedForWrite` under `speedCommandLock`; released when every AIO reports a valid reading below 52 °C); `setSpeed` takes `speedCommandLock`, `updateDeviceSpeed` has the critical / revision branch. When upstream changes `protectLiquidCooler`, the speed loop or `setSpeed`, merge by hand and keep the fork's behaviour |
| `99-openlinkhub.rules` | udev rules for SABRE v3 PRO, SCUF OMEGA, AVerMedia (narrow rule for 07ca:2553 so OBS keeps /dev/video*); the SABRE's interface with joystick axes loses `ID_INPUT_JOYSTICK`, so Steam and SDL games do not list the mouse as a game controller. The packages make `99-everhub.rules` from it at build time (Arch: owner `everhub`; the download of `packaging/linux`: group `everhub`); there is no second copy; battery in the taskbar: `/dev/uhid` for the service (`OWNER`, so the packaging replacement covers it), and the input nodes of the virtual battery devices (`phys` `…hub/battery/…`, upstream's `src/battery`) ignored by libinput, joystick node not world-readable, headset form factor for UPower. The fork's own `72-everhub-battery.rules` takes the desktop user's controller access (`70-uaccess.rules`) away from those devices before `73-seat-late.rules` applies it, so Steam and SDL games do not list a second, empty controller (UPower still reads `ID_INPUT_JOYSTICK` and shows a controller). Both files are shipped by the PKGBUILD and the download (with `modules-load.d/everhub.conf`: `uhid`); sensors in the system monitor: `/dev/uhwmon` of the separately installed kernel module uhwmon for the service (`OWNER`; the module's own `99-uhwmon.rules` comes later and sets only the group), used by upstream's `src/uhwmon` behind the settings switch (`src/server/modernui_hwmon.go`, `src/config/fork_hwmon.go`; off by default as upstream) |
| `src/devices/lsh/lsh.go` | **safety divergence:** length checks (`payloadHas`, `fork_hub_bounds.go`) in `getDevices`, `getLedDevices` and `getLedDeviceTypes`: an answer shorter than its header says (faulty hub, failed read) no longer ends the service with every other device; upstream declined this in PR #543. `hubReader` (struct field, checked first in `read` and `readDeviceData`) replaces the hardware read in tests |
| `src/devices/lsh/lsh.go` | what the driver really did, for the fan pages (`src/cooling`, `/api/ui/speeds`): `cooling.Read(...)` in `updateDeviceSpeed` before the 50 °C fallback (profile, sensor and temperature each channel's curve read; 0 = the sensor failed) and `defer cooling.Sent(...)` in `setSpeed` after `speedForWrite` (the duties really sent, also the coolant protection's 100 %). Other drivers have no hooks; the UI estimates their duty |
| `src/temperatures/temperatures.go` | `GetExternalBinaryTemperature` runs the sensor program through `externalSensorCommand` (`fork_external_sensor.go`): stopped after 2 s, so a hanging program does not stop the speed loop of the device; at the end of `Init` `addForkPresets(profiles)` adds EverHub's balanced presets `balancedAio` (coolant of the AIO on the same device) and `balancedFans` (higher of CPU and GPU) from `fork_presets.go`: Internal, in memory only, after upstream's loop that would turn them into user profiles; a user profile of the same name stays. Not a hook, but tied to upstream's code: `SetTemperatureSource` (`fork_sensor.go`, used by `server/modernui_temperatures.go`) saves the temperature source of a profile with upstream's `mutex`, `cloneTemperatureProfile` and `saveProfileToDisk`, because `UpdateTemperatureProfileGraph` saves only curve points |
| `src/systeminfo/systeminfo.go` | `GetCpuUtilization` computes the share in `cpuShare` (`fork_cpu.go`): two reads within one kernel tick gave 0/0 = NaN, which JSON cannot carry, so that answer of the server stayed empty; it now keeps the last value, and the counters it compares with are behind a lock |
| `src/devices/{hs55W,hs80maxV2W,hs80maxW,hs80rgbW}/*.go` | `saveDeviceProfile` keeps sleep mode 0: these drivers offer "Off", upstream saved it as 15 minutes. Drivers without "Off" in `SleepModes` keep upstream's default of 15. `TestSleepOffIsKept` (`src/devices/fork_sleep_test.go`) fails when a driver that offers "Off" replaces it |
| `src/devices/slipstreamV2/slipstreamV2.go` | `sleepMonitor` asks for the inactivity a second time before it puts a device to sleep, the same block as upstream's `slipstream.go` (6a53dd81); drop ours when upstream adds it |
| `src/backup/backup.go` | `unzipFile` writes restored files with `perm & 0o644`: no executable file and nothing writable by other users comes out of a backup archive (`fork_restore_test.go`) |
| `src/config/config.go` | `setSystemService` also counts homes in `/var/home/` (Fedora Atomic: Bazzite, Silverblue) as a person's, so the user service of `packaging/linux` keeps virtual audio and media control; the default of `enableBatteryIntegration` (a new `config.json` and one without the key) is `forkBatteryIntegrationDefault` from `fork_battery.go` (on; upstream: off), which also has the setter of the settings switch |
| `.github/workflows/docker-publish.yml` | the job runs in upstream's repository only (`if: github.repository == …`): its image is OpenLinkHub's Dockerfile (old interface, no version), which pushed an image for every `everhub-*` tag before |
| `README.md` | the EverHub README. Upstream's README is kept unchanged as `docs/upstream-README.md` (credit and history); on a merge conflict keep ours and refresh that copy |
| `CONTRIBUTING.md` | EverHub's contribution guide. Upstream's is kept unchanged as `docs/upstream-CONTRIBUTING.md`; on a merge conflict keep ours and refresh that copy (`git show upstream/main:CONTRIBUTING.md > docs/upstream-CONTRIBUTING.md`) |
| `database/keyboard/k70rgb-de.json` | label typo: the key between T and U is `Z` (upstream names it `Y`, so the German layout had two Y). When upstream fixes it, the fork's change goes away in the merge |
| `.gitignore` | development tool output; `start-failures.json` (the start record of `fork_init_guard.go`) of a service run from the repository |

`database/language/*.json` are exactly upstream's files (`git diff upstream/main -- database/language` is empty).

Everything else of the classic interface is back to exactly upstream (`git diff upstream/main -- web static/js static/css src/dashboard` is empty).

## The classic interface

The modern UI is the only interface. The classic one (`web/*.html`, `static/js/*.js`, `static/css/**`, the classic language texts in
`database/language/`) stays in the repository **unchanged**, so upstream updates merge without conflicts there, but it is not
reachable: `src/server/modernui_pages.go` sends every `GET` / `HEAD` request for a classic page (`/`, `/device/...`, `/settings`,
`/temperature`, `/rgb`, `/macros`, `/lcd`, `/apps` ... and every unknown address) to `/ui/` with `302`; the old address of a device
page, `/device/<serial>` (a bookmark; the serial must match `common.AlphanumericDashRegex`), goes to `/ui/#/d/<serial>`. The rule is
deny by default: only these paths are not redirected, because the modern UI or a device needs them:

| Path | Why |
|---|---|
| `/ui`, `/ui/...` | the modern UI; `/ui/xeneon-preview?deviceId=…` renders upstream's unchanged `web/xeneon.html` for one XENEON EDGE as the preview of the display page (`src/server/xeneon.go`) |
| `/api`, `/api/...` | the REST API (also the Prometheus metrics) |
| `/static/...` | all files: the modern UI, and the scripts and styles of the two classic pages below |
| `/login` | sign-in page of the optional authentication (`web/login.html`); the modern UI has none of its own |
| `/xeneon` | page of the XENEON EDGE kiosk, it runs on the display itself (`web/xeneon.html`); linked from the display page of the modern UI |

The modern UI also reads `static/css/themes/default.css` (upstream's keyboard layout classes, measured by `static/ui/js/pages/kbdraw.js`).

What this means after an upstream update:
- changes upstream makes to classic pages need no attention, except `login.html` and `xeneon.html` (and `static/css/themes/default.css`
  for the keyboard drawing);
- a page upstream adds is hidden without a change. `TestClassicPageRoutesAreRedirected` (`src/server/modernui_pages_test.go`) reads the
  routes of `setRoutes` and fails when a route outside `/api` appears that `modernui_pages.go` does not know: decide there whether it is
  a page (redirected) or something the modern UI needs;
- a new device needs a classic template only if upstream's own code asks for one; the fork's devices have none;
- `docs/modern-ui/devtools/scan_all.py` reports every link of a modern UI page to a classic address as a problem.

The setting `uiMode` of earlier fork builds is gone; an old `dashboard.json` that still has the key is read without a problem.

## Packaging and the name

The product is called **EverHub**: the modern UI (title, rail, icon `static/ui/img/everhub-icon.svg`, "About EverHub" in the settings),
the package, the service (`everhub.service`, user `everhub`), the README. The icon of the program is one file: copy the chosen design over
`static/ui/img/everhub-icon.svg` (proposals: `docs/modern-ui/design/everhub-icon-{a,b,c}.svg`; the file is used by the tab icon, the rail and `static/ui/manifest.json`). The Go module, the config keys, the session cookie and
the other internal names keep `OpenLinkHub` on purpose, so upstream updates stay mergeable. Names users can still see and that are
OpenLinkHub's on purpose: the title of the sign-in page (`dashboard.pageTitle`, default "OPENLINKHUB WebUI"; the modern UI ignores that setting), the names of the virtual
input devices (`src/inputmanager`: "OpenLinkHub Virtual Keyboard" ...), "OpenLinkHub Backend Device" in the device JSON, the
upstream docs and the file names `99-openlinkhub.rules`, `OpenLinkHub.service`.

`packaging/arch/` builds the local Arch package from the checkout (`makepkg`, see its README): `/usr/bin/everhub`, the unit `everhub.service`
(no `[Install]` section) and the unit that is enabled instead, `everhub-autostart.service` (starts the service at boot unless
`/var/lib/everhub/autostart-off` exists; that file is what the switch "Start with the system" in the settings creates and removes,
`src/server/modernui_autostart.go`, because EverHub runs as an unprivileged user and cannot enable units), sysusers,
tmpfiles, `99-everhub.rules` (made from `99-openlinkhub.rules`), the data in `/var/lib/everhub` (`static/`, the needed `web/` templates, `database/`)
and `migrate-from-openlinkhub`, which copies the data of an installed OpenLinkHub once (`test-migrate.sh` tests it; `test-install.sh` tests the
move of an old `everhub.service` enablement to `everhub-autostart.service` in `everhub.install`).
The package conflicts with `openlinkhub`, `openlinkhub-bin` and `openlinkhub-git`. The version comes from `git describe` and reaches the
program through `-ldflags` (`src/version/fork_version.go`): tag a release `everhub-<version>`; the upstream release shown in "About"
is the newest upstream tag (`<digits>.<digits>.<digits>`).

`packaging/linux/` makes the download for distributions without a package (Ubuntu, Linux Mint, Debian, Fedora, Bazzite, SteamOS):
`build-release.sh` builds the program in an Ubuntu 22.04 Docker container (glibc 2.35 at most; the Arch build needs 2.38) and writes
`everhub-<version>-linux-x86_64.tar.gz` and `SHA256SUMS` to `packaging/linux/out/`. The archive holds the same files as the data
directory of the package (the `web/` set and the `backup` list of user-editable files are read from the PKGBUILD, one place decides) plus
`install.sh`, `uninstall.sh` and two systemd **user** units: EverHub runs as the person's user service from `~/.local/share/everhub`,
the devices belong to the group `everhub` (udev rules with `GROUP=` instead of `OWNER=`), lingering starts it at boot.
`everhub-autostart.service` is the same helper as in the package, as a user unit; `modernui_autostart.go` asks `systemctl --user` when
it runs as a login user (uid 1000 or above). `get-everhub.sh` is the one-line installer (newest release, checked against
`SHA256SUMS`). `test-install.sh` tests install, update, OpenLinkHub takeover and removal against a fake home with stub commands.

SCUF OMEGA as a DualSense (`src/devices/scufomega/padbridge*.go`, `src/dualsense/`):

- `72-everhub-omega.rules` takes the desktop user's access to the OMEGA's own Xbox pad away. This applies while
  `/run/everhub` exists (`RuntimeDirectory=everhub` in the package's `everhub.service`) and
  `/var/lib/everhub/omega-xbox-output` does not.
- The same rule gives the desktop user the hidraw node of the virtual DualSense.
- Only the Arch package ships the rule. In the download EverHub runs as the desktop user, so there the OMEGA stays an
  Xbox controller; the bridge starts only when the pad is hidden.
- While bridged, the OMEGA's battery entry uses device type 4, which upstream's `src/battery` leaves out of its list
  (`data.DeviceType > 3`). `TestBatteryListSkipsBridgedType` fails when upstream changes that.

What the package ships from `web/`: `login.html`, `xeneon.html`, `404.html`, the `xeneon-*.html` widgets and every template they use
(computed by the PKGBUILD). `TestWebTemplatesStandAlone` (`src/templates/fork_web_test.go`) checks that such a set parses and is
complete; the PKGBUILD runs it on the files it is about to ship. After an upstream update that adds a template the login or kiosk page
uses, the test and the build show it.

## Device drawings

Keyboards, mice, headsets, the ST100 stand and the LT100 towers are drawn on line drawings in
`static/ui/img/art/` (`<name>.webp` lines + `<name>.json` key caps, buttons and light zones). They are built from
the SVG drawings by `docs/modern-ui/devtools/art/kbart.py` (keyboards, hints in `hints.json`) and `msart.py`
(mice from `mice.json`, the other devices from `devices.json`). Register a drawing by driver template in the
`ART` map of `static/ui/js/pages/kbart.js`, `msart.js` or `artlight.js`; a model of the same shape can use another
model's drawing (`shared`), the page then says whose it is. Keyboards lay the active layout's keys onto the
drawn caps and fall back to the generated view when the layout does not fit; mice without a drawing use the
generic mouse drawing. The other model drawings (LCD coolers, displays, MM700/MM800, SABRE v3, SCUF) live in
`static/ui/img/` and are registered in `static/ui/js/pages/device-art.js`.
