# SABRE v3 PRO Ergo Ultralight: driver notes

The Go package at `src/devices/sabrev3pro` provides an independent Bragi 1.5
driver for wired USB `2b3f` and receiver `2b42`. The integration into the device
registry and the UI is described under "OpenLinkHub integration".

The symmetrical SABRE v3 PRO PureVector (wired `2b43`, `sabrev3pro.SymmetricMouseID`)
uses the same properties and button files and is driven by the same code; upstream's
`sabrev3proWU` / `slipstreamV2` path is replaced for it (`forkOverrides`). The model a
mouse reports (property 18) is read once per mouse and only logged. Settings a mouse
does not report stay hidden (`Settings` fields are nil); a mouse with the sleep timeout
but without the sleep switch (property 13) still takes the time. Tested on hardware:
the ergonomic model only.

## Driver API

Import `OpenLinkHub/src/devices/sabrev3pro` and call
`sabrev3pro.Open(sabrev3pro.ReceiverID, "")` or use `sabrev3pro.MouseID` for a
wired mouse. Specify the USB serial when multiple matching devices are
connected. Close the driver when finished.

- `ReadInfo()` reads firmware, polling rate, DPI stages and, over the receiver,
  battery charge. The DPI array contains five regular stages and the sniper
  stage. The receiver and the mouse use separate sessions.
- `ReadLive()` reads only what changes on its own: the active DPI stage and, over
  the receiver, the link state and the battery charge. EverHub's monitor calls it
  every 10 seconds and the full `ReadInfo()` only at start, once a minute and
  after every change made in the UI; the settings are read every five minutes.
  A mouse that does not answer (asleep, out of range) is tried every 30 seconds
  with a single exchange. The exact cost per tick is in
  `src/devices/sabrev3pro/olh_poll.go`.
- `ReadLive()` reads only what changes on its own: the active DPI stage and, over the receiver, the battery and the link
  state (`ReadLink()` is the receiver's link check alone, nothing goes over the radio). The EverHub monitor polls it every
  10 s while somebody looks at the modern UI (a request under `/api/ui/` within 30 s) and otherwise only every 5 minutes,
  with just the receiver's link check in between, so the mouse's radio stays idle and the mouse can sleep; the full
  `ReadInfo()` runs every minute while the UI is open and once when it is opened again (`src/devices/sabrev3pro/olh_poll.go`).
- `SetDPI(stage, dpi)` sets a value from 100 to 42,000. Stage indices 0–4 are
  regular stages and index 5 is the sniper stage. `SetActiveDPI(stage)`
  selects a regular stage that is enabled.
- `SetPollingRate(hz)` sets 125, 250, 500, 1000, 2000, 4000 or 8000 Hz on the
  open USB device. A driver opened with `Open` reopens the same physical USB
  device by serial and verifies the new rate if the change disconnects it.
  When integrating through `New` with a caller-owned handle, reopen the handle
  after a disconnect and read the rate back before retrying.
- `SetButton(button, action)` stores a keyboard, mouse, consumer or device
  action for right click, middle click, back or forward. Use the mouse's action
  codes. Pass nil to restore the button's native function. A change preserves
  other buttons' existing records and verifies the files it writes.

## OpenLinkHub integration

`olh*.go` register the mouse and the receiver as devices and add to the driver: the device settings (lift height, angle
snapping and angle, surface preset, motion sync, ripple control, sleep, brightness, DPI stage enable / colours / reset,
PureVector status), the five button assignments (left included, with the rule that one button keeps a left click) and the
assignment types DPI cycle (24) and text (25). Properties and file formats: `onboard-formats.md`. The modern UI reaches
them through `POST /api/ui/sabre/setting` and `POST /api/ui/sabre/assignment` (`src/server/modernui_sabre.go`).
Factory reset and firmware updates are deliberately not implemented.

On the receiver, hardware tests changed DPI from 1600 to 1700 and back,
replaced and restored the back button's action, and changed the polling rate
from 1,000 to 2,000 and 8,000 Hz in separate runs. Both tests returned the
receiver to 1,000 Hz. The wired mouse likewise accepted the DPI and button
changes and returned to its original settings. It accepted 8,000 Hz and was
restored to its original 4,000 Hz. The driver reopened the device after USB
re-enumeration and verified the configured values.

## Coexistence with other configuration software

Other configuration software (for example Corsair Web Hub) can use the mouse
or the receiver at the same time. Two independent read sessions on the
receiver both return the current polling rate. Bragi sessions distinguish
replies, while persistent settings, operating mode and polling changes are
shared at the device level. A polling change can disconnect both clients.
Concurrent writes can overwrite each other or interrupt a multi-file change.

Use one configurator at a time and refresh from the device when switching.
Share one driver instance per USB unit, pause its device operations while
the user configures the mouse with other software, then read the current
device state before resuming. The driver serializes calls
within one instance. A browser or another process can still access the same
HID interface independently.

## Hardware used for testing

The receiver used for testing identifies as `1b1c:2b42`, product string
`CORSAIR SABRE v3 PRO WIRELESS USB Receiver`, USB `bcdDevice` `0400`.
[Upstream issue #583](https://github.com/jurkovic-nikola/OpenLinkHub/issues/583)
also supplies verbose USB listings for both connection modes:

- [Wired mouse `lsusb -v` listing](https://github.com/user-attachments/files/34848277/sabre-v3-ergo-usb.txt):
  `1b1c:2b3f`, product `CORSAIR SABRE v3 PRO PureVector ULTRALIGHT ERGO Gaming Mouse`,
  USB `bcdDevice` `0803` (displayed by lsusb as `8.03`).
- [Receiver `lsusb -v` listing](https://github.com/user-attachments/files/34848276/sabre-v3-receiver-usb.txt):
  `1b1c:2b42`, USB `bcdDevice` `0400` (displayed as `4.00`), matching the live receiver.

These are USB device revisions, not independently verified firmware versions.
Both listings show HID report descriptors as `UNAVAILABLE`; neither contains
HID report descriptors or configuration data. The report details below come
from the sysfs data of the connected receiver, not from the listings.

| Interface | Usage | Interrupt endpoints | HID reports |
| --- | --- | --- | --- |
| 0 | Mouse | IN `81` | Pointer/buttons/wheel |
| 1 | Vendor page `ff42`, usage `01` | OUT `01`, IN `82` | 64-byte input and output, no report ID |
| 2 | Vendor page `ff42`, usage `02` | IN `83` | 64-byte input, no report ID |
| 3 | Keyboard/consumer/system | OUT `02`, IN `84` | Report IDs `01`–`04` |

All endpoints advertise a maximum packet size of 64 bytes. Interface 1 is a
candidate configuration channel based on its descriptor; command framing and
register meanings have not been verified. Descriptor data alone cannot establish
compatibility with the SABRE v2 protocol.

The wired listing shows a different endpoint layout:

| Interface | Interrupt endpoints | HID report descriptor length |
| --- | --- | --- |
| 0 (mouse) | IN `82` | 66 bytes |
| 1 | OUT `04`, IN `84` | 27 bytes |
| 2 | IN `83` | 21 bytes |
| 3 (keyboard) | IN `81` | 62 bytes |

All wired endpoints also advertise 64-byte maximum packets. Wired `bInterval`
is 1, receiver `bInterval` is 4; both listings report High Speed USB. This describes
USB scheduling and does not establish the mouse's configured sensor polling rate.
Interface 1 is the configuration interface in both modes, with different
endpoint addresses. The wired report descriptor collected from sysfs matches
the receiver's 64-byte unnumbered command/reply descriptor on page `ff42`,
usage `01`.

## Verified on the receiver

On interface 1, the receiver accepts 64-byte unnumbered Bragi reports. The
request header contains address, reply-request flag, session ID and command.
The response echoes the address, session ID and command, with flags at offset
1 and status at offset 4. The payload starts at offset 5.

Commands used:

| Command | Arguments | Meaning |
| --- | --- | --- |
| `0x1b` | subcommand 1, four-byte nonce | open a session at an address; the response echoes the nonce and returns the session ID |
| `0x02` | two-byte little-endian property ID | read a property |
| `0x1b` | subcommand 2, session ID | close the session |

Properties read at address 0 (receiver) and 1 (mouse behind the receiver):

| Address | Property | Value on the test mouse |
| --- | --- | --- |
| 0 | 261, Bragi version | 1.5 |
| 0 | 19, receiver firmware | 8.2.45 |
| 0 | 1, receiver polling rate | 4 (1,000 Hz) |
| 0 | 54, active radio addresses | Mask `0x02` (address 1) |
| 1 | 19, mouse firmware | 8.5.48 |
| 1 | 15, battery charge in thousandths | 690 (69%) |
| 1 | 24–29, stored DPI values | 1600, 2400, 4800, 1600, 240, 400 |
| 1 | 30, active DPI stage index | 1 |
| 1 | 31, DPI enable mask | `0x80000007` |

## Listing the USB interfaces

From the repository root, using Python 3 with no additional dependencies:

```sh
python3 docs/devices/sabrev3pro/descriptors.py > /tmp/sabre-v3-receiver.json
```

The script reads sysfs only, excludes serial numbers, and never opens a device
node or sends HID commands. Exit status 1 means no selected USB device was found.
It also works when `/dev/hidraw*` is unavailable inside the development container.
Connect the mouse directly by USB and repeat to collect the wired descriptors.
If its PID differs, select it explicitly with `--pid HEX`.
