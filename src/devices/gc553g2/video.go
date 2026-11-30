package gc553g2

// Package: gc553g2
// The video node of the card: the capture formats it offers and a few image controls (brightness, contrast ...), through
// the ordinary V4L2 ioctls of /dev/videoN (v4l2.go). This is not the command channel of the card: nothing here detaches
// uvcvideo, so the node stays where it is and a capture program (OBS) keeps its picture. When the driver's own command
// session has taken the card away from uvcvideo, the node is not there for that moment and the request fails with
// VideoNoNode or VideoGone (a clear error, never a panic).
//
// The node is found through sysfs: the video4linux devices below the USB device 07ca:2553 with the card's USB serial, the
// one whose capabilities say video capture (the metadata node of uvcvideo is skipped). It is opened read-write and
// non-blocking for the length of one request. Only the image controls of videoControlDefs can be read or changed.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/logger"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// VideoInfo is what the video node offers
type VideoInfo struct {
	Node     string         `json:"node"`     // /dev/videoN of the capture node
	Card     string         `json:"card"`     // the name the video driver gives the card
	Formats  []VideoFormat  `json:"formats"`  // largest picture first
	Controls []VideoControl `json:"controls"` // the image controls the driver has, in a fixed order
	Current  *CaptureFormat `json:"current,omitempty"`
}

// VideoFormat is one pixel format of the capture node
type VideoFormat struct {
	FourCC      string      `json:"fourcc"` // NV12, YUYV, MJPG ...
	Description string      `json:"description"`
	Compressed  bool        `json:"compressed"`
	Sizes       []VideoSize `json:"sizes"` // largest picture first
}

// VideoSize is one frame size of a format with its frame rates (highest first). A size range (stepwise or continuous,
// which uvcvideo does not use for sizes) is one entry with the largest size and SizeRange set.
type VideoSize struct {
	Width     int             `json:"width"`
	Height    int             `json:"height"`
	Fps       []float64       `json:"fps"`
	SizeRange *VideoSizeRange `json:"sizeRange,omitempty"`
	FpsRange  *VideoFpsRange  `json:"fpsRange,omitempty"` // the frame rates are a range: Fps holds its two ends
}

// VideoSizeRange is a stepwise or continuous range of frame sizes
type VideoSizeRange struct {
	MinWidth   int `json:"minWidth"`
	MinHeight  int `json:"minHeight"`
	MaxWidth   int `json:"maxWidth"`
	MaxHeight  int `json:"maxHeight"`
	StepWidth  int `json:"stepWidth"`
	StepHeight int `json:"stepHeight"`
}

// VideoFpsRange is a stepwise or continuous range of frame rates
type VideoFpsRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

func (f VideoFormat) area() int {
	if len(f.Sizes) == 0 {
		return 0
	}
	return f.Sizes[0].Width * f.Sizes[0].Height // the sizes are sorted, the largest first
}

// VideoControl is one image control of the video node
type VideoControl struct {
	Key      string          `json:"key"`      // the name of the control (see videoControlDefs)
	ID       uint32          `json:"id"`       // V4L2 control id
	Type     string          `json:"type"`     // integer, boolean or menu
	Name     string          `json:"name"`     // the driver's name for it
	Min      int             `json:"min"`      //
	Max      int             `json:"max"`      //
	Step     int             `json:"step"`     //
	Default  int             `json:"default"`  //
	Value    int             `json:"value"`    // the current value
	Inactive bool            `json:"inactive"` // not applicable right now (white balance temperature while white balance is automatic)
	ReadOnly bool            `json:"readOnly"`
	Menu     []VideoMenuItem `json:"menu,omitempty"` // the entries of a menu
}

// VideoMenuItem is one entry of a menu control; Value is what the control takes
type VideoMenuItem struct {
	Value int    `json:"value"`
	Name  string `json:"name"`
}

// VideoControlResult is the value of a control after it was set, read back from the driver
type VideoControlResult struct {
	Control string `json:"control"`
	Value   int    `json:"value"`
}

// VideoSource is where the video node's formats and controls come from. The real one is v4l2Video; tests use a fake.
type VideoSource interface {
	Info() (*VideoInfo, error)
	SetControl(key string, value int) (*VideoControlResult, error)
}

// videoControlDef is a control that may be read and changed
type videoControlDef struct {
	Key string
	ID  uint32
}

// videoControlDefs is the allow-list: the image controls (V4L2_CID_BASE is 0x00980900), named like v4l2-ctl names them.
// Nothing else is read or written, whatever the driver offers.
var videoControlDefs = []videoControlDef{
	{"brightness", 0x00980900},
	{"contrast", 0x00980901},
	{"saturation", 0x00980902},
	{"hue", 0x00980903},
	{"white_balance_automatic", 0x0098090c},
	{"gamma", 0x00980910},
	{"power_line_frequency", 0x00980918},
	{"white_balance_temperature", 0x0098091a},
	{"sharpness", 0x0098091b},
	{"backlight_compensation", 0x0098091c},
}

// VideoControlKeys are the keys of the controls that can be read and changed
func VideoControlKeys() []string {
	keys := make([]string, len(videoControlDefs))
	for i, d := range videoControlDefs {
		keys[i] = d.Key
	}
	return keys
}

func videoControlDefFor(key string) (videoControlDef, bool) {
	for _, d := range videoControlDefs {
		if d.Key == key {
			return d, true
		}
	}
	return videoControlDef{}, false
}

// the reasons of a VideoError
const (
	VideoNoCard      = "noCard"      // the card is not on the USB bus (or more than one match)
	VideoNoNode      = "noNode"      // the card has no video node right now
	VideoPermission  = "permission"  // EverHub may not open the node
	VideoGone        = "gone"        // the node disappeared during the request
	VideoBusy        = "busy"        // the driver says the node or the control is in use
	VideoInvalid     = "invalid"     // not an allowed control, or a value the control does not take
	VideoUnsupported = "unsupported" // the driver of the card does not have the control
	VideoReadOnly    = "readOnly"    // the control cannot be changed
	VideoStopped     = "stopped"     // the device is stopped
	VideoUnavailable = "unavailable" // video access is not set up
	VideoFailed      = "failed"      // anything else; Err has the system error
)

// VideoError is a request to the video node that did not work. Reason is one of the Video* constants, Node the node
// it concerns (may be empty).
type VideoError struct {
	Reason string
	Node   string
	Msg    string // detail for VideoInvalid, VideoUnsupported, VideoReadOnly, VideoFailed
	Err    error
}

func (e *VideoError) Error() string {
	node := e.Node
	if node == "" {
		node = "the video node of the card"
	}
	switch e.Reason {
	case VideoPermission:
		return fmt.Sprintf("EverHub may not open %s (group video)", node)
	case VideoNoCard:
		return "The capture card is not on the USB bus"
	case VideoNoNode:
		return "The card has no video node right now: a command to the card is running, the card restarts, or the video driver is not loaded"
	case VideoGone:
		return fmt.Sprintf("%s disappeared during the request (the card restarted or a command to the card took it over)", node)
	case VideoBusy:
		return fmt.Sprintf("%s is busy: another program holds it or the control", node)
	case VideoStopped:
		return "The device is stopped"
	case VideoUnavailable:
		return "Video access is not set up for this device"
	case VideoFailed:
		if e.Err != nil {
			return fmt.Sprintf("Video request failed (%s): %v", e.Msg, e.Err)
		}
	}
	if e.Msg != "" {
		return e.Msg
	}
	return "Video request failed: " + e.Reason
}

func (e *VideoError) Unwrap() error { return e.Err }

// videoFailure turns the error of an ioctl on the node into a VideoError
func videoFailure(node, op string, err error) *VideoError {
	e := &VideoError{Reason: VideoFailed, Node: node, Msg: op, Err: err}
	switch {
	case errors.Is(err, syscall.ENODEV), errors.Is(err, syscall.ESHUTDOWN), errors.Is(err, syscall.ENXIO):
		e.Reason = VideoGone
	case errors.Is(err, syscall.EBUSY):
		e.Reason = VideoBusy
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		e.Reason = VideoPermission
	}
	return e
}

// ---- finding the node -----------------------------------------------------------------------------------------------

// videoNodeInfo is a video4linux device below the card
type videoNodeInfo struct {
	Name   string // video2
	Path   string // /dev/video2
	SysDir string // /sys/class/video4linux/video2
	Number int
}

// videoNodes lists the video4linux devices of the card in sysfs, lowest number first: the USB device with the id
// 07ca:2553 and the card's serial (the one card in the system when the serial is empty), and what hangs below it.
// Devices of other vendors, other cards and other serial numbers are not in the list.
func (l *sysfsLocator) videoNodes() ([]videoNodeInfo, error) {
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return nil, &VideoError{Reason: VideoNoCard, Err: err}
	}
	var found []string
	for _, e := range entries {
		dir := filepath.Join(l.root, e.Name())
		vid, err1 := readAttr(dir, "idVendor")
		pid, err2 := readAttr(dir, "idProduct")
		if err1 != nil || err2 != nil || !strings.EqualFold(vid, "07ca") || !strings.EqualFold(pid, "2553") {
			continue
		}
		if l.serial != "" {
			if serial, _ := readAttr(dir, "serial"); serial != l.serial {
				continue
			}
		}
		found = append(found, e.Name())
	}
	if len(found) != 1 {
		return nil, &VideoError{Reason: VideoNoCard, Err: fmt.Errorf("found %d", len(found))}
	}
	device, err := filepath.EvalSymlinks(filepath.Join(l.root, found[0]))
	if err != nil {
		return nil, &VideoError{Reason: VideoNoCard, Err: err}
	}
	links, _ := filepath.Glob(filepath.Join(l.videoRoot, "video*"))
	var nodes []videoNodeInfo
	for _, link := range links {
		resolved, err := filepath.EvalSymlinks(link)
		if err != nil || !strings.HasPrefix(resolved, device+string(filepath.Separator)) {
			continue
		}
		name := filepath.Base(link)
		number, err := strconv.Atoi(strings.TrimPrefix(name, "video"))
		if err != nil {
			continue
		}
		nodes = append(nodes, videoNodeInfo{Name: name, Path: filepath.Join(l.devNodes, name), SysDir: link, Number: number})
	}
	sort.Slice(nodes, func(a, b int) bool { return nodes[a].Number < nodes[b].Number })
	return nodes, nil
}

// v4l2Video is the real VideoSource: the video node of one card
type v4l2Video struct {
	loc *sysfsLocator
	sys v4l2Sys
	mu  sync.Mutex // one request at a time
}

// newV4l2Video returns the video access of the card with this USB serial number (empty: the one card in the system)
func newV4l2Video(serial string) *v4l2Video {
	return &v4l2Video{loc: newSysfsLocator(serial), sys: realV4l2Sys()}
}

// sameNode tells that the opened node is the one sysfs lists: a node that was re-created for another device since sysfs
// was read (the card re-enumerates) must not be used
func (v *v4l2Video) sameNode(n *v4l2Node, info videoNodeInfo) bool {
	major, minor, err := v.sys.rdev(n.fd)
	if err != nil {
		return false
	}
	want, err := readAttr(info.SysDir, "dev")
	return err == nil && want == strconv.Itoa(int(major))+":"+strconv.Itoa(int(minor))
}

// openCapture opens the video capture node of the card: the first node below the card whose capabilities say video
// capture. The caller closes it.
func (v *v4l2Video) openCapture() (*v4l2Node, v4l2Capability, error) {
	nodes, err := v.loc.videoNodes()
	if err != nil {
		return nil, v4l2Capability{}, err
	}
	var denied, failed *VideoError
	for _, info := range nodes {
		fd, err := v.sys.open(info.Path)
		if err != nil {
			switch {
			case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
				if denied == nil {
					denied = &VideoError{Reason: VideoPermission, Node: info.Path, Err: err}
				}
			case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ENODEV), errors.Is(err, syscall.ENXIO):
				// sysfs has it, /dev has not (yet) or any more
			default:
				if failed == nil {
					failed = &VideoError{Reason: VideoFailed, Node: info.Path, Msg: "open", Err: err}
				}
			}
			continue
		}
		node := &v4l2Node{sys: v.sys, fd: fd, path: info.Path}
		if !v.sameNode(node, info) {
			node.close()
			continue
		}
		capability, err := node.queryCap()
		if err != nil {
			node.close()
			if failed == nil {
				failed = videoFailure(info.Path, "query the capabilities", err)
			}
			continue
		}
		if !capability.isCapture() {
			node.close() // the metadata node
			continue
		}
		return node, capability, nil
	}
	switch {
	case denied != nil:
		return nil, v4l2Capability{}, denied
	case failed != nil:
		return nil, v4l2Capability{}, failed
	}
	return nil, v4l2Capability{}, &VideoError{Reason: VideoNoNode}
}

// Info reads the formats and the image controls of the video node (VideoSource)
func (v *v4l2Video) Info() (*VideoInfo, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	node, capability, err := v.openCapture()
	if err != nil {
		return nil, err
	}
	defer node.close()
	formats, err := node.enumFormats()
	if err != nil {
		return nil, videoFailure(node.path, "list the formats", err)
	}
	controls, err := node.readControls()
	if err != nil {
		return nil, err
	}
	current, _ := node.captureFormat()
	return &VideoInfo{Node: node.path, Card: cString(capability.Card[:]), Formats: formats, Controls: controls, Current: current}, nil
}

// readControls reads the allow-listed image controls the driver has. A control the driver does not have, or has disabled,
// is left out. An error that says the node or the access is gone fails the request; a control that fails otherwise is
// left out and logged.
func (n *v4l2Node) readControls() ([]VideoControl, error) {
	controls := []VideoControl{}
	for _, def := range videoControlDefs {
		c, err := n.readControl(def)
		if err != nil {
			if f := videoFailure(n.path, "read "+def.Key, err); f.Reason != VideoFailed {
				return nil, f
			}
			logEvent("warn", logger.Fields{"error": err, "control": def.Key, "node": n.path}, "GC553G2: unable to read a video control")
			continue
		}
		if c != nil {
			controls = append(controls, *c)
		}
	}
	return controls, nil
}

// readControl reads one control; nil when the driver has not got it (or it is disabled, write-only or of another type)
func (n *v4l2Node) readControl(def videoControlDef) (*VideoControl, error) {
	q, ok, err := n.queryControl(def.ID)
	if err != nil || !ok || q.Flags&(v4l2CtrlFlagDisabled|v4l2CtrlFlagWrite) != 0 {
		return nil, err
	}
	typ, ok := controlTypeName(q.Type)
	if !ok {
		return nil, nil
	}
	c := &VideoControl{
		Key: def.Key, ID: def.ID, Type: typ, Name: cString(q.Name[:]),
		Min: int(q.Minimum), Max: int(q.Maximum), Step: int(q.Step), Default: int(q.Default),
		Inactive: q.Flags&(v4l2CtrlFlagInactive|v4l2CtrlFlagGrabbed) != 0,
		ReadOnly: q.Flags&v4l2CtrlFlagReadOnly != 0,
	}
	if typ == "menu" {
		if c.Menu, err = n.menuItems(q); err != nil {
			return nil, err
		}
	}
	if c.Value, err = n.getControl(def.ID); err != nil {
		return nil, err
	}
	return c, nil
}

// normalizeControlValue checks a value against what the control takes. An integer is clamped to the range and moved to
// the nearest step; a boolean has to be 0 or 1 and a menu one of its entries (anything else is refused, not guessed).
func normalizeControlValue(typ string, minimum, maximum, step int64, menu []VideoMenuItem, value int) (int32, error) {
	v := int64(value)
	switch typ {
	case "integer":
		v = max(minimum, min(maximum, v))
		if step > 1 {
			v = minimum + ((v-minimum+step/2)/step)*step
			if v > maximum {
				v -= step
			}
		}
	case "boolean":
		if v != 0 && v != 1 {
			return 0, &VideoError{Reason: VideoInvalid, Msg: "A switch takes 0 or 1"}
		}
	case "menu":
		found := false
		for _, m := range menu {
			found = found || int64(m.Value) == v
		}
		if !found {
			return 0, &VideoError{Reason: VideoInvalid, Msg: fmt.Sprintf("%d is not one of the entries of this menu", value)}
		}
	default:
		return 0, &VideoError{Reason: VideoUnsupported, Msg: "This kind of control is not handled"}
	}
	return int32(v), nil
}

// SetControl changes one allow-listed control and returns the value the driver reads back (VideoSource)
func (v *v4l2Video) SetControl(key string, value int) (*VideoControlResult, error) {
	def, ok := videoControlDefFor(key)
	if !ok {
		return nil, &VideoError{Reason: VideoInvalid, Msg: fmt.Sprintf("%q is not a control that can be changed", key)}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	node, _, err := v.openCapture()
	if err != nil {
		return nil, err
	}
	defer node.close()

	q, ok, err := node.queryControl(def.ID)
	if err != nil {
		return nil, videoFailure(node.path, "query "+key, err)
	}
	typ, known := controlTypeName(q.Type)
	if !ok || !known || q.Flags&(v4l2CtrlFlagDisabled|v4l2CtrlFlagWrite) != 0 {
		return nil, &VideoError{Reason: VideoUnsupported, Node: node.path, Msg: fmt.Sprintf("The video driver of the card does not offer the control %s", key)}
	}
	if q.Flags&v4l2CtrlFlagReadOnly != 0 {
		return nil, &VideoError{Reason: VideoReadOnly, Node: node.path, Msg: fmt.Sprintf("The control %s is read-only", key)}
	}
	var menu []VideoMenuItem
	if typ == "menu" {
		if menu, err = node.menuItems(q); err != nil {
			return nil, videoFailure(node.path, "list the entries of "+key, err)
		}
	}
	target, err := normalizeControlValue(typ, int64(q.Minimum), int64(q.Maximum), int64(q.Step), menu, value)
	if err != nil {
		var ve *VideoError
		if errors.As(err, &ve) {
			ve.Node = node.path
		}
		return nil, err
	}
	if err := node.setControl(def.ID, target); err != nil {
		switch {
		case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
			return nil, &VideoError{Reason: VideoReadOnly, Node: node.path, Msg: fmt.Sprintf("The control %s cannot be changed right now", key), Err: err}
		case errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ERANGE):
			return nil, &VideoError{Reason: VideoInvalid, Node: node.path, Msg: fmt.Sprintf("The video driver refused the value %d for %s", target, key), Err: err}
		}
		return nil, videoFailure(node.path, "change "+key, err)
	}
	got, err := node.getControl(def.ID)
	if err != nil {
		return nil, videoFailure(node.path, "read back "+key, err)
	}
	return &VideoControlResult{Control: key, Value: got}, nil
}

// ---- the device -----------------------------------------------------------------------------------------------------

// videoSource is the video access of the device, or an error when there is none or the device is stopped
func (d *Device) videoSource() (VideoSource, error) {
	if d.stopped() {
		return nil, &VideoError{Reason: VideoStopped}
	}
	if d.video == nil {
		return nil, &VideoError{Reason: VideoUnavailable}
	}
	return d.video, nil
}

// VideoInfo reads the capture formats and image controls of the video node. It does not touch the card's command channel
// and does not interrupt the video: no flag is needed. Errors are *VideoError.
func (d *Device) VideoInfo() (*VideoInfo, error) {
	src, err := d.videoSource()
	if err != nil {
		return nil, err
	}
	return src.Info()
}

// SetVideoControl changes an image control of the video node (one of VideoControlKeys) and returns the value read back.
// Errors are *VideoError.
func (d *Device) SetVideoControl(key string, value int) (*VideoControlResult, error) {
	src, err := d.videoSource()
	if err != nil {
		return nil, err
	}
	return src.SetControl(key, value)
}
