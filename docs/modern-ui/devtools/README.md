# Dev tools for the modern UI (not part of the upstream PR)

Ports: 27010 (real devices) and 27012 (DEVFAKES=1) are for looking at the UI by hand. The scripts in `pw/` use their own
servers on 27014 (real devices) and 27015 (DEVFAKES=1), so a test run never changes what the person at 27010/27012 sees:

    python3 devserver.py <repo> 27014 &  DEVFAKES=1 python3 devserver.py <repo> 27015 &

`pw/langcheck.js` needs more than 10 minutes for all languages; pass a few codes to run part of it.
`pw/fxsel.js` picks effects in tests (keyboard dock menu `[data-kfxmenu]`, a select elsewhere).
`pw/kbsave.js` – keyboard colour saving (floppy + unsaved dot), speed kept with a check mark, temperature effects at dock
height, effect menu opens downwards.

- `pw/actall.py BASE [WORKERS] [VIEWS] [OUT.json]` – interaction test of EVERY page against the fake devices (Python + CDP like `scan_all.py`,
  no extra dependency; the full docstring lists what it does and does not cover). It finds the controls of each page generically (select, toggle,
  slider, number, colour, text, radio, segmented buttons, tabs, popup menus, groups of tiles / chips / swatches / keys / list rows with a selected
  state, buttons), operates each one (another option / value; confirm and prompt dialogs answered), records every write request with HTTP and JSON
  status, reads the control again after the page redrew, after a full reload and after the original value was put back, checks that a colour is
  in the request that saved it, and tests with objects it creates itself (and deletes again) the user profile menu, the keyboard colour profile menu,
  fan curves and macros (steps of every kind). The Kompakt / Studio switch is tested at the end, one device per template. Buttons that delete
  something are never pressed otherwise. Non-device pages (overview, settings, macros, applications, RGB cluster) are included. Only serials of
  `GET /__fakes` are operated (asserted before each action and on every write); start a dev server of its own, the test changes fake state:

      DEVFAKES=1 LCD_HARNESS=http://127.0.0.1:27018 python3 devserver.py <repo> 27019 &
      (cd lcdharness && LISTEN=127.0.0.1:27018 DATA=/tmp/lcddata ./run.sh -upstream off &)
      KBTEST=1 python3 pw/actall.py http://127.0.0.1:27019 12 compact,studio /tmp/actall.json     # about 45 minutes, all 242 fakes

  env: `ONLY_DEV`, `ONLY_CAT`, `ONLY_SEC`, `PAGES=none|all|settings,macros,apps,cluster,overview`, `MAX_OPS`, `SIG_CAP`, `KBTEST=1` (also the 66 hidden
  `kbtest-*` layout fakes), `NO_RESTORE=1`, `VERBOSE=1`, `PAGE_TIMEOUT`. Report: per page -> controls -> action, writes, result (`ok`, `nowrite`,
  `refused:<message>`, `refused-ui:<toast>`, `fakegap:<url>` = the dev server remembered nothing of that write, `readback:inplace|reload`,
  `sent-without-colour`, `unsent`, `error:`/`fail:`); the text summary ends with the problem list and the `unsent` edits to judge.
  The dev server marks a write it did not remember with "[Test] nicht emuliert" (a remembered one says "nicht gesendet"), `GET /__fakes` lists
  the placeholder serials, `POST /__reset` forgets everything. The dev server now also remembers user profiles (`/api/userProfile*`), keyboard colour
  profiles (`/api/keyboard/profile/*`, also for the `kbtest-*` fakes), ARGB devices (`/api/argb`), the dial colours, the LCD changes of the fakes and
  the Xeneon reset; the backend's own messages come from `database/language/en_US.json`.
- Real devices: the dev server and the `pw/*.js` scripts borrow the answers of one real keyboard (K100) and one real iCUE LINK hub of the
  installed service. The dev server finds them by product name; `K100_SERIAL=… HUB_SERIAL=…` set them explicitly (the scripts need
  these two variables). No serial of a real device is written into these files.
- `pw/perf.js [BASE] [OUT.json]` – performance and resource check of the UI against a dev server with DEVFAKES=1 (one document, hash
  navigation like a person): per page the time until it is drawn, long tasks, and while idle the CPU time of the page, requests per
  minute, animation frames, open intervals and streams; then the leak check (all pages ROUNDS times, garbage collection, heap / DOM
  nodes / listeners / intervals / streams on the overview after each round). env `IDLE`, `PER_CAT`, `ROUNDS`. Only `/__fakes` devices.
- `scan_all.py` and `pw/actall.py` open only the placeholder devices of `GET /__fakes`: a page of a real device would read it through the
  installed service (the SCUF OMEGA page starts its live stream).
- `pw/readme-shots.js [BASE] [OUT_DIR]` – the README screenshots (`docs/screenshots/`), from a dev server started with
  `DEVFAKES=1 SHOWCASE=<serials>` (the device lists then show only these placeholder devices, see the head of the script).
- `devserver.py <repo> 27010` – read-only test server: serves static/ui, forwards GETs to the installed
  OpenLinkHub (127.0.0.1:27003), blocks every write (toast "[Test] nicht gesendet"), emulates /api/ui/*,
  adds fake keyboards `kbtest-<layout>` from database/keyboard (needs `kbmap.json` next to it) and
  remembers a chosen keyboard effect for the test view only.
- `pw/` – Playwright scripts (npm i playwright-core@1.50.0; browser /usr/bin/chromium):
  shot.js (screenshots), k100.js (K100 interaction test), fx.js (all effects), kball.js (all 65 layouts),
  geo.js (pixel compare with preview), cmp.js (preview vs app per page).
- `pw/langcheck.js [codes] [widths]` – every page of one device per category in each UI language (dashboard language
  overridden in the browser only): overflow, clipped labels, raw i18n keys, page errors. Run with
  `NODE_PATH=<dir with node_modules/playwright-core>` if playwright-core is not installed next to the scripts.
- Fan curves (fans page, `static/ui/js/pages/curves.js`): the devserver keeps `/api/temperatures/new|update|updateGraph|delete`
  and `/api/ui/temperatures/sensor` in memory and lays them over the real profile list; `GET /api/ui/temperatures/sources`
  is emulated (probes, HWMON, drives, GPU). `POST /__steps {"on":true}` pretends `graphProfiles` is off (step profiles).
  `pw/curves.js` tests presets, fixed %, new curve, point editing, sensor change, pump curve, delete and step profiles.
- Fan identification (individually addressable cooling RGB channels): `pw/identify.cjs [BASE]` checks the arrange and RGB switches, mouse hold and release, and separate RGB ports without changing hardware (identify requests are intercepted). `go test -race ./src/rgb ./src/devices/lsh ./src/server` checks frame isolation, restoration of the latest effect, topology changes, brightness limits, AIO protection and request validation.
- Macros (`pw/macact.js`): the devserver emulates `src/macro` + requests.go of upstream 0.9.5 (typing delay / jitter of text steps, keys closed up after a
  delete); `POST /__macro_gap {macroId, macroIndex}` removes a step without closing the gap, like a macro saved by an older version.
- `gen_layouts.py <repo> [--write]` – adds the keyboard languages the backend already has (BE, DE, ES, FR, IT, SE/SV, UK) to every
  model with ISO data in database/keyboard (hardware data copied from the model's ISO file, legends from existing files of
  that language matched by key position: hid family keyData[0], legacy family keyData[1]; Italian for the hid family bridged
  through the DE/UK/FR files). Refuses a file when a character key has no legend in the language. `OUT=<dir>` writes elsewhere.
  `go test ./src/keyboards/` checks every layout file (parses, unique key+layout, same LEDs per key position across languages).
- `art/kbart.py`, `art/msart.py` – build the line drawings of static/ui/img/art (webp lines + json caps/buttons/light zones) from the
  SVG drawing set: `python3 kbart.py <drawings dir> <repo> [name ...]` (keyboards, hints.json; an ISO drawing can derive its US
  version), `python3 msart.py <drawings dir> <repo> [name ...]` (mice.json, devices.json). Needs rsvg-convert, ImageMagick, numpy, Pillow.
- `fxcheck/` – Go-vs-JS harness proving static/ui/js/fxengine.js equals src/rgb: `sh setup.sh && go build -o fxgo . && node check.mjs`
  (`shimrand/` gives Go and JS the same random numbers; every effect has to be 100 % exact, the two flickering "go panic" cases are Intn(0) for
  speed < 1, which cannot run on hardware either). `fxgo`, `cases.json`, `out.json` are build output.
- `check_fakes.py` – compares the hand-written fakes of `fakes.py` with the driver sources (exported methods, RGB modes); run after an upstream update.
- Preview (approved design): docs/modern-ui/preview – serve with `python3 -m http.server 27020`.
- The devserver answers `/api/systemInfo` in the shape of the backend (`build`, `product`: version 0.1.0 based on 0.9.6, for "About EverHub") and
  accepts `POST /auth/logout` (204). The sign-out entry of the rail only shows with the dashboard setting `authEnabled`: switch it on for the
  test view with `POST /api/dashboard/update {"authEnabled": true}` (kept in memory; `POST /__reset` forgets it).
- `DEVFAKES=1 devserver.py <repo> 27012` – same, plus a fake HX1000i PSU and XC7 LCD block (backend JSON shape, jittering values);
  `POST /__reset` forgets everything the test view remembered. `pw/ovtest.js` tests the overview against it.
- `fakes.py` – phase-2 fake devices for DEVFAKES=1 (elite, hydro, cpro, lnpro, ccxt, cc with LCD, cduo, cone, motherboard,
  psuhid, psudongle, xc7, nautilusLcd, lt100): backend JSON shape, real method lists and hidden channel fields of each driver.
  `pw/phase2.js` visits every section of every fake (errors, layout, screenshots), `pw/p2act.js` operates every phase-2 control
  and checks the payloads against the classic pages.
- `lshfake.py` – `test-lsh`, an iCUE LINK System Hub with what the real test hub lacks: AIO pump with VRM cooler module, XD5 pump with
  two XD5 LCDs (the LCD list is the answer of `GET /api/ui/lcd/devices`), two LINK adapters (one with
  "2x QX Series Fans"), an HX1000i PSU with 3.3 / 5 / 12 V rails and a light-only device. The hub-only writes (`/api/hub/linkAdapter`,
  `/api/color/linkAdapter[/bulk]`, `/api/lcd/device`, per-device override / LED data) are kept in memory.
- `kbfakes.py` – fake keyboards per family (K55 zones, K70 MAX, Vanguard 96 PRO, Galleon, K95 Platinum, K65 PRO MINI, K70 CORE, K65 RGB,
  K100 AIR on receiver / cable, Vanguard 96 W, MAKR 75, disconnected K57): the real K100 JSON turned into each model, methods read
  from the driver source, layout from database/keyboard. The devserver also reads the methods of the real devices from the Go source.
  `pw/kbact.js` tests the family specific keyboard controls.
  `kbfakes.auto_specs` additionally creates one fake per keyboard driver (kb-<driver>, all 47 besides the K100) straight from
  the driver source; `pw/kbevery.js` visits every section of every one of them.
- `mfakes.py` – one fake per mouse driver (m-<driver>, all 55): JSON keys from the driver's `type Device` / `type DeviceProfile`,
  values, DPI stages, zones and the default key assignment read from its Go source; methods from the source.
  `pw/kbevery.js <width> m-` visits every page of every mouse, `pw/mact.js` tests the mouse controls.
- `srcfakes.py` – phase 5 fakes (p5-<driver>: headsets, SCUF, MM700/MM800/ST100, Nexus, Xeneon Edge) generically from the Go source,
  plus the database files the drivers load (Nexus LCD profiles, Xeneon widget catalog). `pw/p5act.js` and `pw/nxact.js` test them;
  `pw/kbevery.js <width> p5-` visits every page.
- `dfakes.py` – wireless receivers (dg-<driver>: slipstream, slipstreamV2, headset / HS80 MAX / Virtuoso MAX / Void dongles, K65 PLUS, SABRE V2 PRO,
  SCUF dongles, Dark Core SE dongle) from the Go source, with `PairedDevices` (productId -> paired device JSON), `devices` and the polling rates
  (`UpdatePollingRate` only on slipstream / slipstreamV2; slipstreamV2 has nothing paired). The real drivers register their receiver `Hidden: true`,
  the fakes are visible so the pages can be opened. Also `mem-4`, a 4 module memory kit shaped like the installed memory device (per-module effects, override).
- `capturefake.py` – `capture-test`, the AVerMedia Live Gamer Ultra 2.1 (category `capture`; DEVFAKES=1 and DEVFAKES=omega): the JSON exactly as
  `src/devices/gc553g2` marshals it, starting "never read" (`Capture`, `Edid.Table`, `Edid.Live`, `Last` null). `/api/ui/capture/read|setting|mode|rgb`
  are applied in memory with the strict checks of `src/server/modernui_capture.go`: a request without `"interruptOk": true` (and `"restartOk": true` for
  `/mode`) is refused, a read takes a moment and a restart a few seconds, settings are refused on another firmware. `POST /api/ui/capture/fake/state`
  (fake only) changes what the "card" reports: `{"firmware": "1.0.9.0"}`, `{"signal": false}`, `{"lighting": false}`, `{"busy": true}`, `{"fail": true}`.
  Also `{"hdr": true}`, `{"native": false}` and `{"autoVrrRemembered": true}` (like after a restart of OpenLinkHub that loaded the Automatic VRR memory).
  The modern pages (`static/ui/js/pages/capture.js`, sections Beleuchtung / Einstellungen) are tested by `pw/capact.py BASE [SHOTDIR]`
  (Python + CDP like `scan_all.py`; needs a DEVFAKES=1 server of its own, it resets the fake): every control with the confirm dialog dismissed and accepted,
  the POST bodies, locks, fonts, narrow screens, screenshots `cap-ui-*.png`.
