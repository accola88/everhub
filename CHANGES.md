# EverHub changes

What changed in each EverHub version. The changes of OpenLinkHub itself are in [CHANGELOG.md](CHANGELOG.md) (kept as
upstream ships it); the OpenLinkHub release an EverHub version is based on is named in its heading.
How versions are numbered and released: [docs/RELEASING.md](docs/RELEASING.md).

## Unreleased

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

### Fixed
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
