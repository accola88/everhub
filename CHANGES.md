# EverHub changes

What changed in each EverHub version. The changes of OpenLinkHub itself are in [CHANGELOG.md](CHANGELOG.md) (kept as
upstream ships it); the OpenLinkHub release an EverHub version is based on is named in its heading.
How versions are numbered and released: [docs/RELEASING.md](docs/RELEASING.md).

## Unreleased (based on OpenLinkHub 0.9.7 and its later changes up to 2026-12-24)

### Added
- SCUF OMEGA: games see it as a PS5 controller (DualSense), with its touchpad; it keeps its name SCUF OMEGA. In PC mode the OMEGA speaks the Xbox
  protocol, and its touchpad is a separate touchpad whose press is a mouse click, so games could not see the touchpad.
  EverHub now takes the controller's gamepad and touchpad and shows games a virtual DualSense instead: buttons, sticks,
  triggers, D-pad, both touchpad fingers and the touchpad press, and its battery in the desktop's battery indicator;
  rumble from a game goes back to the OMEGA. The fingers are read from the touchpad's own reports: the OMEGA leaves a
  lifted finger out of its next report instead of reporting its release, so Linux kept lifted fingers on the pad, and
  once both places were taken new touches were not recognised. While EverHub runs, the OMEGA's own Xbox controller is not shown to games
  (new udev rule `72-everhub-omega.rules`), so they see one controller. Games that know PlayStation controllers show
  PlayStation prompts and the touchpad works; for games that only know Xbox controllers, Steam Input (Steam games) and
  GE-Proton 11-8 or newer (other games) give them an Xbox controller by themselves. Where EverHub cannot hide the Xbox
  controller (EverHub was started after the controller was turned on: turn it off and on once; the download for other
  distributions, where EverHub runs as the desktop user) or cannot make the virtual controller, the OMEGA stays the Xbox
  controller it was.
- From OpenLinkHub: HS55 WIRELESS (`0a8f`) with sidetone, equalizer, button and sleep timer, on a drawing of its
  own.

### Changed
- Buttons page of the HS80 headsets (and the HS55): the settings of the one button stand next to the drawing; the list
  with a single entry is gone.
- From OpenLinkHub: a fan speed below 20 % sent to `/api/speed/manual` (manual mode, own scripts) is refused. EverHub's
  pages do not use that route.

### Fixed
- From OpenLinkHub: changes to temperature profiles are saved one after the other, so two at the same time no longer
  overwrite each other; the temperature of DDR5 modules is read from the sensor of the right slot; the COMMANDER DUO
  no longer crashes on a missing temperature probe and applies an edited curve at once; Slipstream receivers ask again
  before they put a device to sleep and connect a device only once at a time; more reliable battery level of the SCUF
  Envision Pro; the CPU sensor of a Raspberry Pi is found by itself.
- Changing the temperature source of a fan curve keeps a curve edit saved at the same moment.
- HS55 and HS80 wireless headsets: sleep timer "Off" is kept; it was saved as 15 minutes.
- The newer Slipstream receivers ask again before they put a device to sleep, too.
- CPU load: two readings within the same instant no longer give an invalid number, which left a single answer to the
  pages empty.

## 0.8.0 – 2026-12-13 (based on OpenLinkHub 0.9.7)

### Added
- From OpenLinkHub: K70 RGB (`1b13`) and HS80 MAX V2 WIRELESS (`2a1a`), shown on the K70 LUX drawing (same layout) and
  the HS80 drawing (same shape); macro repeat for the K55 PRO XT; the K57 RGB WIRELESS on its cable joins the RGB
  cluster.
- Fans and temperatures in the system monitor: a switch in the settings (General → Desktop) for OpenLinkHub's uhwmon
  integration, which hands the temperatures and fan and pump speeds of the devices to `sensors` and the KDE System
  Monitor. It needs the kernel module uhwmon, installed separately (the README describes how); the setting says when the
  module is not loaded or EverHub may not open it. Off by default; the package gives EverHub's service `/dev/uhwmon`.
- Battery in the taskbar: wireless mice, headsets and controllers appear with their battery in the battery indicator of
  the desktop (KDE Plasma, GNOME), through OpenLinkHub's battery integration. EverHub has it on by default, with a
  switch in the settings (General → Desktop). The package and the download installation give EverHub `/dev/uhid` and
  load the kernel module `uhid`. The virtual battery devices are not used as an extra mouse, keyboard or controller:
  Steam and games do not list them.
- Two balanced presets for fans and pumps, next to Quiet / Normal / Performance, with values from published fan-curve
  guides: **AIO balanced** follows the coolant of the AIO on the same device and is offered only on devices with an AIO
  (radiator fans 30 % up to 30 °C, 40 % at 35, 55 % at 39, 77 % at 43, 100 % from 46 °C; the pump steady at 70 % up to
  38 °C, then up to 100 % at 46 °C); **Fans balanced** follows the higher of CPU and GPU (case fans and air coolers:
  30 % up to 40 °C, 52 % at 65, 74 % at 75, 100 % from 84 °C; a pump on it steady at 70 % up to 75 °C). Each fan curve
  gets steeper with every point; unlike the older presets, both reach full speed (those reach 100 % only at 200 °C in
  the curve view).
- Optional battery icons for KDE Plasma (`extras/kde-battery-icons`): a mouse, a controller, a headset and a keyboard in the
  Breeze style from the drawings of EverHub, added for one user with `./kde-battery-icons install` (no root) and taken
  away again with `uninstall`.

### Changed
- iCUE LINK hub: the fan page shows what the driver really sent to each fan and pump (duty) and the temperature its curve
  read, instead of a value worked out in the browser. Both were the same so far; they differ when a sensor fails (the
  driver then uses a fallback temperature), while the coolant protection runs, and for sensors only the driver reads
  (power supply, external program). Other devices keep the estimate.
- K70 LUX, K70 LUX RGB and K70 RGB RAPIDFIRE: the top edge of the drawing now looks like the keyboard's (no buttons at
  the top left, no logo plate in the middle). Brightness and Windows lock are on the two round buttons and mute is next to
  the volume roller; before, these three keys were shown on the buttons around the roller.
- From OpenLinkHub: "Unable to get … temperature" warnings of the fan loops are written only in debug mode.

### Fixed
- From OpenLinkHub: SCUF Envision Pro receivers no longer leave a device handle open each time the controller sleeps
  and wakes (after many wake-ups no device could be opened any more), and the SCUF controllers use less CPU.
- K70 RGB, German layout: the key between T and U is labelled Z (OpenLinkHub's layout has a second Y there).
- A device that fails on every start no longer takes the whole service down. Many drivers end the service when a
  device does not answer while it starts; systemd then starts it again, and after 5 starts within a minute it gave up,
  leaving every device without control. The first failure still restarts the service, once for all devices that fail
  at that start (that heals a failure that happens once); when the same device fails again within 2 minutes, only that
  device is skipped and the error is logged (plug it in again or restart the service to retry).
- K100: the start no longer waits forever when the keyboard does not answer (seen right after a service restart). The
  start now waits 1.5 s before it switches the keyboard to software mode, every answer has a 2 s time limit and a
  failed start is tried once more; a keyboard that still does not answer is switched back to hardware mode and skipped
  instead of ending the service when it is unplugged.

## 0.7.0 – 2026-12-08 (based on OpenLinkHub 0.9.6)

### Security
- Web pages from other sites can no longer use EverHub through the browser. The interface has no sign-in by default,
  and a page open in a browser on the same computer could send it requests a browser lets through without asking
  (text or form uploads): change fan curves, replace all settings with an uploaded backup, put a file into the data
  folder and name it as the program of a curve's "external executable" sensor, or press media keys (`/api/media`).
  Through DNS rebinding (a foreign name that resolves to 127.0.0.1) it could also read the answers. EverHub now refuses
  a request a browser marks as coming from another site (a link to a page of EverHub still opens it), a
  change whose `Origin` is not the address it was sent to, and every request with a host name it does not answer to.
  Allowed names are IP addresses, `localhost`, the computer's name (also with `.local`) and the host of the sign-in
  address; other names (a reverse proxy, a name in the local network) go into the environment variable
  `EVERHUB_ALLOWED_HOSTS` (comma separated, `*` turns the name check off). Programs that are not browsers (scripts,
  the tray, Home Assistant) are not affected.
- A restored backup no longer brings executable files or files writable by other users into the data folder (files keep
  at most `rw-r--r--`).

### Changed
- CORSAIR SABRE v3 PRO PureVector, the symmetrical model (cable `2b43`, and behind the `2b42` receiver): EverHub's own
  SABRE driver now drives it as well, as it does the Ergo model (buttons stored in the mouse, device settings, battery),
  instead of OpenLinkHub's driver on the cable. Both models have the same properties and button files; the driver
  asks the mouse for its model once and shows only the settings it reports. Not tested on that model.
- SABRE v3 PRO sleep setting: a mouse that has the sleep time but no on/off switch still takes the time (before, the
  whole change was refused).

### Fixed
- Fan curves with the sensor "external executable": the program is stopped after 2 seconds and the reading counts as
  missing. Before, a program that hung stopped the fan control of its device, and the fans stayed at their last speed.
- CORSAIR SABRE v3 PRO: Steam and games no longer list the mouse as a game controller. One interface of the receiver
  declares joystick axes, so udev marked it as a joystick; EverHub's udev rules take that mark away, also for the mouse
  on its cable (the mouse keeps working as before). Takes effect after the next update and a reconnect of the receiver.
- iCUE LINK hub: an answer of the hub that is shorter than its header says (a faulty hub, a failed read) no longer ends
  the whole service with all other devices; the device list is read up to the end of the answer.

## 0.6.6 – 2026-12-06 (based on OpenLinkHub 0.9.6)

### New
- CORSAIR K100 "Static": a brightness slider under the colour. It darkens the colour itself (the K100 applies its
  brightness steps to the effects only, and its own brightness is set with the dial); the colour field keeps the chosen
  colour, and a stored colour opens again as that colour and its percentage.

### Changed
- Lighting previews on the device drawings show the colour itself instead of a mix with the dark page (keyboards, mice,
  headsets, accessories, the dial), and a device brightness the way the LEDs look (0.6 + 0.4 × the brightness instead of
  the brightness itself: at 40 % amber the drawing is no longer nearly black). A black colour or 0 % is drawn like an
  unlit part, not as a black one (SCUF OMEGA G keys, AVerMedia light bar, keys and zones).
- Lighting of a hub (iCUE LINK and other cooling hubs): no drawing of the chosen channel's device any more (pump heads,
  XD5); the channels are chosen and coloured in the strip. A device on its own keeps its drawing; the XC7 ELITE LCD shows
  only its front, where its LEDs are.
- CONTRIBUTING.md is EverHub's own guide (where a change belongs, bug reports, pull requests, licence); OpenLinkHub's
  guide is kept unchanged in [docs/upstream-CONTRIBUTING.md](docs/upstream-CONTRIBUTING.md).

### Fixed
- Keyboards, custom colours: the chosen keys show the colour brightness while its slider moves (before, the drawing
  changed only after the slider was let go).
- Keyboards, custom colours: the colour brightness slider starts at the brightness of the chosen key and goes up again as
  well as down. Before, it started at its last value and dimmed the key's already dimmed colour, so every further change
  made the keys darker (30 % and then 60 % gave 18 %) and 100 % did not bring the colour back.
- Fans and pumps: the shown pump duty ("Duty" on the fans page and in the curve editor) includes the minimums the driver
  applies to pumps. An AIO pump on a LINK hub whose curve is below 50 % runs at 70 % and is now shown so (Titan AIO at
  least 31 %, other pumps such as the XD5 below 20 % at 30 %; COMMANDER Core / DUO, PLATINUM and mainboard pumps below
  50 % at 70 %, or 50 % on step profiles; COMMANDER Core XT pumps below 20 % at 30 %). Before, it showed the bare curve
  value.
- CORSAIR K100 "Static": the preview shows the colour as the keyboard does. The driver sends the colour as it is, the
  preview dimmed it by the colour's own brightness stored in the profile (0.5 by default), so it looked half as bright
  as the keyboard and darker than "Custom".
- Lighting previews follow the device brightness slider while it moves: cooling devices (hubs, AIOs, LT100, XC7),
  memory, headsets, mouse pads and the headset stand, keyboards with a stepless slider and the RGB cluster (before they
  kept the brightness of the page load until it was opened again).
- Keyboard drawings: the light of the logo, the dial, round and side keys and keys that share a cap follows the effect
  preview and the colour card (it kept the colour of the page load).

## 0.6.0 – 2026-12-05 (based on OpenLinkHub 0.9.6)

### New
- Download for other distributions: every release has `everhub-<version>-linux-x86_64.tar.gz` with `SHA256SUMS`, for
  Ubuntu 22.04 or newer, Linux Mint 21 or newer, Debian 12, Fedora, Bazzite, SteamOS and other systemd distributions on
  x86_64. Its `install.sh` sets EverHub up as a systemd user service in `~/.local/share/everhub` (also on the read-only
  SteamOS and Bazzite): udev rules with the group `everhub`, start at boot (lingering), an update keeps settings and
  profiles, a running OpenLinkHub is stopped after asking and its settings are copied once; `uninstall.sh` removes it.
  One-line installation: `curl -fsSL https://raw.githubusercontent.com/accola88/everhub/main/packaging/linux/get-everhub.sh | bash`
  (checks the download against `SHA256SUMS`). The program is built on Ubuntu 22.04 and needs glibc 2.34.
- The switch "Start with the system" also works for the user service (`systemctl --user`) and names its commands.
- SCUF Envision Pro key assignment, "Studio" view: under the drawing the categories controller button, keyboard keys,
  mouse buttons, media and volume, macro (EverHub's macros) and disable, with "press and hold". Only what the driver
  carries out is offered (DPI and sniper are in its list but do nothing on the Envision); a note says that EverHub
  carries the assignments out, so they work while EverHub runs. The key page has the Compact / Studio switch.
- All new texts in the 17 languages of the interface.

### Changed
- SCUF OMEGA and SCUF Envision Pro key pages: the line from a label to its button is shown only for the button that is
  chosen or pressed on the controller (as on the mouse pages); the chosen button stays chosen after a reload (per tab
  and device). The studio category "controller button" shows the buttons as small keys in groups: d-pad, face buttons,
  bumpers and triggers, stick presses, centre.
- SCUF Envision Pro lighting in the order of the OMEGA's page: the Compact / Studio switch at the right of the header,
  then effect, colour, brightness and "Advanced"; the colour row is called "Colour", and the colour of an effect (static,
  pulse ...) stands before the brightness instead of under "Advanced".
- The Docker image workflow of OpenLinkHub no longer runs in EverHub's repository (it published an image with the old
  interface and without a version for every EverHub tag).
- SCUF OMEGA and SCUF Envision Pro device pages in one order: "Device" on top (battery, connection, the OMEGA's
  platform switch, firmware, serial number), then the settings the driver has (OMEGA: controller, energy, audio,
  receiver; Envision Pro: controller with the vibration, energy). The OMEGA page no longer shows the bootloader and the
  firmware of the second chip; the OMEGA receiver's page shows its firmware and serial number before the polling rate.

### Fixed
- Fan curve editor: the temperature axis starts at 0 °C, so a point at 0 °C (the first point of the presets) is shown and
  can be dragged; it started at 20 °C and cut that point off. The small curves of the fan cards still start at 20 °C.
- A user service on Bazzite and other Fedora Atomic systems (homes in `/var/home`) was taken for a system service, which
  turns off the virtual audio devices and the media control.

## 0.5.0 – 2026-12-05 (based on OpenLinkHub 0.9.6)

### New
- SCUF OMEGA key assignment, "Studio" view: under the drawing the categories controller button, audio on the PC,
  keyboard keys (with up to three modifiers, or by pressing the key combination on the keyboard) and macros (recorded
  from the keyboard or put together from keys, controller buttons and pauses). The controller stores all of them itself.
- SCUF OMEGA device page: the controller settings (polling rate, SOCD, touchpad, sleep) and the audio levels moved here
  from the key assignment page; the controller's and the receiver's polling rate share one row.
- All new texts in the 17 languages of the interface.

### Changed
- SCUF OMEGA device page in sections: device, controller, energy, audio, receiver, firmware; every setting appears once
  (the switch position of the connection is a line under the connection).
- SCUF Envision Pro: vibration and sleep only on the device page (they were on the key assignment page as well).
- Mouse lighting: one colour card beside the effects. It shows the zone picked on the drawing or in its menu, a colour
  pick takes effect at once, "To all zones" gives every zone that colour, the DPI and sniper colours are in the same
  menu, and the colours are saved with one button.
- Memory lighting: "Effect for" all modules or one module; the LEDs selected in the drawing choose the modules the
  effect goes to.
- AVerMedia lighting: "Runs in" EverHub or the card. Both use the same list of effects; the card's own effects keep
  running without EverHub, their colour, speed and brightness are fixed and shown greyed.
- README: what EverHub adds to OpenLinkHub (drivers, display, settings), new screenshots of the SCUF OMEGA pages.

### Fixed
- Mouse drawings: light zones placed where the mice have them: DARKSTAR and NIGHTSABRE front right, NIGHTSABRE front
  lines from the middle out to the flanks, DARK CORE RGB PRO side light 6, NIGHTSWORD RGB front, NIGHTSWORD V2
  underside, GLAIVE RGB front. The SABRE V3 PRO (no RGB LED) no longer shows a lighting page.
- SCUF OMEGA behind the receiver: a single keep-alive without an answer (a reply lost on the radio) no longer drops the
  controller and makes every setting be read again; it is asked again after a second and given up after three in a
  row, or at once when the receiver reports it as not connected. A controller that is asleep is looked for from the
  USB host id only (half the wait per probe, the receiver forwards nothing else), and after the receiver reports a
  link change it is looked for every half second for 15 s instead of 5 s. The log records the receiver's link changes
  with their content.
- SCUF OMEGA sticks: the stick drawing follows the stick's shape (circle, squircle, square) and the output dot stays
  inside it; on the diagonals of a stick with outer deadzone the controller's output adds up to more than the full
  travel, which drew the dot outside the circle. The numbers below still show the values as they are.

## 0.4.0 – 2026-12-04 (based on OpenLinkHub 0.9.6)

### New
- Device drawings for the LCD pump heads and modules (ELITE LCD, iCUE LINK AIO, NAUTILUS, XC7 ELITE, XD5 ELITE), the
  iCUE NEXUS, the XENEON EDGE, the MM700/MM800 mouse pads, the ST100 and LT100, the memory modules and the SCUF Envision
  Pro; the lighting pages of these devices preview the effects on the drawing.
- XENEON EDGE: the display page shows the kiosk page of the display as a preview inside the drawing (upstream's page,
  unchanged, through `/ui/xeneon-preview`).
- AVerMedia Live Gamer Ultra 2.1: all 14 effects run on the LampArray with colour, speed and brightness, previewed on
  the drawing; the card's own presets (they keep running without EverHub) stay a separate choice.
- SCUF OMEGA: the header shows the connection (cable or wireless) and the platform switch; in PlayStation mode only the
  buttons the controller remaps there (side buttons, paddles, G1, G5) are offered.
- SCUF Envision Pro: own drawing with its buttons, the lighting strip below G1–G5.
- Keyboards: every supported keyboard is shown on a drawing of its model with the keys of the active layout (ISO and
  US), all keys in the look of the former K100 page. Light bars are single clickable LEDs where the driver has them
  (K100, K95 PLATINUM / XT, GALLEON 100 SD, K70 PRO MINI WIRELESS); keyboards with brightness levels get a level
  switch on the lighting page. Parts of the GALLEON 100 SD the driver does not support (Stream Deck keys, dials,
  display) are drawn grey with a note.
- Keyboard keys page: the drawing at the size of the lighting page, the changed keys as chips under it, the colour
  profile in the header and a save bar that stays in view.
- Mice: drawings of their own models, top and side view at a fixed size with the buttons named beside them (the line
  of the chosen button is shown); light zones are picked on the drawing. Mice without a drawing keep the placeholder.
- Headsets (HS80, VIRTUOSO, VOID ELITE, VOID V2), the ST100 and the LT100: their light sources on the drawing, each
  one clickable; a logo the drawing does not show is the letter L.
- All new texts in the 17 languages of the interface.

### Changed
- The device tab of a device shows a small symbol instead of a drawing.
- Hubs, fans and AIOs have no studio view switch any more; the lighting pages of accessories and of the LT100 list
  their zones beside the drawing.

### Fixed
- SCUF OMEGA: after the controller had gone to sleep a few times it no longer connected through the receiver when it
  was switched on, because sessions left over from broken links were never ended and the controller ran out of
  sessions. Such sessions are now ended as soon as the controller answers again; if it still reports that no session is
  free, all of its old sessions are ended. The log now records each connect and disconnect, and a controller that is
  off is no longer logged as a warning.
- Battery levels: the SABRE v3 PRO (behind its receiver) and the SCUF OMEGA give their level to the battery list the
  XENEON EDGE and iCUE NEXUS battery widgets and the tray read (the SABRE was missing there); the OMEGA also gives its
  charge state and connection. The sidebar updates the levels every minute instead of only when a page loads. The
  OMEGA page no longer shows "-1 %" before the first reading and shows a full battery as fully charged, not charging.
- The interface shows the wireless SABRE V3 PRO of upstream's Slipstream driver as "SABRE V3 PRO" (the driver names
  it "PEO"; the tray and the XENEON EDGE and iCUE NEXUS pages, which are upstream's, still show the driver's name).
- The profile menu in a device's header closes again on every click beside it (after a first click on the page it
  stayed open), and the interface no longer keeps every page shown since the last click in memory.
- Colour picker of the gradient stops and the colour slots: after the colour dialog was closed without a choice, the
  next colour went to the stop or slot clicked before as well (after a stop was removed, every later choice failed).
- Keyboard, mouse and iCUE NEXUS pages: a change whose reply came after a click to another page drew the device page
  over the page now shown.
- Keyboard lighting: a modifier key pressed on its own no longer breaks the selection of several keys with Ctrl+click.
- Mouse key assignment, studio view: on a sniper button "press and hold" and "on release" are shown fixed, with the
  reason, instead of switching and jumping back after the save.
- AVerMedia: after the USB mode switch the new mode is read again until udev has set the permissions of the new node.
- The LCD editor shows the picture faintly around the display while its position or zoom is being changed.

## 0.3.0 – 2026-11-30 (based on OpenLinkHub 0.9.6)

### New
- **AVerMedia Live Gamer Ultra 2.1**: choose the capture resolution, frame rate and pixel format from the Video tab.
  RGB adds adjustable breathing, blinking and colour cycling, with a live preview in the card drawing.
- **Keyboard, mouse and AVerMedia lighting**: preview effects before saving them to the device.
- **Temperature colours** use the limits reported for the CPU, GPU, drive or memory sensor when available.
  Fan curves also use the limits of the selected GPU or the GPU supplying the highest temperature.

### Fixed
- **SCUF OMEGA**: the receiver retries after wake-up and reports the connection before loading settings in the background.
- **Fan identification** also works when pressing and holding the fan's name.
- **Keyboard lighting**: switching profiles in the interface waits until the current save is complete.
- **AVerMedia lighting**: recognize HID interfaces that appear more than once and show the actual lighting state after a failed preset change.

## 0.2.0 – 2026-11-30 (based on OpenLinkHub 0.9.6)

### New
- **SCUF Envision Pro**: pages after the model of the SCUF OMEGA – key assignment on a drawing with labels and lines,
  sticks & triggers panels, lighting, device page (the OMEGA drawing is a placeholder until an own drawing exists).
- **AVerMedia Live Gamer Ultra 2.1**: the page is split into Video · Audio · RGB · Info; new image controls (brightness,
  contrast, saturation, hue, gamma, sharpness, white balance, power line frequency, backlight compensation) and the list
  of capture formats, both through V4L2 without interrupting the video.
- **Mice without an own drawing** show a placeholder assembled from the buttons and light zones the mouse really has
  (side key grids, DPI buttons, tilt wheel, …).
- **SCUF OMEGA**: the fixed buttons (PS, Create, Options, Profile) are shown greyed in the drawing and light up when
  pressed; sticks and triggers follow the controller smoothly through a live stream.
- **Fan identification**: press and hold a fan tile or RGB port to make its LEDs blink.
- **AIO coolant protection** on the iCUE LINK hub: above 57 °C coolant every fan and pump runs at 100 % until every AIO
  is below 52 °C again (replaces OpenLinkHub's protection, which could be cleared by a second, cool AIO).
- **Start with the system**: a switch in the settings (start helper `everhub-autostart.service`).
- Mouse DPI studio: the stage markers can be dragged on the scale.
- Battery levels as a traffic light; temperature colours depend on what a sensor measures (a CPU at 60 °C is no longer
  red).
- Navigation like the original sidebar (tools at the bottom, GitHub link), devices that wake up appear by themselves.
- All new texts in the 17 languages of the interface (the newest pages in German and English first).

### Fixed
- AVerMedia lighting was missing when the system handed over the card's preset interface instead of its LampArray.
- SCUF OMEGA: the live view froze for half a second several times a minute (a read interrupted by a signal counted as
  a device error).
- SCUF OMEGA: sticks were shown upside down; the HID handle was not closed on unplug; the profile file is written
  atomically.
- Memory modules were missing after the switch from OpenLinkHub: the user `everhub` is now a member of the groups `i2c`
  and `video`.
- Stale page files after an update (the interface files are now revalidated on every load).
- The fork's handlers read the device list under its lock (a device plugged in at the same moment could stop the
  service); LCD value overlays no longer wait for a hanging `nvidia-smi`.

### Efficiency
- SABRE v3 PRO: far less radio traffic (48 exchanges per hour while the interface is closed instead of several
  thousand), a sleeping mouse is left alone.
- The interface asks the service much less often (no duplicate sensor reads, LCD previews cached, live views paused in
  a background tab). Measured with the interface closed: EverHub 2.0 % CPU and 89 MB against OpenLinkHub 0.9.6 2.2 % and
  97 MB on the same machine.

## 0.1.0 – 2026-11-29 (based on OpenLinkHub 0.9.5)

First release: the new web interface (the only one), drivers for the CORSAIR SABRE v3 PRO ergo, the SCUF OMEGA and the
AVerMedia Live Gamer Ultra 2.1, keyboard layouts for every language, the Arch Linux package that takes over the data of
an installed OpenLinkHub.
