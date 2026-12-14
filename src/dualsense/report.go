package dualsense

// License: GPL-3.0 or later
//
// The input report of the DualSense on USB (report 0x01, 64 bytes), as the kernel driver hid-playstation reads it
// (struct dualsense_input_report in drivers/hid/hid-playstation.c; the same layout is read by SDL, Steam and Wine):
//
//	 0  report id 0x01
//	 1  left stick x, 2 left stick y, 3 right stick x, 4 right stick y (0..255, 128 centre, y 0 = up)
//	 5  L2, 6 R2 (0..255)
//	 7  sequence number
//	 8  buttons[0]: D-pad hat (bits 0-3, 8 = none), square, cross, circle, triangle (bits 4-7)
//	 9  buttons[1]: L1, R1, L2, R2, create, options, L3, R3 (bits 0-7)
//	10  buttons[2]: PS, touchpad, mute (bits 0-2); DualSense Edge: Fn1, Fn2, left paddle, right paddle (bits 4-7)
//	11  buttons[3]
//	12  reserved (4)
//	16  gyro x, y, z, 22 accelerometer x, y, z (int16 little endian each)
//	28  sensor timestamp (uint32 little endian, 0.33 µs units)
//	32  reserved
//	33  touch point 1, 37 touch point 2: contact (bit 7 = no finger, bits 0-6 = touch id), x low 8 bits,
//	    x high 4 bits | y low 4 bits << 4, y high 8 bits; x 0..1919, y 0..1079
//	41  reserved (12)
//	53  status[0]: battery capacity (bits 0-3, tenths) | charge state (bits 4-7: 0 discharging, 1 charging, 2 full)
//	54  status[1]: headphone / microphone jack, mute; 55 status[2]
//	56  reserved (8)

import "encoding/binary"

// Report sizes
const (
	inputReportID   = 0x01
	inputReportSize = 64
)

// D-pad hat values (0 up, clockwise; HatNone when no direction is held)
const (
	HatUp        = 0
	HatUpRight   = 1
	HatRight     = 2
	HatDownRight = 3
	HatDown      = 4
	HatDownLeft  = 5
	HatLeft      = 6
	HatUpLeft    = 7
	HatNone      = 8
)

// Buttons is a set of DualSense buttons
type Buttons uint32

const (
	BtnSquare Buttons = 1 << iota
	BtnCross
	BtnCircle
	BtnTriangle
	BtnL1
	BtnR1
	BtnL2
	BtnR2
	BtnCreate
	BtnOptions
	BtnL3
	BtnR3
	BtnPS
	BtnTouchpad
	BtnMute
	BtnFn1         // DualSense Edge
	BtnFn2         // DualSense Edge
	BtnLeftPaddle  // DualSense Edge
	BtnRightPaddle // DualSense Edge
)

// Touchpad size of the DualSense
const (
	TouchWidth  = 1920
	TouchHeight = 1080
)

// Touch is one finger on the touchpad
type Touch struct {
	Active bool
	ID     uint8  // 0..127; a new touch gets a new id
	X, Y   uint16 // 0..TouchWidth-1, 0..TouchHeight-1
}

// Charge states
const (
	Discharging = 0
	Charging    = 1
	Full        = 2
)

// State is everything an input report carries
type State struct {
	LX, LY, RX, RY uint8 // 128 = centre; y: 0 = up
	L2, R2         uint8 // 0 = released
	Hat            uint8 // HatUp ... HatNone
	Buttons        Buttons
	Touch          [2]Touch
	Battery        int // percent 0..100
	Charge         int // Discharging, Charging, Full
	Gyro, Accel    [3]int16
}

// Neutral is a state with sticks centred, nothing pressed and a full battery
func Neutral() State {
	return State{LX: 128, LY: 128, RX: 128, RY: 128, Hat: HatNone, Battery: 100, Charge: Discharging}
}

// encode writes the input report for s into buf (inputReportSize bytes)
func (s *State) encode(buf []byte, seq uint8, timestamp uint32) {
	clear(buf[:inputReportSize])
	buf[0] = inputReportID
	buf[1], buf[2], buf[3], buf[4] = s.LX, s.LY, s.RX, s.RY
	buf[5], buf[6] = s.L2, s.R2
	buf[7] = seq

	hat := s.Hat
	if hat > HatNone {
		hat = HatNone
	}
	b0 := hat & 0x0f
	b1, b2 := uint8(0), uint8(0)
	set := func(b *uint8, flag Buttons, bit uint8) {
		if s.Buttons&flag != 0 {
			*b |= 1 << bit
		}
	}
	set(&b0, BtnSquare, 4)
	set(&b0, BtnCross, 5)
	set(&b0, BtnCircle, 6)
	set(&b0, BtnTriangle, 7)
	set(&b1, BtnL1, 0)
	set(&b1, BtnR1, 1)
	set(&b1, BtnL2, 2)
	set(&b1, BtnR2, 3)
	set(&b1, BtnCreate, 4)
	set(&b1, BtnOptions, 5)
	set(&b1, BtnL3, 6)
	set(&b1, BtnR3, 7)
	set(&b2, BtnPS, 0)
	set(&b2, BtnTouchpad, 1)
	set(&b2, BtnMute, 2)
	set(&b2, BtnFn1, 4)
	set(&b2, BtnFn2, 5)
	set(&b2, BtnLeftPaddle, 6)
	set(&b2, BtnRightPaddle, 7)
	buf[8], buf[9], buf[10] = b0, b1, b2

	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint16(buf[16+2*i:], uint16(s.Gyro[i]))
		binary.LittleEndian.PutUint16(buf[22+2*i:], uint16(s.Accel[i]))
	}
	binary.LittleEndian.PutUint32(buf[28:], timestamp)

	for i, t := range s.Touch {
		p := buf[33+4*i : 37+4*i]
		x, y := t.X, t.Y
		if x >= TouchWidth {
			x = TouchWidth - 1
		}
		if y >= TouchHeight {
			y = TouchHeight - 1
		}
		p[0] = t.ID & 0x7f
		if !t.Active {
			p[0] |= 0x80
		}
		p[1] = uint8(x)
		p[2] = uint8(x>>8)&0x0f | uint8(y&0x0f)<<4
		p[3] = uint8(y >> 4)
	}

	capacity := s.Battery / 10
	if capacity < 0 {
		capacity = 0
	}
	if capacity > 10 {
		capacity = 10
	}
	charge := s.Charge
	if charge < Discharging || charge > Full {
		charge = Discharging
	}
	buf[53] = uint8(charge)<<4 | uint8(capacity)
}
