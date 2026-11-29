# SABRE v3 PRO onboard assignment formats

Layouts of the files in which the mouse (receiver 2b42, wired 2b3f) stores its onboard button assignments. Values
marked *verify* are not confirmed on the mouse yet; the files of an unmodified mouse (2, 28000–28004, 28006) are in the
last section.

## Device configuration (pid 2b3f)

| Property | Value |
| --- | --- |
| Profiles | none: one onboard assignment set, no profile switching |
| Assignment format version | 1 |
| Assignment list file | 28000 |
| Action file per button | 0 → 28006, 1 → 28001, 2 → 28002, 3 → 28003, 4 → 28004 (the left button's file is 28006, not 28000: that is the assignment list) |
| Buttons | 0 Left, 1 Right, 2 Middle, 3 Backward, 4 Forward (button 5, the mouse's own DPI button, keeps its factory record) |
| DPI | min 100, max 42000, step 1 (the pages use steps of 10), no sniper colour |
| Polling rate | wired and wireless codes 0–6 (125–8000 Hz) |
| Device settings | properties, see "Device settings" below |
| Host mode | configuration is written in host mode (property 3 = 2), then the mouse goes back to self operated (1) |

## Assignment list, file 28000 (version 1)

```
u16 magic 44093 | u16 0
per button: u8 key | u8 count | u16 flags | count × (u16 fileId | u16 options)
```

`options` is a bit set; these are the bits the driver writes or reads (other bits of a record are kept as they are):

| Bit | Name | Meaning |
| --- | --- | --- |
| 0x0001 | `OptPress` | the action starts when the button is pressed |
| 0x0010 | `OptEndOnOtherAction` | the action ends when another action starts |
| 0x0020 | `OptEndOnProfile` | the action ends on a profile change |
| 0x0040 | `OptEndOnRelease` | the action ends when the button is released |

`0x61` (`OptionsSingle`, the driver's single-action record) = press starts the action, release and profile change end it.

Macros and texts:

| Options | Bits | Meaning |
| --- | --- | --- |
| `0x31` (`OptionsRunToEnd`) | `OptPress`, `OptEndOnOtherAction`, `OptEndOnProfile` | plays to the end (default for new macros, and for texts) |
| `0x71` (`OptionsWhileHeld`) | the same plus `OptEndOnRelease` | "execute while held": ends when the button is released |
| `0x41` | `OptPress`, `OptEndOnRelease` | written by earlier versions of the driver; read as "while held" (bit `0x40` set) |

Reading: a macro is "while held" when bit `0x40` is set.

### Left click rule

The assignment of the left button can be changed, but at least one of the five buttons must give a left click afterwards:
the left button itself while it has its native function, or any button remapped to mouse button 1 (remap type 2, code 1).
A macro or any other remap does not count. The driver checks the current state of all five buttons (including the action
files of remapped ones) before it writes and refuses the change otherwise; nothing is written then.

## Remap action file (magic 1902), used by `Driver.SetButton`

```
u16 1902 | u8 type | u16 durationMs | 3 × 0 | target
type 1 keyboard: u8 n | n × u8 HID usage (HID modifiers 224–230)
type 2 mouse button: u8 (1 left, 2 right, 3 middle, 4 back, 5 forward)
type 3 consumer: u16 usage (205 play/pause, 183 stop, 182 previous, 181 next, 233 vol+, 234 vol−, 226 mute)
type 4 internal function: u16 (1 DPI up, 2 DPI down, 3 sniper, 6 DPI cycle)
type 5 gamepad button: u16 (read only, the driver does not write it)
```

The format can be read back, so assignments that are stored in the mouse can be shown.

## Macro file (magic 12460)

```
u16 12460 | u16 number of 8-byte blocks | 12 × 0 | blocks
```

Events are packed into 8-byte blocks; an event never crosses a block (the rest is zero-filled).

| Type | Event | Data |
| --- | --- | --- |
| 1 / 2 | key press / release | u8 HID usage; for 2b3f the mouse expects modifiers as 105–111 instead of 224–230 (*verify*) |
| 3 / 4 | mouse button press / release | u8 |
| 5 | relative mouse move | 2 × u16 |
| 6 | absolute mouse move | 2 × u16 |
| 7 | constant delay | u16 ms |
| 8 | random delay | 2 × u16 ms |
| 9 / 10 | vertical / horizontal scroll | u8 |
| 11 | short relative move | 3 bytes, two 12-bit signed values |
| 12 | short constant delay | u8 ms (≤ 255) |
| 13 | short random delay | 3 bytes, two 12-bit values |
| 14 | long constant delay | u24 ms |

For 2b3f a button's macro goes into that button's fixed file (28001–28004).

## Text file (magic 940)

```
u16 940 | u32 inter-character delay | u16 count | u16 second action | 6 × 0 | characters
```

The driver writes delay 0, count = number of characters, second action 0, options `0x31`. Characters: printable ASCII
(32 to 126) and line feed (newline), 1 to 900 of them; nothing else is written. *Verify*: how the mouse types other
characters and which keyboard layout it assumes (texts with other characters, written by other software, are shown as
foreign and not changed).

## OpenLinkHub assignment types of the mouse

The mouse pages know the assignment types of the other mice (1 media, 2 DPI +, 3 keyboard, 4 DPI -, 8 sniper, 9 mouse button,
10 macro). Two more exist for this mouse and clash with no other driver:

| Type | Name | Stored as |
| --- | --- | --- |
| 24 | DPI Cycle | remap type 4, code 6, options `0x61` |
| 25 | Text | text file (magic 940), options `0x31`; the text travels in `KeyAssignment.DeviceId` |

A macro assignment keeps "execute while held" in `KeyAssignment.ActionHold`.

## Device settings

Every setting is one property of the mouse (command 1 sets, command 2 gets; value u32 little endian). Properties of the
mouse are at the mouse's address (0 on the cable, the radio address behind the receiver); the polling rate of the wireless
connection is a property of the receiver (address 0). All writes happen in host mode and are read back. A mouse that does
not report a property answers the read with an error status: that setting is then not offered.

| Property | Setting | Values |
| --- | --- | --- |
| 2 | Brightness | percent × 10, in steps of 10 % (*verify*: whether this mouse has a light to dim) |
| 6 | Lift height | 2 low, 3 medium, 4 high |
| 7 | Angle snapping | 0 off, 1 on |
| 8 | Angle snapping angle | degrees, 0 to 90 |
| 11 | Power saving | 0 / 1 (read; decides which sleep timeout property is used) |
| 13 | Sleep | 0 off, 1 on (wireless only) |
| 14 | Sleep timeout | u32 ms, written only while property 13 is 1 |
| 55 | Sleep timeout while power saving is on | u32 ms; used instead of 14 when property 11 is on and the mouse is wireless |
| 31 | DPI stage enable mask | bits 0 to 4 the regular stages, bit 31 the sniper stage; a value of 0 means everything enabled |
| 47–51, 52 | DPI stage colours (stages 0 to 4, sniper) | 4 bytes: blue, green, red, 0 (*verify*: whether the mouse shows them) |
| 59 | Surface preset mode | 0 = the mouse's own surface calibration, 1 = stored preset; set to 1 before a preset is chosen |
| 60 | Surface preset | 0 Default, 1 MM Glass, 2 MM PRO, 3 MM, 4 MM350 PRO, 5 MM200 |
| 275 | Motion sync | 0 / 1 |
| 276 | Ripple control | 0 / 1 |
| 298 | PureVector calibration | read only: bit mask of the calibrated DPI stages (bits 0 to 4) |

Rules the driver keeps for the DPI stages: at least one regular stage stays enabled; disabling the active stage first
moves the active stage (property 30) to the next enabled one; the sleep timeout is 1 to 999 minutes. The DPI reset writes
400, 800, 1200, 1600 and 2000 DPI to the five stages, 400 DPI to the sniper stage and makes stage index 2 active; stage
colours and the enabled stages stay as they are. A reset is made of these plain property writes. Factory reset and firmware updates are not part of the driver: use the manufacturer's own software for them
(`Device.FactoryResetExternal` is always true).

## Files of an unmodified mouse (receiver 2b42, firmware 8.5.48)

Raw bytes in `factory-files.txt`; `files-after-f13.txt` is the same listing after F13 was assigned to the forward button
(only file 28004 differs).

- File 2 (key mappings): `01 01 01 01 01 00` – no header, one byte per button 0–5; buttons 0–4 native (bit 0),
  button 5 (the mouse's own DPI button) not native.
- File 28000: `3d ac 00 00 | 05 01 00 00 65 6d 02 00` – magic 44093, one record: button 5 → action file 28005,
  options 0x0002. The driver does not use that bit; writes must keep this record (covered by
  `TestF13OnForwardKeepsTheFactoryRecords`).
- Files 28001–28004 and 28006: 10 bytes of zeros each (present, unassigned). 28005 is not read.
