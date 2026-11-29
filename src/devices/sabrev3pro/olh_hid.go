package sabrev3pro

// License: GPL-3.0 or later
//
// Translation of OpenLinkHub's input ids (inputmanager constants, the values of /api/input/*) into the codes the
// mouse stores: HID keyboard usages, consumer usages and mouse button numbers. Text is typed on the same US key
// positions as OpenLinkHub's own InputControlKeyboardText, so a macro behaves the same onboard and in software.

import im "OpenLinkHub/src/inputmanager"

// HID keyboard usages of OpenLinkHub's key ids
var hidKeys = map[uint16]uint16{
	im.KeyA: 0x04, im.KeyB: 0x05, im.KeyC: 0x06, im.KeyD: 0x07, im.KeyE: 0x08, im.KeyF: 0x09, im.KeyG: 0x0a,
	im.KeyH: 0x0b, im.KeyI: 0x0c, im.KeyJ: 0x0d, im.KeyK: 0x0e, im.KeyL: 0x0f, im.KeyM: 0x10, im.KeyN: 0x11,
	im.KeyO: 0x12, im.KeyP: 0x13, im.KeyQ: 0x14, im.KeyR: 0x15, im.KeyS: 0x16, im.KeyT: 0x17, im.KeyU: 0x18,
	im.KeyV: 0x19, im.KeyW: 0x1a, im.KeyX: 0x1b, im.KeyY: 0x1c, im.KeyZ: 0x1d,
	im.Number1: 0x1e, im.Number2: 0x1f, im.Number3: 0x20, im.Number4: 0x21, im.Number5: 0x22,
	im.Number6: 0x23, im.Number7: 0x24, im.Number8: 0x25, im.Number9: 0x26, im.Number0: 0x27,
	im.KeyEnter: 0x28, im.KeyEsc: 0x29, im.KeyBack: 0x2a, im.KeyTab: 0x2b, im.KeySpace: 0x2c,
	im.KeyMinus: 0x2d, im.KeyEqual: 0x2e, im.KeyLeftSquare: 0x2f, im.KeyRightSquare: 0x30, im.KeyBackslash: 0x31,
	im.KeySemicolon: 0x33, im.KeySingleQuote: 0x34, im.KeyTilde: 0x35, im.KeyComma: 0x36, im.KeyDot: 0x37,
	im.KeySlash: 0x38, im.KeyCapslock: 0x39,
	im.KeyF1: 0x3a, im.KeyF2: 0x3b, im.KeyF3: 0x3c, im.KeyF4: 0x3d, im.KeyF5: 0x3e, im.KeyF6: 0x3f,
	im.KeyF7: 0x40, im.KeyF8: 0x41, im.KeyF9: 0x42, im.KeyF10: 0x43, im.KeyF11: 0x44, im.KeyF12: 0x45,
	im.KeyPrtSc: 0x46, im.KeyPause: 0x48, im.KeyIns: 0x49, im.KeyHome: 0x4a, im.KeyPgUp: 0x4b,
	im.KeyDel: 0x4c, im.KeyEnd: 0x4d, im.KeyPgDn: 0x4e, im.KeyRight: 0x4f, im.KeyLeft: 0x50, im.KeyDown: 0x51,
	im.KeyUp: 0x52, im.KeyNumLock: 0x53, im.KpDivide: 0x54, im.KpMultiply: 0x55, im.KpMinus: 0x56,
	im.KpPlus: 0x57, im.KpEnter: 0x58, im.Kp1: 0x59, im.Kp2: 0x5a, im.Kp3: 0x5b, im.Kp4: 0x5c, im.Kp5: 0x5d,
	im.Kp6: 0x5e, im.Kp7: 0x5f, im.Kp8: 0x60, im.Kp9: 0x61, im.Kp0: 0x62, im.KpDot: 0x63, im.KeyMenu: 0x65,
	im.KeyF13: 0x68, im.KeyF14: 0x69, im.KeyF15: 0x6a, im.KeyF16: 0x6b, im.KeyF17: 0x6c, im.KeyF18: 0x6d,
	im.KeyF19: 0x6e, im.KeyF20: 0x6f, im.KeyF21: 0x70, im.KeyF22: 0x71, im.KeyF23: 0x72, im.KeyF24: 0x73,
	im.KeyLeftCtrl: 0xe0, im.KeyLeftShift: 0xe1, im.KeyLeftAlt: 0xe2, im.KeyWindowsKey: 0xe3,
	im.KeyRightCtrl: 0xe4, im.KeyRightShift: 0xe5, im.KeyRightAlt: 0xe6,
}

// consumer usages of OpenLinkHub's media ids (and the screen brightness keys)
var consumerKeys = map[uint16]uint16{
	im.MediaPlayPause: 0xcd, im.MediaStop: 0xb7, im.MediaPrev: 0xb6, im.MediaNext: 0xb5,
	im.VolumeUp: 0xe9, im.VolumeDown: 0xea, im.VolumeMute: 0xe2,
	im.KeyScreenBrightnessUp: 0x6f, im.KeyScreenBrightnessDown: 0x70,
}

// mouse button numbers of OpenLinkHub's mouse ids
var mouseButtons = map[uint16]uint16{
	im.BtnLeft: 1, im.BtnRight: 2, im.BtnMiddle: 3, im.BtnBack: 4, im.BtnForward: 5,
}

// internal functions of the mouse for OpenLinkHub's assignment types 2 (DPI +), 4 (DPI -), 8 (Sniper) and 24 (DPI Cycle)
var internalFunctions = map[uint8]uint16{2: 1, 4: 2, 8: 3, 24: 6}

const hidLeftShift = 0xe1

// textKeys: characters on US key positions, as inputmanager's charToKey / shiftedToBase
var textKeys = func() map[rune][2]uint16 {
	out := map[rune][2]uint16{}
	plain := "abcdefghijklmnopqrstuvwxyz"
	for i, c := range plain {
		out[c] = [2]uint16{0x04 + uint16(i), 0}
		out[c-'a'+'A'] = [2]uint16{0x04 + uint16(i), 1}
	}
	for i, c := range "1234567890" {
		out[c] = [2]uint16{0x1e + uint16(i), 0}
	}
	for i, c := range "!@#$%^&*()" {
		out[c] = [2]uint16{0x1e + uint16(i), 1}
	}
	for c, code := range map[rune]uint16{' ': 0x2c, '\n': 0x28, '\r': 0x28, '\t': 0x2b, '\b': 0x2a, '-': 0x2d,
		'=': 0x2e, '[': 0x2f, ']': 0x30, '\\': 0x31, ';': 0x33, '\'': 0x34, '`': 0x35, ',': 0x36, '.': 0x37, '/': 0x38} {
		out[c] = [2]uint16{code, 0}
	}
	for c, code := range map[rune]uint16{'_': 0x2d, '+': 0x2e, '{': 0x2f, '}': 0x30, '|': 0x31, ':': 0x33,
		'"': 0x34, '~': 0x35, '<': 0x36, '>': 0x37, '?': 0x38} {
		out[c] = [2]uint16{code, 1}
	}
	return out
}()

// reverse lookup for reading assignments back
func reverse(m map[uint16]uint16) map[uint16]uint16 {
	out := make(map[uint16]uint16, len(m))
	for k, v := range m {
		if _, taken := out[v]; !taken || k < out[v] {
			out[v] = k
		}
	}
	return out
}

var (
	olhKeyOfHID      = reverse(hidKeys)
	olhMediaOfUsage  = reverse(consumerKeys)
	olhMouseOfButton = reverse(mouseButtons)
)
