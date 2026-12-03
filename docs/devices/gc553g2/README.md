# AVerMedia Live Gamer Ultra 2.1 (GC553G2)

Driver: `src/devices/gc553g2`. Server endpoints: `src/server/modernui_capture.go`. Dev fake for the UI:
`docs/modern-ui/devtools/capturefake.py`.

The card is a USB capture card (HDMI 2.1 in and passthrough, USB 3.x out). Video and audio belong to the kernel
(`uvcvideo`, `snd-usb-audio`) and are not touched by EverHub. What the driver adds is the card's own settings
(HDMI input state with HDR flag, EDID mode and preset, HDR-to-SDR, Automatic VRR, audio levels, HDCP detection, the
4K120/144 USB mode) and its lighting (a solid colour and the card's own presets).

| Function | USB id | Reached through |
| --- | --- | --- |
| capture (video, audio, command channel) | `07ca:2553` | usbfs (`/dev/bus/usb/BBB/DDD`) |
| lighting, interface 1: HID LampArray (solid colour) | `07ca:d553` | hidraw, through the HID enumeration of EverHub |
| lighting, interface 2: the card's own presets | `07ca:d553` | hidraw, found by the driver among the HID interfaces with the same serial number |

The functions share the USB serial number; that is how the driver finds the capture function and the preset interface
of the card whose LampArray it was registered through. The preset interface is recognized by the SHA-256 of its HID
report descriptor, like the LampArray.

## Read this first: what talking to the card costs

The command channel of the card (extension unit 4 of the UVC interface 0) is not part of the video chain, so the
`uvcvideo` query ioctl does not reach it (it answers ENOENT). The only way to reach it is a control transfer through
usbfs, and usbfs needs the interface for itself. Every command session therefore

1. asks which kernel driver is bound to interfaces 0 and 1 (`USBDEVFS_GETDRIVER`),
2. takes interface 0 away from it (`USBDEVFS_IOCTL` with `USBDEVFS_DISCONNECT`) - `uvcvideo` removes `/dev/videoN`,
3. claims interface 0 (`USBDEVFS_CLAIMINTERFACE`),
4. runs the control transfers (`USBDEVFS_CONTROL`),
5. releases interface 0 and hands the drivers back (`USBDEVFS_RELEASEINTERFACE`, then `USBDEVFS_IOCTL` with
   `USBDEVFS_CONNECT` for interface 0 and, if it is found without a driver, interface 1). Step 5 runs in every case,
   also after errors. When the card re-enumerates under the session (mode switch, restart) the node disappears and
   ENODEV is expected: it is not treated as a failure of the cleanup.

**While a session is open there is no `/dev/videoN` of the card: the picture in OBS or any other capture program drops
out.** So the driver never polls. It talks to the capture function only on an explicit action, and every such request
has to carry `"interruptOk": true` or it is refused. Reading everything the page shows is one session.

Two actions are heavier: switching the HDMI preset restarts the card, switching the USB mode makes it re-enumerate. The
card leaves the USB bus for several seconds (video and audio are gone, the capture program loses its source). These
requests also need `"restartOk": true`. The call returns after the card is back (waiting up to 18 seconds for its new USB
address and its capture node) and reads the new value back.

The lighting (solid colour and presets) does not interrupt the video and needs no flag. Every lighting operation holds
the exclusive `flock(2)` lock of its hidraw node for the duration of the operation, without waiting: when another
program holds the node (one that locks it the same way) the operation fails at once instead of mixing reports. go-hid has no lock of its own, so the driver takes the lock on a second descriptor opened on the same
node; the lock is advisory and only keeps out programs that lock as well. The node is checked against sysfs
(`/sys/class/hidraw/hidrawN/dev`) so a node that was re-created for another device is never written to.

## Picture: capture formats and image controls (V4L2)

Besides the command channel the card is an ordinary UVC camera for Linux: `uvcvideo` creates `/dev/videoN` (capture)
and a metadata node. EverHub reads and sets the picture side through the standard V4L2 ioctls of the capture node,
which work while OBS or another program captures; they do **not** detach `uvcvideo` and do not interrupt the video, so
they need neither `interruptOk` nor a confirmation.

- `GET /api/ui/capture/video?deviceId=…`: the configured capture format, available combinations of pixel format, size and
  frame rate, and the image controls the driver reports.
- `POST /api/ui/capture/format {deviceId, width, height, fourcc, fps}`: selects an advertised combination on the idle
  video node and reads back the result. A running capture can refuse the change as busy. OBS and other applications
  can choose their own format.
- `POST /api/ui/capture/control {deviceId, control, value}`: sets one image control and returns the value read back.
- Only an allow-list of image controls: brightness, contrast, saturation, hue, gamma, sharpness, white balance
  (automatic, temperature), power line frequency, backlight compensation. Values are clamped to the driver's range
  and step. EverHub does not allocate capture buffers or start streaming.
- The node is found through sysfs (07ca:2553 with the card's serial, the node that can capture) and checked after
  opening (device number), so a node of another device is never used.
- `/dev/videoN` belongs to the group `video`; the package makes the user `everhub` a member.
- While one of the driver's own command sessions runs (see above), the node is missing for a moment: such a request
  answers with the reason `noNode`.

## Safety rules

- Settings are written only on firmware **1.0.10.2**. The firmware is read in the same session before every write; on any
  other firmware the driver reads but does not write (`ResultFirmware`). The check is built into the session: a writing
  command without the check of that session is refused before anything is sent (`ErrNotGated`).
- A setting is read first and written only when it differs. After a write it is read back and compared. Automatic VRR
  is the exception: the card has no command to read it, so it is always written and only the card's acknowledgement is
  checked (see below).
- The driver sends only commands from two allowlists (`readCommands`, `writeCommands` in `protocol.go`). Everything else
  is refused, a test checks that. Command `0x89` (Automatic VRR) is on the write list and is sent by `SetAutoVrr` only,
  behind the same firmware check as every other write.
- **No firmware update, no factory reset, no writing of EDID tables.** The driver does not contain those commands. EDID
  tables (the ones stored in the card for each preset and the one offered to the HDMI source) are read only. Use
  AVerMedia's software for firmware updates.
- The USB mode (descriptor index) is read and written only for `07ca:2553` with firmware 1.0.10.2: the session checks the
  USB descriptor of the node it opened (vendor and product id) before it touches anything.
- Only one command at a time: a second request while one runs is answered with `ResultBusy`, it is not queued.
- Stopping the device aborts a running command at its next wait; the session is closed (the drivers are given back) and
  any software lighting effect is stopped and the HID handles are closed. Nothing is written to the card on stop.

## What is tested, and how

The driver in this repository is tested against an emulated card and emulated HID lighting interfaces (LampArray and
presets) only: the control transfer sequences (including the usbfs ioctl sequence with a fake kernel, the error paths
and ENODEV), the packet format with packets worked out by hand and sample answers of the HDMI timing query (an HDR and
an SDR signal) and the Automatic VRR echoes, every command, the firmware gate, the refusal without the flags, the
exact bytes of the preset reports, the descriptor checks of both HID interfaces, the node lock, and the server
endpoints. **The driver has not run against a card yet.** What was tested on a card with firmware 1.0.10.2 is listed in
the last section.

## Protocol

### Transport

Control transfers to interface 0, wIndex = `0x0400` (unit 4, interface 0), wValue = selector << 8:

| Step | bmRequestType | bRequest | Selector | Data |
| --- | --- | --- | --- | --- |
| announce the length | `0x21` | `0x01` SET_CUR | 2 | length of the packet, 2 bytes little endian |
| send the packet | `0x21` | `0x01` SET_CUR | 1 | the packet |
| (wait 50 ms) | | | | |
| status length | `0xA1` | `0x85` GET_LEN | 2 | 2 bytes |
| status | `0xA1` | `0x81` GET_CUR | 2 | that many bytes (not used further) |
| response length | `0xA1` | `0x85` GET_LEN | 1 | 2 bytes |
| response | `0xA1` | `0x81` GET_CUR | 1 | that many bytes |

All transfers have a 1 second timeout. A reply must be as long as announced; a shorter one is a short reply. Reading
a length of 0 or more than 4096 bytes is refused.

### Packets

```
short form  A1 | len | 00 | 00 | command (4 bytes LE) | data ... | checksum      len = bytes of command + data + 2
long form   A1 | 80 | len&FF | 00 | command (4 bytes LE) | data ... | checksum    len = bytes of command + data + 1
```

The checksum makes the sum of all bytes of the packet zero modulo 256. The short form is used while command and data
take fewer than 127 bytes. The card answers in the same format (without the command field): the payload follows the
four header bytes. An answer without payload is the three bytes `A1 00 5F`. Examples:

| Command | Packet |
| --- | --- |
| firmware (0x77) | `a1 06 00 00 77 00 00 00 e2` |
| HDMI input stable (0x38) | `a1 06 00 00 38 00 00 00 21` |
| EDID mode merge (0x4D, data `04 00 00 00`) | `a1 0a 00 00 4d 00 00 00 04 00 00 00 04` |
| USB descriptor index 1 (0xB0, data `01 00 00 00 01 00 00 00`) | `a1 0e 00 00 b0 00 00 00 01 00 00 00 01 00 00 00 9f` |
| EDID block 0 of preset 0 (0x54, data `00 00 80 00`) | `a1 0a 00 00 54 00 00 00 00 00 80 00 81` |

The card answers command 0x77 with its firmware version: the long form with a zero terminated ASCII string, for example
`a1 80 0a 00 31 2e 30 2e 31 30 2e 32 00 57` for `1.0.10.2`.

### Reading status

A status read is retried when the card settles: up to four tries with waits of 0, 150, 350 and 700 ms before the tries; a
short reply, an invalid packet or an empty payload counts as a failed try. A transfer error is not retried. Some reads
(HDMI input state, EDID mode, USB descriptor index) are tried once.

| Command | Answer |
| --- | --- |
| `0x77` firmware | zero terminated ASCII, long form |
| `0x38` HDMI input stable | 4 bytes LE, 1 = stable signal |
| `0x37` HDMI input timing (only when stable) | 40 bytes: bit 0 of byte 0 = interlaced; LE16 at 6 = height (field height when interlaced), LE16 at 8 = width, LE16 at 14 = refresh rate in 1/100 Hz; **bit 4 of payload byte 18 = the receiver flags the signal as HDR** (byte 22 of the packet, which has a four byte header) |
| `0x4E` EDID mode | 1 byte: 0 internal, 1 copy, 4 merge |
| `0x56` HDMI preset | 1 byte: 0 `2.1-144`, 1 `2.1-120`, 2 `2.0`, 3 `1.4`; 4 to 6 are 0 to 2 in the second group |
| `0x76` HDR-to-SDR | 4 bytes LE, 0 or 1 |
| `0x0D` `0x67` `0x0B` `0x7F` gains (HDMI, headphones, microphone, controller) | 2 bytes, signed LE |
| `0x04` `0x06` HDMI audio format / sampling rate code | 1 byte each (what the codes mean is not verified) |
| `0x95` non-PCM audio on USB | 1 byte |
| `0x72` HDCP detection | 1 byte |
| `0x65` HDR InfoFrame (only when stable) | bytes; `87 01 1a` header, byte 3 = EOTF (0 SDR, 1 traditional HDR, 2 PQ, 3 HLG), byte 4 = static metadata type, bytes 5 to 28 = mastering values |
| `0xB1` USB descriptor index | 132 bytes, long form: `01 00 00 00`, byte 4 = index (0 or 1) |

### Changing settings

A write sends the command and accepts an acknowledgement (`A1 00 5F`) or an echo of the value (the forms the card
answers with are listed in `card.go`). After a write the driver waits 200 ms and reads the value back.

| Setting | Command | Data |
| --- | --- | --- |
| EDID mode | `0x4D` | 4 bytes LE (0 internal, 1 copy, 4 merge); read back up to 5 times at 200 ms |
| HDMI preset | `0x55`, then `0x25` | 1 byte: preset code (the group of the current code is kept); `0x25` restarts the card and may not be answered |
| HDR-to-SDR | `0x1F` | 1 byte |
| HDMI gain / microphone gain | `0x0C` / `0x0A` | 4 bytes, signed LE |
| headphones gain / controller gain | `0x66` / `0x80` | 2 bytes, signed LE (the controller channel answers with a nonzero success byte) |
| non-PCM audio on USB | `0x94` | 4 bytes LE |
| Automatic VRR | `0x89` | 1 byte: 1 on, 0 off; the answer must carry the setting as 4 bytes LE (short or long form); there is no command to read the setting |
| HDCP detection | `0x03` | 4 bytes LE |
| USB descriptor index | `0xB0` | `01 00 00 00` + index as 4 bytes LE; the answer is `A1 00 5F`; the card re-enumerates |

Gain ranges: HDMI -72 to 30, headphones -50 to 12, microphone -18 to 52, controller -10000 to 10000.

Automatic VRR: after the firmware check the driver always sends the value (there is nothing to compare it with and
nothing to read back). Examples: on `a1 07 00 00 89 00 00 00 01 ce`, answered with `a1 06 00 00 01 00 00 00 58`; off
`a1 07 00 00 89 00 00 00 00 cf`, answered with `a1 06 00 00 00 00 00 00 59`. An answer that is the other value, an
acknowledgement without payload, a payload of another length or an invalid packet is an error. Because the card cannot
tell the setting, `Capture.AutoVrr` is `{Value, Source: "set", At}`: what EverHub last set and the card
acknowledged. It is null until EverHub has set it and a later read of the card does not replace it (it is never
presented as a value read from the card). The value and its time are kept per card in
`database/profiles/gc553g2-<serial>.json` and loaded when the device starts, so they survive a restart of EverHub;
nothing is sent to the card then. Until the card is read, `Capture` holds only this value (`Capture.ReadAt` is empty).

HDMI preset switch: write the preset, wait 200 ms, restart the card, wait for the card to come back with a new USB
address (and its capture node), then read the preset in a new session and compare.

USB mode switch: write the index; the card re-enumerates by itself (the answer may be cut off by ENODEV, which is
accepted); wait for the new address, read the index in a new session and compare. Whether the capture formats really
changed (4K up to 60 fps versus 4K120/144) is not checked by the driver.

### EDID

Read only, both with the checksum of every 128 byte block checked:

- stored tables: command `0x54`, data = offset LE16 (`preset * 512 + block * 128`, presets 0 to 6) and length LE16 (128);
  block 0 first (header `00 ff ff ff ff ff ff 00`, at most 3 extension blocks), then the extension blocks;
- the table offered to the HDMI source: command `0x58`, data = `last`, `00`, block length LE16 (128), total length LE16;
  first the base block alone, then all blocks, which must match.

The result lists detailed timings of the base block and the CTA extension, the CTA video ids and the audio formats
(linear PCM, AC-3, DTS, Enhanced AC-3 with channels, sample rates, sample sizes or bitrate).

### Lighting (HID LampArray)

Standard HID LampArray feature reports on the hidraw node (report ids 1 attributes, 2 and 3 lamp attributes, 4 multi
update, 6 autonomous mode). The driver sends reports only to a device whose HID report descriptor has the known SHA-256
(`lampDescriptorSHA256`). The card has ten LEDs. A static colour is applied per lamp scaled by the lamp's level counts
and the brightness (0 to 100); the card's minimum update interval is kept between reports. EverHub can also animate
the LampArray with all 14 animated effects at a user-selected speed and brightness. The single-colour effects also use
the selected colour. An animated effect runs in the EverHub service: when the service stops, the LEDs keep the last
frame. The card's own presets (below) run on the card itself and keep running without EverHub; the lighting page offers
them as a separate choice next to EverHub's effects. `autonomous` gives the lighting back to the card. The driver does
not touch the lighting on start or stop.

#### The card's own presets

The lighting function has a second HID interface (recognized by the SHA-256 `6dd103e1...ccd` of its report descriptor;
the driver looks for it among the HID interfaces with the card's serial number and uses it only if exactly one matches).
It takes one 32 byte feature report:

```
75 20 00 <effect> 04 01 05 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
```

| Effect | Code | Effect | Code | Effect | Code |
| --- | --- | --- | --- | --- | --- |
| `static` | 01 | `rainbow` | 05 | `dancing-flash` | 09 |
| `breathing` | 02 | `rainbow-breath` | 06 | `rainbow-flash` | 0A |
| `blinking` | 03 | `comet` | 07 | `wave` | 0B |
| `cycle` | 04 | `rainbow-comet` | 08 | `glowing-yoyo` | 0C |
| `starry-night` | 0D | `flashing` | 0F | `rainbow-wave` | 10 |

Code 0E is not used. **The four bytes after the effect code (`04 01 05 01`) are sent unchanged for every effect; what they
mean (colour, speed, brightness?) is not known**, so the driver offers the presets as they are, without colour, speed or
brightness. If EverHub had set a solid colour through the LampArray, it first gives the lighting back to the card
(`autonomous`) and then sends the preset, because the presets only show while the card runs its own lighting. The state
shows `Rgb.Mode` = `native:<name>` and the list `Rgb.NativeEffects`; the list is empty (with `Rgb.NativeError`) when the
interface was not found.

## Registration, JSON and endpoints

The device registers through `07ca:d553` (HID usage page `0x59`) with product type `ProductTypeGC553G2`, template
`gc553g2.html` and the modern UI category `capture`. The JSON of the device holds the last values the card was read
with (`Capture`, `Capture.ReadAt`, `Edid`, `Last`, `Rgb`) and what the pages need to offer (`EdidModes`, `HdmiPresets`,
`UsbModes`, `AudioGains`, `WriteFirmware`, `Rgb.NativeEffects`). Before the first read `Capture` is null (or holds only the remembered Automatic VRR value, see below). Values only
come from an explicit read or from the verified result of an explicit change (the remembered Automatic VRR value is the one
exception).

Two entries of `Capture` are worth a note: `Hdmi.HdrDetected` is the HDR flag of the HDMI timing answer (a boolean while
the input is stable, null without a signal or before the first read; `Capture.HdrMetadata` tells the transfer
function), and `AutoVrr` is `{Value, Source: "set", At}` or null: **set by EverHub, not read from the card**.

The endpoints and their requests are described at the top of `src/server/modernui_capture.go`: `read`, `setting` (now
also key `autoVrr`, a boolean that needs `interruptOk`), `mode` and `rgb` (`status`, `static`, `autonomous` and `effect`
with `"effect": "<preset>"`; no flag, the lighting does not interrupt the video).

udev: `99-openlinkhub.rules` gives EverHub access to the lighting (`07ca:d553`) and to the USB device node of the
capture function (`07ca:2553`). The rule for the latter matches the device node only, so the video and sound nodes of
the card keep their permissions for capture programs.

## Tested on hardware, and what is still open

Tested on hardware (a card with firmware 1.0.10.2, the commands described above): HDMI input state with timing and
EDID mode code; switching the EDID mode (internal and merge in both directions with readback, copy by the card's
confirmation and a follow-up read); the HDMI preset 2.1-144 and 2.1-120 in both directions with the restart and the
readback, and the return from 2.0 to 2.1-144; reading the stored EDID table of a preset and all seven slots;
HDR-to-SDR off, on, off; the four audio gains, the non-PCM switch and HDCP detection changed and put back; the USB
descriptor index 0 and 1 with the re-enumeration; the LampArray (ten LEDs, colour, return to the card's effect).

Later EverHub hardware checks on Linux with a PS5 source:

- The card reported a stable 3840 × 2160 HDMI input at 119.87 Hz with HDR detected and HDR-to-SDR enabled.
  The resulting SDR picture still needs a visual comparison with the conversion toggled.
- The monitor's refresh rate varied between 85 and 89 Hz during gameplay with Auto VRR enabled. This verifies VRR
  passthrough when the monitor is connected to the capture card's HDMI output. The driver receives an echo when
  it writes Auto VRR and has no verified readback of whether VRR is active at the HDMI input or output. Card-side
  persistence across a restart remains unverified.
- A 3840 × 2160 MJPEG USB capture test received 1,200 frames in about ten seconds. FFmpeg reported one damaged
  buffer at stream startup, then completed the test without further warnings.

The Windows Streaming Center manual documents a VRR recording toggle for this model. It does not document a live
HDMI VRR status indicator. [AVerMedia Streaming Center manual](https://storage.avermedia.com/web_release_www/user_manual/Streaming_Center_User_Manual_JP_202603.pdf#page=14)

Still open:

- the card's own lighting presets: the report is known; whether the preset shows on the LEDs under Linux, what the
  four fixed bytes after the effect code mean, whether colour, speed or brightness can be changed, and what happens
  to a preset when a LampArray colour is set afterwards are open; the automatic hand-over to `autonomous` before a
  preset (after EverHub set a solid colour) has not been tried with this driver.

- preset code 2 (`2.0`) was not read back separately; HDMI 1.4 is read, never selected;
- what the HDMI audio format and sampling rate codes mean; whether the card delivers non-PCM audio (Dolby Digital 5.1)
  through the Linux audio devices;
- the 4K120/144 capture formats are not checked after a USB mode switch; 4K144 capture itself has not been tested
  (the test source gives 120 Hz at most); the modes were only tested with a 10 Gbit/s link;
- that the HDR InfoFrame read answers with a payload on every source (the driver only asks while the HDMI input is stable);
- the behaviour of the driver with two cards in one machine (they are told apart by the USB serial number; a card
  without serial number is found only when it is the only one);
- other firmware versions: reading may work, writing is switched off on purpose;
- the card is only registered while its lighting function (`07ca:d553`) is visible to the HID enumeration (hidraw
  permissions): without it there is no device in EverHub;
- whether both HID interfaces of `07ca:d553` always show up with the same serial number and whether the LampArray is the
  interface with usage page `0x59` (the registration depends on it; the preset interface is found by its descriptor);
- the node lock: it keeps out programs that use `flock(2)` on the same hidraw node, nothing else; with the libusb
  backend of hidapi (paths that are no `/dev` nodes) no lock is taken.

Not part of the driver: firmware updates, factory reset, writing EDID tables, changing the stored presets, a classic
UI page (`gc553g2.html` is only the identifier the modern UI routes by, there is no such file) and anything for other
capture cards.
