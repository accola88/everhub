package gc553g2

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// ---- a fake sysfs tree -----------------------------------------------------------------------------------------------

// videoTree is /sys and /dev of a machine with a capture card, built in a temporary directory the way sysfs links its
// entries: /sys/bus/usb/devices/<port> and /sys/class/video4linux/<node> are symlinks into /sys/devices
type videoTree struct {
	t    *testing.T
	root string
	loc  *sysfsLocator
}

func newVideoTree(t *testing.T, serial string) *videoTree {
	t.Helper()
	root := t.TempDir()
	vt := &videoTree{t: t, root: root, loc: &sysfsLocator{
		root: filepath.Join(root, "sys/bus/usb/devices"), videoRoot: filepath.Join(root, "sys/class/video4linux"),
		devRoot: filepath.Join(root, "dev/bus/usb"), devNodes: filepath.Join(root, "dev"), serial: serial,
	}}
	for _, d := range []string{vt.loc.root, vt.loc.videoRoot, vt.loc.devNodes} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return vt
}

func (vt *videoTree) write(dir, name, value string) {
	vt.t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		vt.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(value+"\n"), 0o644); err != nil {
		vt.t.Fatal(err)
	}
}

// usb adds a USB device (port 1-4 ...) and returns where its real directory is
func (vt *videoTree) usb(port, vendor, product, serial string) string {
	vt.t.Helper()
	real := filepath.Join(vt.root, "sys/devices/pci0000:00/usb1", port)
	vt.write(real, "idVendor", vendor)
	vt.write(real, "idProduct", product)
	if serial != "" {
		vt.write(real, "serial", serial)
	}
	if err := os.Symlink(real, filepath.Join(vt.loc.root, port)); err != nil {
		vt.t.Fatal(err)
	}
	return real
}

// video adds a video4linux device below a USB device (its device number is 81:minor); the node name is videoN
func (vt *videoTree) video(usbDir, name string, minor int) {
	vt.t.Helper()
	node := filepath.Join(usbDir, filepath.Base(usbDir)+":1.0", "video4linux", name)
	vt.write(node, "dev", "81:"+strconv.Itoa(minor))
	vt.write(node, "index", "0")
	if err := os.Symlink(node, filepath.Join(vt.loc.videoRoot, name)); err != nil {
		vt.t.Fatal(err)
	}
}

// standard tree: the card (SN123) with its capture node video0 and metadata node video1, the lighting function of the
// same card (another product id), a webcam of another vendor and a second capture card of the same model
func standardTree(t *testing.T, serial string) *videoTree {
	vt := newVideoTree(t, serial)
	card := vt.usb("1-4", "07ca", "2553", "SN123")
	vt.video(card, "video0", 0)
	vt.video(card, "video1", 1)
	lighting := vt.usb("1-5", "07ca", "d553", "SN123")
	vt.video(lighting, "video6", 6) // would be taken if the product id were not checked
	webcam := vt.usb("2-1", "046d", "0825", "SN123")
	vt.video(webcam, "video2", 2)
	second := vt.usb("3-2", "07CA", "2553", "OTHER") // upper case hex digits are fine too
	vt.video(second, "video4", 4)
	vt.video(second, "video5", 5)
	return vt
}

// fake nodes for the standard tree: capture nodes have the card's controls, the others are metadata nodes
func standardNodes(vt *videoTree) []*fakeV4lNode {
	meta := func(name string, minor uint32) *fakeV4lNode {
		return &fakeV4lNode{path: filepath.Join(vt.loc.devNodes, name), major: 81, minor: minor, card: "Live Gamer Ultra 2.1", caps: 0x00800000 | 0x04000000 | 0x10000000}
	}
	capture := func(name string, minor uint32) *fakeV4lNode {
		n := captureNode(filepath.Join(vt.loc.devNodes, name), 81, minor)
		return n
	}
	return []*fakeV4lNode{
		capture("video0", 0), meta("video1", 1), capture("video2", 2), capture("video4", 4), meta("video5", 5), capture("video6", 6),
	}
}

func videoOver(vt *videoTree, nodes ...*fakeV4lNode) (*v4l2Video, *fakeV4l) {
	f := newFakeV4l(vt.t, nodes...)
	return &v4l2Video{loc: vt.loc, sys: f.sys()}, f
}

func wantVideoError(t *testing.T, err error, reason string) *VideoError {
	t.Helper()
	var ve *VideoError
	if !errors.As(err, &ve) {
		t.Fatalf("error %v is no *VideoError", err)
	}
	if ve.Reason != reason {
		t.Fatalf("reason %q (%v), want %q", ve.Reason, err, reason)
	}
	if ve.Error() == "" {
		t.Errorf("reason %q without a text", reason)
	}
	return ve
}

// ---- finding the node ------------------------------------------------------------------------------------------------

func TestVideoFindsTheCaptureNodeOfTheCard(t *testing.T) {
	vt := standardTree(t, "SN123")
	v, f := videoOver(vt, standardNodes(vt)...)
	info, err := v.Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Node != filepath.Join(vt.loc.devNodes, "video0") || info.Card != "Live Gamer Ultra 2.1" {
		t.Fatalf("node %q card %q", info.Node, info.Card)
	}
	// only the capture node of this card was opened: not the metadata node, not the nodes of other devices
	if want := []string{info.Node}; !reflect.DeepEqual(f.opened, want) {
		t.Errorf("opened %v", f.opened)
	}
	if f.openCount() != 0 {
		t.Errorf("%d descriptors left open", f.openCount())
	}
}

// uvcvideo creates the capture node first, but nothing in the code relies on it: the capabilities decide
func TestVideoSkipsTheMetadataNode(t *testing.T) {
	vt := newVideoTree(t, "SN123")
	card := vt.usb("1-4", "07ca", "2553", "SN123")
	vt.video(card, "video10", 10)
	vt.video(card, "video9", 9)
	meta := &fakeV4lNode{path: filepath.Join(vt.loc.devNodes, "video9"), major: 81, minor: 9, card: "x", caps: 0x00800000 | 0x04000000}
	capture := captureNode(filepath.Join(vt.loc.devNodes, "video10"), 81, 10)
	v, f := videoOver(vt, meta, capture)
	info, err := v.Info()
	if err != nil {
		t.Fatal(err)
	}
	// video9 comes before video10 (numbers, not text), is the metadata node and is closed again
	if info.Node != capture.path || !reflect.DeepEqual(f.opened, []string{meta.path, capture.path}) || f.openCount() != 0 {
		t.Fatalf("node %q opened %v open %d", info.Node, f.opened, f.openCount())
	}
	// a driver without device_caps: the capabilities of the device are all there is
	meta.noDevCaps = true
	capture.noDevCaps = true
	capture.caps = v4l2CapVideoCapture
	if info, err = v.Info(); err != nil || info.Node != capture.path {
		t.Fatalf("%v %v", info, err)
	}
}

func TestVideoSerialMustMatch(t *testing.T) {
	// the second card of the same model has its own node
	vt := standardTree(t, "OTHER")
	v, _ := videoOver(vt, standardNodes(vt)...)
	if info, err := v.Info(); err != nil || info.Node != filepath.Join(vt.loc.devNodes, "video4") {
		t.Fatalf("%v %v", info, err)
	}
	// a serial that no card has
	vt = standardTree(t, "NOSUCH")
	v, f := videoOver(vt, standardNodes(vt)...)
	_, err := v.Info()
	wantVideoError(t, err, VideoNoCard)
	if len(f.opened) != 0 {
		t.Errorf("a node was opened for a card that is not there: %v", f.opened)
	}
	// no serial and two cards: not told apart, nothing is touched
	vt = standardTree(t, "")
	v, f = videoOver(vt, standardNodes(vt)...)
	_, err = v.Info()
	wantVideoError(t, err, VideoNoCard)
	if len(f.opened) != 0 {
		t.Errorf("opened %v", f.opened)
	}
	// no serial and one card
	vt = newVideoTree(t, "")
	card := vt.usb("1-4", "07ca", "2553", "")
	vt.video(card, "video0", 0)
	v, _ = videoOver(vt, captureNode(filepath.Join(vt.loc.devNodes, "video0"), 81, 0))
	if info, err := v.Info(); err != nil || info.Node != filepath.Join(vt.loc.devNodes, "video0") {
		t.Fatalf("%v %v", info, err)
	}
	// no USB tree at all
	vt = newVideoTree(t, "SN123")
	if err := os.RemoveAll(vt.loc.root); err != nil {
		t.Fatal(err)
	}
	v, _ = videoOver(vt)
	_, err = v.Info()
	wantVideoError(t, err, VideoNoCard)
}

// the driver's own command session has taken the card from uvcvideo: the USB device is there, its nodes are not
func TestVideoNoNode(t *testing.T) {
	vt := newVideoTree(t, "SN123")
	vt.usb("1-4", "07ca", "2553", "SN123")
	v, f := videoOver(vt)
	_, err := v.Info()
	ve := wantVideoError(t, err, VideoNoNode)
	if !strings.Contains(ve.Error(), "no video node") {
		t.Errorf("text %q", ve.Error())
	}
	if _, err = v.SetControl("brightness", 1); err == nil {
		t.Error("set without a node worked")
	}
	wantVideoError(t, err, VideoNoNode)
	if len(f.opened) != 0 {
		t.Errorf("opened %v", f.opened)
	}
	// sysfs still lists the node, /dev has not got it (any more)
	vt = standardTree(t, "SN123")
	v, f = videoOver(vt) // no node answers
	_, err = v.Info()
	wantVideoError(t, err, VideoNoNode)
	if len(f.opened) != 2 {
		t.Errorf("the two nodes of the card should have been tried: %v", f.opened)
	}
}

func TestVideoPermissionIsAClearError(t *testing.T) {
	vt := standardTree(t, "SN123")
	nodes := standardNodes(vt)
	for _, n := range nodes {
		n.openErr = syscall.EACCES
	}
	v, f := videoOver(vt, nodes...)
	for name, call := range map[string]func() error{
		"info": func() error { _, err := v.Info(); return err },
		"set":  func() error { _, err := v.SetControl("brightness", 1); return err },
	} {
		err := call()
		ve := wantVideoError(t, err, VideoPermission)
		node := filepath.Join(vt.loc.devNodes, "video0")
		if ve.Node != node || ve.Error() != "EverHub may not open "+node+" (group video)" {
			t.Errorf("%s: node %q text %q", name, ve.Node, ve.Error())
		}
		if !errors.Is(err, syscall.EACCES) {
			t.Errorf("%s: the system error is not visible", name)
		}
	}
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
	// the capture node is readable but the metadata node is not: the capture node is used
	nodes[0].openErr = nil
	nodes[1].openErr = syscall.EACCES
	if _, err := v.Info(); err != nil {
		t.Fatal(err)
	}
	// any other failure of open is a failure with its system error
	nodes[0].openErr = syscall.EMFILE
	nodes[1].openErr = nil
	_, err := v.Info()
	ve := wantVideoError(t, err, VideoFailed)
	if !errors.Is(err, syscall.EMFILE) || !strings.Contains(ve.Error(), "open") {
		t.Errorf("%v", ve)
	}
}

// a node that was created for another device since sysfs was read is not used
func TestVideoRefusesANodeThatChanged(t *testing.T) {
	vt := standardTree(t, "SN123")
	nodes := standardNodes(vt)
	nodes[0].minor = 40 // sysfs says 81:0
	v, f := videoOver(vt, nodes...)
	_, err := v.Info()
	wantVideoError(t, err, VideoNoNode)
	if f.openCount() != 0 || nodes[0].queryCaps != 0 {
		t.Errorf("a node of another device was queried: %d queries, %d open", nodes[0].queryCaps, f.openCount())
	}
	// sysfs has no device number for it: unknown, not used
	nodes[0].minor = 0
	if err := os.Remove(filepath.Join(vt.loc.videoRoot, "video0", "dev")); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Info(); err == nil {
		t.Error("a node without a device number in sysfs was used")
	}
}

func TestVideoNodeGone(t *testing.T) {
	vt := standardTree(t, "SN123")
	nodes := standardNodes(vt)
	nodes[0].failOn = map[uintptr]error{vidiocQueryCap: syscall.ENODEV}
	v, f := videoOver(vt, nodes...)
	_, err := v.Info()
	wantVideoError(t, err, VideoGone)
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
	// it vanishes later in the request
	nodes[0].failOn = map[uintptr]error{vidiocEnumFmt: syscall.ENODEV}
	_, err = v.Info()
	wantVideoError(t, err, VideoGone)
	nodes[0].failOn = map[uintptr]error{vidiocGCtrl: syscall.ENODEV}
	_, err = v.Info()
	wantVideoError(t, err, VideoGone)
	nodes[0].failOn = map[uintptr]error{vidiocSCtrl: syscall.ENODEV}
	_, err = v.SetControl("brightness", 5)
	wantVideoError(t, err, VideoGone)
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
}

// ---- formats and controls --------------------------------------------------------------------------------------------

func menuCtrl(id uint32, name string, min, max, def, value int32, entries map[uint32]string) *fakeCtrl {
	return &fakeCtrl{
		q:    v4l2QueryCtrl{ID: id, Type: v4l2CtrlTypeMenu, Name: name32(name), Minimum: min, Maximum: max, Step: 1, Default: def},
		menu: entries, value: value,
	}
}

func boolCtrl(id uint32, name string, def, value int32) *fakeCtrl {
	return &fakeCtrl{q: v4l2QueryCtrl{ID: id, Type: v4l2CtrlTypeBoolean, Name: name32(name), Minimum: 0, Maximum: 1, Step: 1, Default: def}, value: value}
}

// the controls of a UVC card, with everything the allow-list has to keep out or let through
func richNode(path string) *fakeV4lNode {
	n := captureNode(path, 81, 0)
	n.ctrls = map[uint32]*fakeCtrl{
		0x00980900: intCtrl(0x00980900, "Brightness", -64, 64, 1, 0, 3),
		0x00980901: intCtrl(0x00980901, "Contrast", 0, 64, 1, 32, 20),
		0x00980902: intCtrl(0x00980902, "Saturation", 0, 128, 1, 64, 70),
		// hue (0x00980903) is not there
		0x0098090c: boolCtrl(0x0098090c, "White Balance Temperature, Auto", 1, 1),
		0x00980910: intCtrl(0x00980910, "Gamma", 72, 500, 1, 100, 110),
		0x00980918: menuCtrl(0x00980918, "Power Line Frequency", 0, 3, 2, 2, map[uint32]string{0: "Disabled", 1: "50 Hz", 2: "60 Hz"}), // 3 is a hole
		0x0098091a: intCtrl(0x0098091a, "White Balance Temperature", 2800, 6500, 10, 4600, 4600),
		0x0098091b: intCtrl(0x0098091b, "Sharpness", 0, 14, 1, 3, 3),
		// not on the allow-list: never asked about
		0x00980911: intCtrl(0x00980911, "Exposure", 0, 100, 1, 50, 50),
		0x00980914: boolCtrl(0x00980914, "Horizontal Flip", 0, 0),
		0x009a0901: menuCtrl(0x009a0901, "Auto Exposure", 0, 3, 3, 3, map[uint32]string{0: "Auto", 1: "Manual"}),
	}
	n.ctrls[0x0098091a].q.Flags = v4l2CtrlFlagInactive // white balance is automatic
	n.ctrls[0x0098091b].q.Flags = v4l2CtrlFlagReadOnly
	return n
}

func TestVideoInfoControlsAllowListAndMenus(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	// more cases: disabled, write-only, a button, a driver error on one control
	node.ctrls[0x00980910].q.Flags = v4l2CtrlFlagWrite
	node.ctrls[0x0098091c] = &fakeCtrl{q: v4l2QueryCtrl{ID: 0x0098091c, Type: 4 /* button */, Name: name32("Backlight Compensation"), Maximum: 1, Step: 1}}
	node.ctrls[0x00980901].getErr = syscall.EIO // this one is left out, the others stay
	v, f := videoOver(vt, node)
	info, err := v.Info()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	by := map[string]VideoControl{}
	for _, c := range info.Controls {
		keys = append(keys, c.Key)
		by[c.Key] = c
	}
	// the order of the allow-list; hue is not there, gamma is write only, contrast failed, backlight is a button
	if want := []string{"brightness", "saturation", "white_balance_automatic", "power_line_frequency", "white_balance_temperature", "sharpness"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("controls %v, want %v", keys, want)
	}
	for id := range f.ctrlIDs {
		if _, ok := map[uint32]bool{0x00980900: true, 0x00980901: true, 0x00980902: true, 0x00980903: true, 0x0098090c: true, 0x00980910: true,
			0x00980918: true, 0x0098091a: true, 0x0098091b: true, 0x0098091c: true}[id]; !ok {
			t.Errorf("the control %#x is not on the allow-list but the driver was asked about it", id)
		}
	}
	if c := by["brightness"]; c.ID != 0x00980900 || c.Type != "integer" || c.Name != "Brightness" || c.Min != -64 || c.Max != 64 || c.Step != 1 || c.Default != 0 || c.Value != 3 || c.Inactive || c.ReadOnly || c.Menu != nil {
		t.Errorf("brightness %+v", c)
	}
	if c := by["white_balance_automatic"]; c.Type != "boolean" || c.Min != 0 || c.Max != 1 || c.Value != 1 || c.Default != 1 {
		t.Errorf("white balance automatic %+v", c)
	}
	// the menu lists the entries the driver has (the hole at 3 is skipped); value and default are menu values
	menu := by["power_line_frequency"]
	if menu.Type != "menu" || menu.Value != 2 || menu.Default != 2 || !reflect.DeepEqual(menu.Menu, []VideoMenuItem{{0, "Disabled"}, {1, "50 Hz"}, {2, "60 Hz"}}) {
		t.Errorf("menu %+v", menu)
	}
	if c := by["white_balance_temperature"]; !c.Inactive || c.ReadOnly || c.Step != 10 || c.Value != 4600 {
		t.Errorf("white balance temperature %+v", c)
	}
	if c := by["sharpness"]; !c.ReadOnly || c.Inactive {
		t.Errorf("sharpness %+v", c)
	}
	// nothing but the eight queries was sent: no streaming, no format, no buffers
	allowed := map[uintptr]bool{vidiocQueryCap: true, vidiocEnumFmt: true, vidiocEnumFrameSizes: true, vidiocEnumFrameIntervals: true,
		vidiocQueryCtrl: true, vidiocQueryMenu: true, vidiocGCtrl: true, vidiocSCtrl: true, vidiocGFmt: true, vidiocGParm: true}
	for req := range f.requests {
		if !allowed[req] {
			t.Errorf("request %#x", req)
		}
	}
	if f.requests[vidiocSCtrl] != 0 {
		t.Error("reading the controls wrote one")
	}
}

func TestVideoInfoDisabledControlsAreLeftOut(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	node.ctrls[0x00980900].q.Flags = v4l2CtrlFlagDisabled
	node.ctrls[0x00980902].q.Flags = v4l2CtrlFlagGrabbed // grabbed: shown as not applicable
	v, _ := videoOver(vt, node)
	info, err := v.Info()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range info.Controls {
		if c.Key == "brightness" {
			t.Error("a disabled control is listed")
		}
		if c.Key == "saturation" && !c.Inactive {
			t.Error("a grabbed control is not marked")
		}
	}
	// a controls-free driver: an empty list, not null
	node.ctrls = map[uint32]*fakeCtrl{}
	info, err = v.Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Controls == nil || len(info.Controls) != 0 {
		t.Fatalf("%+v", info.Controls)
	}
}

// the JSON the UI relies on
func TestVideoInfoJSONShape(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	v, _ := videoOver(vt, node)
	info, err := v.Info()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	keys := func(m map[string]json.RawMessage) []string {
		var k []string
		for key := range m {
			k = append(k, key)
		}
		return sortedStrings(k)
	}
	if got := keys(top); !reflect.DeepEqual(got, []string{"card", "controls", "formats", "node"}) {
		t.Fatalf("top level %v", got)
	}
	var formats []map[string]json.RawMessage
	if err := json.Unmarshal(top["formats"], &formats); err != nil || len(formats) != 3 {
		t.Fatalf("%v %s", err, top["formats"])
	}
	if got := keys(formats[0]); !reflect.DeepEqual(got, []string{"compressed", "description", "fourcc", "sizes"}) {
		t.Errorf("format %v", got)
	}
	var sizes []map[string]json.RawMessage
	if err := json.Unmarshal(formats[0]["sizes"], &sizes); err != nil || len(sizes) == 0 {
		t.Fatal(err)
	}
	if got := keys(sizes[0]); !reflect.DeepEqual(got, []string{"fps", "height", "width"}) {
		t.Errorf("size %v (the range fields are only there for ranges)", got)
	}
	var controls []map[string]json.RawMessage
	if err := json.Unmarshal(top["controls"], &controls); err != nil || len(controls) == 0 {
		t.Fatal(err)
	}
	want := []string{"default", "id", "inactive", "key", "max", "min", "name", "readOnly", "step", "type", "value"}
	if got := keys(controls[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("control %v", got)
	}
	for _, c := range controls {
		if string(c["key"]) == `"power_line_frequency"` {
			var menu []map[string]interface{}
			if err := json.Unmarshal(c["menu"], &menu); err != nil || len(menu) != 3 || menu[1]["value"] != float64(1) || menu[1]["name"] != "50 Hz" {
				t.Errorf("menu %s", c["menu"])
			}
		}
	}
	// a card without any format still answers with lists
	node.formats = nil
	info, _ = v.Info()
	raw, _ = json.Marshal(info)
	if !strings.Contains(string(raw), `"formats":[]`) {
		t.Errorf("%s", raw)
	}
}

func sortedStrings(s []string) []string {
	for i := range s {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
	return s
}

// ---- setting a control -----------------------------------------------------------------------------------------------

func TestNormalizeControlValue(t *testing.T) {
	menu := []VideoMenuItem{{0, "Disabled"}, {1, "50 Hz"}, {2, "60 Hz"}}
	for _, c := range []struct {
		typ            string
		min, max, step int64
		menu           []VideoMenuItem
		in             int
		want           int32
		bad            bool
	}{
		{"integer", -64, 64, 1, nil, 10, 10, false},
		{"integer", -64, 64, 1, nil, 1000, 64, false},
		{"integer", -64, 64, 1, nil, -1000, -64, false},
		{"integer", -64, 64, 1, nil, math.MaxInt64, 64, false},
		{"integer", -64, 64, 1, nil, math.MinInt64, -64, false},
		{"integer", 2800, 6500, 10, nil, 4600, 4600, false},
		{"integer", 2800, 6500, 10, nil, 4603, 4600, false}, // nearest step
		{"integer", 2800, 6500, 10, nil, 4605, 4610, false},
		{"integer", 2800, 6500, 10, nil, 4607, 4610, false},
		{"integer", 2800, 6500, 10, nil, 0, 2800, false},
		{"integer", 2800, 6500, 10, nil, 99999, 6500, false},
		{"integer", 0, 10, 4, nil, 10, 8, false}, // the nearest step would be above the maximum
		{"integer", 0, 10, 4, nil, 3, 4, false},
		{"integer", 0, 255, 0, nil, 7, 7, false}, // a step of 0 is no step
		{"boolean", 0, 1, 1, nil, 0, 0, false},
		{"boolean", 0, 1, 1, nil, 1, 1, false},
		{"boolean", 0, 1, 1, nil, 2, 0, true},
		{"boolean", 0, 1, 1, nil, -1, 0, true},
		{"menu", 0, 2, 1, menu, 2, 2, false},
		{"menu", 0, 2, 1, menu, 3, 0, true},
		{"menu", 0, 2, 1, menu, -1, 0, true},
		{"menu", 0, 2, 1, nil, 0, 0, true},
		{"string", 0, 0, 0, nil, 1, 0, true},
	} {
		got, err := normalizeControlValue(c.typ, c.min, c.max, c.step, c.menu, c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%+v accepted as %d", c, got)
				continue
			}
			wantVideoErrorOneOf(t, err, VideoInvalid, VideoUnsupported)
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%+v: %d %v, want %d", c, got, err, c.want)
		}
	}
}

func wantVideoErrorOneOf(t *testing.T, err error, reasons ...string) {
	t.Helper()
	var ve *VideoError
	if !errors.As(err, &ve) {
		t.Fatalf("%v is no *VideoError", err)
	}
	for _, r := range reasons {
		if ve.Reason == r {
			return
		}
	}
	t.Fatalf("reason %q, want one of %v", ve.Reason, reasons)
}

func TestVideoSetControlClampsAndReadsBack(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	node.ctrls[0x0098091b].q.Flags = 0
	v, f := videoOver(vt, node)
	for _, c := range []struct {
		key  string
		in   int
		want int
		sent int32
	}{
		{"brightness", 10, 10, 10},
		{"brightness", 1000, 64, 64},
		{"brightness", -1000, -64, -64},
		{"white_balance_temperature", 4603, 4600, 4600},
		{"white_balance_temperature", 7000, 6500, 6500},
		{"white_balance_automatic", 0, 0, 0},
		{"white_balance_automatic", 1, 1, 1},
		{"power_line_frequency", 1, 1, 1},
		{"sharpness", 14, 14, 14},
	} {
		res, err := v.SetControl(c.key, c.in)
		if err != nil {
			t.Fatalf("%s %d: %v", c.key, c.in, err)
		}
		if res.Control != c.key || res.Value != c.want {
			t.Errorf("%s %d: %+v, want value %d", c.key, c.in, res, c.want)
		}
		def, _ := videoControlDefFor(c.key)
		sets := node.ctrls[def.ID].sets
		if got := sets[len(sets)-1]; got != c.sent {
			t.Errorf("%s %d: the driver was sent %d, want %d", c.key, c.in, got, c.sent)
		}
	}
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
	// the answer is what the driver reads back, not what was asked for
	node.ctrls[0x00980902].after = func(v int32) int32 { return v &^ 1 } // the driver rounds down to even
	res, err := v.SetControl("saturation", 71)
	if err != nil || res.Value != 70 || res.Control != "saturation" {
		t.Fatalf("%+v %v", res, err)
	}
	// the controls that are not on the allow-list were not even looked at
	for _, id := range []uint32{0x00980911, 0x00980914, 0x009a0901} {
		if len(node.ctrls[id].sets) != 0 || f.ctrlIDs[id] != 0 {
			t.Errorf("control %#x was touched", id)
		}
	}
}

func TestVideoSetControlRefusesWhatIsNotAllowed(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	v, f := videoOver(vt, node)
	for _, key := range []string{"", "exposure", "exposure_auto", "horizontal_flip", "Brightness", "brightness ", "brightness\x00", "0x00980900", "9963776", "../video0", "white_balance_temperature,auto"} {
		_, err := v.SetControl(key, 1)
		wantVideoError(t, err, VideoInvalid)
	}
	if len(f.opened) != 0 || len(f.ctrlIDs) != 0 {
		t.Fatalf("a refused request reached the node: opened %v, controls %v", f.opened, f.ctrlIDs)
	}
}

func TestVideoSetControlRefusesBadValues(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	v, f := videoOver(vt, node)
	for key, values := range map[string][]int{
		"white_balance_automatic": {2, -1, 255},
		"power_line_frequency":    {3, 4, -1, 1000}, // 3 is a hole in the menu
	} {
		for _, value := range values {
			_, err := v.SetControl(key, value)
			ve := wantVideoError(t, err, VideoInvalid)
			if ve.Node == "" {
				t.Errorf("%s %d: no node in the error", key, value)
			}
		}
	}
	if f.requests[vidiocSCtrl] != 0 {
		t.Fatalf("a refused value was written: %d", f.requests[vidiocSCtrl])
	}
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
}

func TestVideoSetControlDriverAnswers(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	node.ctrls[0x00980903] = intCtrl(0x00980903, "Hue", -40, 40, 1, 0, 0)
	node.ctrls[0x00980903].q.Flags = v4l2CtrlFlagDisabled
	v, f := videoOver(vt, node)

	// read-only: refused before anything is written
	_, err := v.SetControl("sharpness", 5)
	wantVideoError(t, err, VideoReadOnly)
	// disabled or not there: the driver does not offer it
	_, err = v.SetControl("hue", 5)
	wantVideoError(t, err, VideoUnsupported)
	_, err = v.SetControl("backlight_compensation", 1)
	ve := wantVideoError(t, err, VideoUnsupported)
	if !strings.Contains(ve.Error(), "backlight_compensation") {
		t.Errorf("%q", ve.Error())
	}
	if f.requests[vidiocSCtrl] != 0 {
		t.Fatal("something was written")
	}
	// errors of the write
	for _, c := range []struct {
		err    error
		reason string
	}{
		{syscall.EACCES, VideoReadOnly}, {syscall.EBUSY, VideoBusy}, {syscall.EINVAL, VideoInvalid}, {syscall.ERANGE, VideoInvalid},
		{syscall.ENODEV, VideoGone}, {syscall.EIO, VideoFailed}, {syscall.EPERM, VideoReadOnly},
	} {
		node.ctrls[0x00980900].setErr = c.err
		_, err := v.SetControl("brightness", 5)
		wantVideoError(t, err, c.reason)
		if !errors.Is(err, c.err) {
			t.Errorf("%v: the system error is lost: %v", c.err, err)
		}
	}
	node.ctrls[0x00980900].setErr = nil
	// the read back fails
	node.ctrls[0x00980900].getErr = syscall.EIO
	_, err = v.SetControl("brightness", 5)
	ve = wantVideoError(t, err, VideoFailed)
	if !strings.Contains(ve.Error(), "read back") {
		t.Errorf("%q", ve.Error())
	}
	if f.openCount() != 0 {
		t.Errorf("%d descriptors", f.openCount())
	}
}

func TestVideoErrorTexts(t *testing.T) {
	if got := (&VideoError{Reason: VideoPermission, Node: "/dev/video0"}).Error(); got != "EverHub may not open /dev/video0 (group video)" {
		t.Errorf("%q", got)
	}
	if got := (&VideoError{Reason: VideoPermission}).Error(); !strings.Contains(got, "(group video)") {
		t.Errorf("%q", got)
	}
	for _, r := range []string{VideoNoCard, VideoNoNode, VideoPermission, VideoGone, VideoBusy, VideoInvalid, VideoUnsupported, VideoReadOnly, VideoStopped, VideoUnavailable, VideoFailed, "other"} {
		if (&VideoError{Reason: r}).Error() == "" {
			t.Errorf("%s: empty text", r)
		}
	}
	inner := errors.New("boom")
	if err := (&VideoError{Reason: VideoFailed, Msg: "open", Err: inner}); !errors.Is(err, inner) || !strings.Contains(err.Error(), "boom") {
		t.Errorf("%v", err)
	}
}

// requests of several callers do not interleave, and the real access has no state that a race could touch
func TestVideoRequestsAreSerialized(t *testing.T) {
	vt := standardTree(t, "SN123")
	node := richNode(filepath.Join(vt.loc.devNodes, "video0"))
	v, _ := videoOver(vt, node)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				if _, err := v.Info(); err != nil {
					t.Error(err)
				}
			} else if _, err := v.SetControl("brightness", i); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
}

// ---- the device ------------------------------------------------------------------------------------------------------

type fakeVideoSource struct {
	infoCalls int
	setKey    string
	setValue  int
	err       error
}

func (f *fakeVideoSource) Info() (*VideoInfo, error) {
	f.infoCalls++
	if f.err != nil {
		return nil, f.err
	}
	return &VideoInfo{Node: "/dev/video0", Formats: []VideoFormat{}, Controls: []VideoControl{}}, nil
}

func (f *fakeVideoSource) SetControl(key string, value int) (*VideoControlResult, error) {
	f.setKey, f.setValue = key, value
	if f.err != nil {
		return nil, f.err
	}
	return &VideoControlResult{Control: key, Value: value}, nil
}

func TestDeviceVideo(t *testing.T) {
	d := newDevice("SN123", nil)
	// no video access set up
	_, err := d.VideoInfo()
	wantVideoError(t, err, VideoUnavailable)
	_, err = d.SetVideoControl("brightness", 1)
	wantVideoError(t, err, VideoUnavailable)

	src := &fakeVideoSource{}
	d.video = src
	info, err := d.VideoInfo()
	if err != nil || info.Node != "/dev/video0" {
		t.Fatalf("%+v %v", info, err)
	}
	res, err := d.SetVideoControl("contrast", 40)
	if err != nil || res.Control != "contrast" || res.Value != 40 || src.setKey != "contrast" {
		t.Fatalf("%+v %v", res, err)
	}
	// errors come through as they are
	src.err = &VideoError{Reason: VideoPermission, Node: "/dev/video0"}
	_, err = d.VideoInfo()
	wantVideoError(t, err, VideoPermission)

	// neither the lighting nor the command channel is involved: no command is counted, the card is not busy
	if d.Busy || d.Last != nil || d.Capture != nil {
		t.Errorf("the card state changed: busy %v last %v capture %v", d.Busy, d.Last, d.Capture)
	}

	// a stopped device does not touch the node any more
	d.Stop()
	calls := src.infoCalls
	src.err = nil
	_, err = d.VideoInfo()
	wantVideoError(t, err, VideoStopped)
	_, err = d.SetVideoControl("contrast", 1)
	wantVideoError(t, err, VideoStopped)
	if src.infoCalls != calls {
		t.Error("a stopped device read the video node")
	}
}

// a command session of the driver can hold the card while a video request comes: the video request does not wait for it
// and does not take the command lock
func TestDeviceVideoDoesNotWaitForCommands(t *testing.T) {
	d := newDevice("SN123", nil)
	d.video = &fakeVideoSource{}
	d.cmd.Lock()
	defer d.cmd.Unlock()
	done := make(chan error, 1)
	go func() { _, err := d.VideoInfo(); done <- err }()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// the device JSON the pages know does not change: the video access is not part of it
func TestDeviceJSONHasNoVideoField(t *testing.T) {
	d := newDevice("SN123", nil)
	d.video = &fakeVideoSource{}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for key := range fields {
		if strings.EqualFold(key, "video") || strings.EqualFold(key, "videoSource") {
			t.Errorf("the device JSON has the field %q", key)
		}
	}
}

func TestVideoControlKeys(t *testing.T) {
	keys := VideoControlKeys()
	if len(keys) != 10 || keys[0] != "brightness" {
		t.Fatalf("%v", keys)
	}
	keys[0] = "changed" // a copy
	if VideoControlKeys()[0] != "brightness" {
		t.Error("the allow-list can be changed from outside")
	}
}
