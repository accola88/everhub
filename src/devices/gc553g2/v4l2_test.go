package gc553g2

import (
	"fmt"
	"reflect"
	"syscall"
	"testing"
	"unsafe"
)

// ---- a fake kernel ---------------------------------------------------------------------------------------------------
// No test opens a real video node: v4l2Sys is replaced by this fake, which answers the V4L2 ioctls from tables and
// refuses every request that is not one of the eight the code is allowed to make.

type fakeCtrl struct {
	q      v4l2QueryCtrl
	menu   map[uint32]string // index -> name; an index that is not in it answers EINVAL
	value  int32
	getErr error
	setErr error
	sets   []int32
	after  func(int32) int32 // what the driver makes of a written value (rounding)
}

type fakeFormat struct {
	fourcc string
	desc   string
	flags  uint32
	sizes  []fakeSize
	// range of sizes (stepwise or continuous) instead of a list: type and the six words of the union
	rangeType uint32
	rangeVals [6]uint32
	rangeIvl  *fakeIvalRange
}

type fakeSize struct {
	w, h      uint32
	intervals [][2]uint32 // numerator, denominator
	ivlRange  *fakeIvalRange
}

type fakeIvalRange struct {
	typ  uint32
	vals [6]uint32 // min, max, step as fractions
}

type fakeV4lNode struct {
	path      string
	major     uint32
	minor     uint32
	openErr   error
	card      string
	caps      uint32 // device_caps
	formats   []fakeFormat
	ctrls     map[uint32]*fakeCtrl
	failOn    map[uintptr]error // request -> error
	queryCaps int               // how often the node was asked what it can do
	noDevCaps bool              // the driver does not set V4L2_CAP_DEVICE_CAPS
	format    v4l2Format
	rate      v4l2StreamParm
}

type fakeV4l struct {
	t        *testing.T
	nodes    map[string]*fakeV4lNode
	fds      map[int]*fakeV4lNode
	next     int
	opened   []string
	closed   []int
	requests map[uintptr]int
	ctrlIDs  map[uint32]int // control ids that were asked about (queried, read or written)
}

func newFakeV4l(t *testing.T, nodes ...*fakeV4lNode) *fakeV4l {
	f := &fakeV4l{t: t, nodes: map[string]*fakeV4lNode{}, fds: map[int]*fakeV4lNode{}, next: 100, requests: map[uintptr]int{}, ctrlIDs: map[uint32]int{}}
	for _, n := range nodes {
		f.nodes[n.path] = n
	}
	return f
}

func pixel(s string) uint32 {
	b := []byte(s + "    ")
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func name32(s string) (out [32]byte) {
	copy(out[:], s)
	return
}

func (f *fakeV4l) sys() v4l2Sys {
	return v4l2Sys{
		open: func(path string) (int, error) {
			f.opened = append(f.opened, path)
			n := f.nodes[path]
			if n == nil {
				return -1, syscall.ENOENT
			}
			if n.openErr != nil {
				return -1, n.openErr
			}
			f.next++
			f.fds[f.next] = n
			return f.next, nil
		},
		close: func(fd int) error {
			f.closed = append(f.closed, fd)
			delete(f.fds, fd)
			return nil
		},
		ioctl: f.ioctl,
		rdev: func(fd int) (uint32, uint32, error) {
			n := f.fds[fd]
			if n == nil {
				return 0, 0, syscall.EBADF
			}
			return n.major, n.minor, nil
		},
	}
}

func (f *fakeV4l) openCount() int {
	n := 0
	for range f.fds {
		n++
	}
	return n
}

func (f *fakeV4l) ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	n := f.fds[fd]
	if n == nil {
		return syscall.EBADF
	}
	f.requests[req]++
	if err := n.failOn[req]; err != nil {
		return err
	}
	switch req {
	case vidiocQueryCap:
		c := (*v4l2Capability)(arg)
		n.queryCaps++
		copy(c.Driver[:], "uvcvideo")
		copy(c.Card[:], n.card)
		if n.noDevCaps {
			c.Capabilities = n.caps // an old driver: the capabilities of the node are all there is
			break
		}
		// the whole device (uvcvideo) can capture video and metadata, whichever node this is: only device_caps tell
		c.Capabilities = v4l2CapDeviceCaps | v4l2CapVideoCapture | 0x00800000
		c.DeviceCaps = n.caps
	case vidiocGFmt:
		if n.format.Pix.Width == 0 {
			return syscall.ENOTTY
		}
		*(*v4l2Format)(arg) = n.format
	case vidiocSFmt:
		n.format = *(*v4l2Format)(arg)
	case vidiocGParm:
		*(*v4l2StreamParm)(arg) = n.rate
	case vidiocSParm:
		n.rate = *(*v4l2StreamParm)(arg)
	case vidiocEnumFmt:
		d := (*v4l2FmtDesc)(arg)
		if d.Type != v4l2BufTypeVideoCapture {
			f.t.Errorf("ENUM_FMT for buffer type %d", d.Type)
		}
		if int(d.Index) >= len(n.formats) {
			return syscall.EINVAL
		}
		fm := n.formats[d.Index]
		d.Flags, d.PixelFormat = fm.flags, pixel(fm.fourcc)
		copy(d.Description[:], fm.desc)
	case vidiocEnumFrameSizes:
		e := (*v4l2FrmSizeEnum)(arg)
		fm := f.format(n, e.PixelFormat)
		if fm == nil {
			return syscall.EINVAL
		}
		if fm.rangeType != 0 {
			if e.Index != 0 {
				return syscall.EINVAL
			}
			e.Type, e.Union = fm.rangeType, fm.rangeVals
			return nil
		}
		if int(e.Index) >= len(fm.sizes) {
			return syscall.EINVAL
		}
		e.Type = v4l2FrmSizeDiscrete
		e.Union[0], e.Union[1] = fm.sizes[e.Index].w, fm.sizes[e.Index].h
	case vidiocEnumFrameIntervals:
		e := (*v4l2FrmIvalEnum)(arg)
		fm := f.format(n, e.PixelFormat)
		if fm == nil {
			return syscall.EINVAL
		}
		var size *fakeSize
		for i := range fm.sizes {
			if fm.sizes[i].w == e.Width && fm.sizes[i].h == e.Height {
				size = &fm.sizes[i]
			}
		}
		var rng *fakeIvalRange
		if size != nil {
			rng = size.ivlRange
		} else if fm.rangeType != 0 && e.Width == fm.rangeVals[1] && e.Height == fm.rangeVals[4] {
			rng = fm.rangeIvl
		} else {
			return syscall.EINVAL
		}
		if rng != nil {
			if e.Index != 0 {
				return syscall.EINVAL
			}
			e.Type, e.Union = rng.typ, rng.vals
			return nil
		}
		if size == nil || int(e.Index) >= len(size.intervals) {
			return syscall.EINVAL
		}
		e.Type = v4l2FrmIvalDiscrete
		e.Union[0], e.Union[1] = size.intervals[e.Index][0], size.intervals[e.Index][1]
	case vidiocQueryCtrl:
		q := (*v4l2QueryCtrl)(arg)
		f.ctrlIDs[q.ID]++
		c := n.ctrls[q.ID]
		if c == nil {
			return syscall.EINVAL
		}
		*q = c.q
	case vidiocQueryMenu:
		m := (*v4l2QueryMenu)(arg)
		c := n.ctrls[m.ID]
		if c == nil {
			return syscall.EINVAL
		}
		name, ok := c.menu[m.Index]
		if !ok {
			return syscall.EINVAL
		}
		m.Name = name32(name)
	case vidiocGCtrl:
		c := (*v4l2Control)(arg)
		f.ctrlIDs[c.ID]++
		ctrl := n.ctrls[c.ID]
		if ctrl == nil {
			return syscall.EINVAL
		}
		if ctrl.getErr != nil {
			return ctrl.getErr
		}
		c.Value = ctrl.value
	case vidiocSCtrl:
		c := (*v4l2Control)(arg)
		f.ctrlIDs[c.ID]++
		ctrl := n.ctrls[c.ID]
		if ctrl == nil {
			return syscall.EINVAL
		}
		if ctrl.setErr != nil {
			return ctrl.setErr
		}
		ctrl.sets = append(ctrl.sets, c.Value)
		ctrl.value = c.Value
		if ctrl.after != nil {
			ctrl.value = ctrl.after(c.Value)
		}
	default:
		f.t.Errorf("request %#x is not one of the allowed V4L2 queries and controls", req)
		return syscall.ENOTTY
	}
	return nil
}

func (f *fakeV4l) format(n *fakeV4lNode, pixelFormat uint32) *fakeFormat {
	for i := range n.formats {
		if pixel(n.formats[i].fourcc) == pixelFormat {
			return &n.formats[i]
		}
	}
	return nil
}

func ivals(pairs ...uint32) [][2]uint32 {
	var out [][2]uint32
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, [2]uint32{pairs[i], pairs[i+1]})
	}
	return out
}

func intCtrl(id uint32, name string, min, max, step, def, value int32) *fakeCtrl {
	return &fakeCtrl{q: v4l2QueryCtrl{ID: id, Type: v4l2CtrlTypeInteger, Name: name32(name), Minimum: min, Maximum: max, Step: step, Default: def}, value: value}
}

// the node of a card as uvcvideo shows it: formats and controls like an UVC capture card could have them
func captureNode(path string, major, minor uint32) *fakeV4lNode {
	return &fakeV4lNode{
		path: path, major: major, minor: minor, card: "Live Gamer Ultra 2.1", caps: v4l2CapVideoCapture | 0x04000000 | 0x10000000,
		formats: []fakeFormat{
			{fourcc: "YUYV", desc: "YUYV 4:2:2", sizes: []fakeSize{
				{w: 1280, h: 720, intervals: ivals(1, 60, 1, 30)},
				{w: 3840, h: 2160, intervals: ivals(1, 30, 1, 25, 1, 24)},
				{w: 1920, h: 1080, intervals: ivals(1, 60, 1001, 60000, 1, 30)},
			}},
			{fourcc: "MJPG", desc: "Motion-JPEG", flags: v4l2FmtFlagCompressed, sizes: []fakeSize{
				{w: 3840, h: 2160, intervals: ivals(1, 60, 1, 30)},
				{w: 1920, h: 1080, intervals: ivals(1, 144, 1, 120, 1, 60)},
			}},
			{fourcc: "NV12", desc: "Y/UV 4:2:0", sizes: []fakeSize{
				{w: 640, h: 480, intervals: ivals(1, 30)},
			}},
		},
		ctrls: map[uint32]*fakeCtrl{
			0x00980900: intCtrl(0x00980900, "Brightness", -64, 64, 1, 0, 3),
			0x00980901: intCtrl(0x00980901, "Contrast", 0, 64, 1, 32, 32),
			0x00980902: intCtrl(0x00980902, "Saturation", 0, 128, 1, 64, 64),
			0x0098091a: intCtrl(0x0098091a, "White Balance Temperature", 2800, 6500, 10, 4600, 4600),
		},
	}
}

// ---- the layout of the structures ------------------------------------------------------------------------------------

// The sizes, offsets and numbers are those of <linux/videodev2.h>, taken from a C program that includes the header
// (sizeof, offsetof and the _IOR/_IOWR macros) on x86_64.
func TestV4l2StructLayout(t *testing.T) {
	for name, c := range map[string]struct{ got, want uintptr }{
		"v4l2_capability":  {unsafe.Sizeof(v4l2Capability{}), 104},
		"v4l2_fmtdesc":     {unsafe.Sizeof(v4l2FmtDesc{}), 64},
		"v4l2_frmsizeenum": {unsafe.Sizeof(v4l2FrmSizeEnum{}), 44},
		"v4l2_frmivalenum": {unsafe.Sizeof(v4l2FrmIvalEnum{}), 52},
		"v4l2_queryctrl":   {unsafe.Sizeof(v4l2QueryCtrl{}), 68},
		"v4l2_querymenu":   {unsafe.Sizeof(v4l2QueryMenu{}), 44},
		"v4l2_control":     {unsafe.Sizeof(v4l2Control{}), 8},

		"capability.bus_info":     {unsafe.Offsetof(v4l2Capability{}.BusInfo), 48},
		"capability.version":      {unsafe.Offsetof(v4l2Capability{}.Version), 80},
		"capability.capabilities": {unsafe.Offsetof(v4l2Capability{}.Capabilities), 84},
		"capability.device_caps":  {unsafe.Offsetof(v4l2Capability{}.DeviceCaps), 88},
		"fmtdesc.description":     {unsafe.Offsetof(v4l2FmtDesc{}.Description), 12},
		"fmtdesc.pixelformat":     {unsafe.Offsetof(v4l2FmtDesc{}.PixelFormat), 44},
		"frmsizeenum.union":       {unsafe.Offsetof(v4l2FrmSizeEnum{}.Union), 12},
		"frmsizeenum.reserved":    {unsafe.Offsetof(v4l2FrmSizeEnum{}.Reserved), 36},
		"frmivalenum.union":       {unsafe.Offsetof(v4l2FrmIvalEnum{}.Union), 20},
		"frmivalenum.reserved":    {unsafe.Offsetof(v4l2FrmIvalEnum{}.Reserved), 44},
		"queryctrl.name":          {unsafe.Offsetof(v4l2QueryCtrl{}.Name), 8},
		"queryctrl.minimum":       {unsafe.Offsetof(v4l2QueryCtrl{}.Minimum), 40},
		"queryctrl.flags":         {unsafe.Offsetof(v4l2QueryCtrl{}.Flags), 56},
		"querymenu.name":          {unsafe.Offsetof(v4l2QueryMenu{}.Name), 8},
		"querymenu.reserved":      {unsafe.Offsetof(v4l2QueryMenu{}.Reserved), 40},

		"VIDIOC_QUERYCAP":            {vidiocQueryCap, 0x80685600},
		"VIDIOC_ENUM_FMT":            {vidiocEnumFmt, 0xc0405602},
		"VIDIOC_ENUM_FRAMESIZES":     {vidiocEnumFrameSizes, 0xc02c564a},
		"VIDIOC_ENUM_FRAMEINTERVALS": {vidiocEnumFrameIntervals, 0xc034564b},
		"VIDIOC_QUERYCTRL":           {vidiocQueryCtrl, 0xc0445624},
		"VIDIOC_QUERYMENU":           {vidiocQueryMenu, 0xc02c5625},
		"VIDIOC_G_CTRL":              {vidiocGCtrl, 0xc008561b},
		"VIDIOC_S_CTRL":              {vidiocSCtrl, 0xc008561c},
	} {
		if c.got != c.want {
			t.Errorf("%s: %#x, the kernel header has %#x", name, c.got, c.want)
		}
	}
}

// the constants of the header that the code relies on
func TestV4l2HeaderConstants(t *testing.T) {
	for name, c := range map[string]struct{ got, want uint32 }{
		"V4L2_CAP_VIDEO_CAPTURE":    {v4l2CapVideoCapture, 0x1},
		"V4L2_CAP_DEVICE_CAPS":      {v4l2CapDeviceCaps, 0x80000000},
		"V4L2_BUF_TYPE_CAPTURE":     {v4l2BufTypeVideoCapture, 1},
		"V4L2_FMT_FLAG_COMPRESSED":  {v4l2FmtFlagCompressed, 1},
		"V4L2_FRMSIZE_TYPE_DISC":    {v4l2FrmSizeDiscrete, 1},
		"V4L2_FRMSIZE_TYPE_CONT":    {v4l2FrmSizeContinuous, 2},
		"V4L2_FRMSIZE_TYPE_STEP":    {v4l2FrmSizeStepwise, 3},
		"V4L2_FRMIVAL_TYPE_DISC":    {v4l2FrmIvalDiscrete, 1},
		"V4L2_FRMIVAL_TYPE_CONT":    {v4l2FrmIvalContinuous, 2},
		"V4L2_FRMIVAL_TYPE_STEP":    {v4l2FrmIvalStepwise, 3},
		"V4L2_CTRL_TYPE_INTEGER":    {v4l2CtrlTypeInteger, 1},
		"V4L2_CTRL_TYPE_BOOLEAN":    {v4l2CtrlTypeBoolean, 2},
		"V4L2_CTRL_TYPE_MENU":       {v4l2CtrlTypeMenu, 3},
		"V4L2_CTRL_FLAG_DISABLED":   {v4l2CtrlFlagDisabled, 0x1},
		"V4L2_CTRL_FLAG_GRABBED":    {v4l2CtrlFlagGrabbed, 0x2},
		"V4L2_CTRL_FLAG_READ_ONLY":  {v4l2CtrlFlagReadOnly, 0x4},
		"V4L2_CTRL_FLAG_INACTIVE":   {v4l2CtrlFlagInactive, 0x10},
		"V4L2_CTRL_FLAG_WRITE_ONLY": {v4l2CtrlFlagWrite, 0x40},
		"V4L2_PIX_FMT_BE":           {v4l2PixFmtBigEndian, 0x80000000},
	} {
		if c.got != c.want {
			t.Errorf("%s: %#x, the kernel header has %#x", name, c.got, c.want)
		}
	}
	// the control ids of the allow-list: V4L2_CID_BASE is 0x00980900
	want := map[string]uint32{
		"brightness": 0x00980900, "contrast": 0x00980901, "saturation": 0x00980902, "hue": 0x00980903,
		"white_balance_automatic": 0x0098090c, "gamma": 0x00980910, "power_line_frequency": 0x00980918,
		"white_balance_temperature": 0x0098091a, "sharpness": 0x0098091b, "backlight_compensation": 0x0098091c,
	}
	if len(videoControlDefs) != len(want) {
		t.Fatalf("%d controls in the allow-list", len(videoControlDefs))
	}
	for _, d := range videoControlDefs {
		if want[d.Key] != d.ID {
			t.Errorf("%s: id %#x, the kernel header has %#x", d.Key, d.ID, want[d.Key])
		}
	}
}

func TestFourCC(t *testing.T) {
	for code, want := range map[uint32]string{
		pixel("YUYV"): "YUYV", pixel("NV12"): "NV12", pixel("MJPG"): "MJPG",
		pixel("Y16"):                        "Y16", // the trailing blank goes
		pixel("RGB3") | v4l2PixFmtBigEndian: "RGB3-BE",
	} {
		if got := fourCC(code); got != want {
			t.Errorf("%#x: %q, want %q", code, got, want)
		}
	}
	// bytes that are no printable characters are question marks
	if got := fourCC(0x00010203); got != "????" {
		t.Errorf("%q", got)
	}
}

// ---- formats ---------------------------------------------------------------------------------------------------------

func openFakeNode(t *testing.T, n *fakeV4lNode) (*v4l2Node, *fakeV4l) {
	t.Helper()
	f := newFakeV4l(t, n)
	fd, err := f.sys().open(n.path)
	if err != nil {
		t.Fatal(err)
	}
	return &v4l2Node{sys: f.sys(), fd: fd, path: n.path}, f
}

func TestEnumFormatsSortedLargestFirst(t *testing.T) {
	node, f := openFakeNode(t, captureNode("/dev/video0", 81, 0))
	formats, err := node.enumFormats()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, fm := range formats {
		got = append(got, fm.FourCC)
	}
	// 4K formats first (MJPG and YUYV tie on the area: by name), the small one last
	if want := []string{"MJPG", "YUYV", "NV12"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("formats %v, want %v", got, want)
	}
	mjpg, yuyv := formats[0], formats[1]
	if !mjpg.Compressed || yuyv.Compressed || mjpg.Description != "Motion-JPEG" {
		t.Errorf("%+v %+v", mjpg, yuyv)
	}
	// sizes largest first, the frame rates highest first; 1001/60000 is 59.94 and a repeated value only counts once
	wantYuyv := []VideoSize{
		{Width: 3840, Height: 2160, Fps: []float64{30, 25, 24}},
		{Width: 1920, Height: 1080, Fps: []float64{60, 59.94, 30}},
		{Width: 1280, Height: 720, Fps: []float64{60, 30}},
	}
	if !reflect.DeepEqual(yuyv.Sizes, wantYuyv) {
		t.Errorf("YUYV sizes %+v, want %+v", yuyv.Sizes, wantYuyv)
	}
	if !reflect.DeepEqual(mjpg.Sizes[1].Fps, []float64{144, 120, 60}) {
		t.Errorf("MJPG 1080p %v", mjpg.Sizes[1].Fps)
	}
	if f.openCount() != 1 {
		t.Errorf("%d descriptors", f.openCount())
	}
}

func TestEnumFormatsRoundsFrameRates(t *testing.T) {
	n := captureNode("/dev/video0", 81, 0)
	n.formats = []fakeFormat{{fourcc: "NV12", desc: "x", sizes: []fakeSize{
		{w: 1920, h: 1080, intervals: ivals(1001, 120000, 1001, 60000, 1001, 30000, 1001, 24000, 1, 24, 0, 5, 5, 0)},
	}}}
	node, _ := openFakeNode(t, n)
	formats, err := node.enumFormats()
	if err != nil {
		t.Fatal(err)
	}
	// 119.88, 59.94, 29.97, 23.98; 24 stays; a zero numerator or denominator is no frame rate
	if got, want := formats[0].Sizes[0].Fps, []float64{119.88, 59.94, 29.97, 24, 23.98}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

// stepwise and continuous ranges are summarised as their ends
func TestEnumFormatsRanges(t *testing.T) {
	n := captureNode("/dev/video0", 81, 0)
	n.formats = []fakeFormat{
		{ // stepwise sizes (min_w, max_w, step_w, min_h, max_h, step_h), the intervals stepwise as well (min, max, step)
			fourcc: "YUYV", desc: "stepwise", rangeType: v4l2FrmSizeStepwise,
			rangeVals: [6]uint32{320, 1920, 16, 240, 1080, 8},
			rangeIvl:  &fakeIvalRange{typ: v4l2FrmIvalStepwise, vals: [6]uint32{1, 60, 1, 5, 1, 1}},
		},
		{ // continuous sizes, a discrete list of rates is not possible there: continuous rates
			fourcc: "MJPG", desc: "continuous", rangeType: v4l2FrmSizeContinuous,
			rangeVals: [6]uint32{160, 640, 1, 120, 480, 1},
			rangeIvl:  &fakeIvalRange{typ: v4l2FrmIvalContinuous, vals: [6]uint32{1, 30, 1, 10, 1, 1}},
		},
	}
	node, _ := openFakeNode(t, n)
	formats, err := node.enumFormats()
	if err != nil {
		t.Fatal(err)
	}
	if len(formats) != 2 || formats[0].FourCC != "YUYV" {
		t.Fatalf("%+v", formats)
	}
	step := formats[0].Sizes
	if len(step) != 1 || step[0].Width != 1920 || step[0].Height != 1080 {
		t.Fatalf("stepwise sizes %+v", step)
	}
	if r := step[0].SizeRange; r == nil || *r != (VideoSizeRange{MinWidth: 320, MinHeight: 240, MaxWidth: 1920, MaxHeight: 1080, StepWidth: 16, StepHeight: 8}) {
		t.Errorf("size range %+v", r)
	}
	if r := step[0].FpsRange; r == nil || r.Max != 60 || r.Min != 5 || !reflect.DeepEqual(step[0].Fps, []float64{60, 5}) {
		t.Errorf("fps range %+v %v", r, step[0].Fps)
	}
	cont := formats[1].Sizes[0]
	if cont.Width != 640 || cont.Height != 480 || cont.SizeRange == nil || cont.SizeRange.StepWidth != 1 || cont.SizeRange.StepHeight != 1 ||
		cont.SizeRange.MinWidth != 160 || cont.FpsRange == nil || cont.FpsRange.Max != 30 || cont.FpsRange.Min != 10 {
		t.Errorf("continuous %+v range %+v fps %+v", cont, cont.SizeRange, cont.FpsRange)
	}
}

func TestEnumFormatsEmptyAndErrors(t *testing.T) {
	n := captureNode("/dev/video0", 81, 0)
	n.formats = nil
	node, _ := openFakeNode(t, n)
	formats, err := node.enumFormats()
	if err != nil || formats == nil || len(formats) != 0 {
		t.Fatalf("%v %v: no formats is an empty list", formats, err)
	}
	// a format without sizes (the driver answers EINVAL at once) is still listed
	n = captureNode("/dev/video0", 81, 0)
	n.formats = []fakeFormat{{fourcc: "NV12", desc: "x", sizes: nil}}
	node, _ = openFakeNode(t, n)
	if formats, err = node.enumFormats(); err != nil || len(formats) != 1 || formats[0].Sizes == nil || len(formats[0].Sizes) != 0 {
		t.Fatalf("%+v %v", formats, err)
	}
	// any other error stops the listing and is reported, the system error stays visible
	n = captureNode("/dev/video0", 81, 0)
	n.failOn = map[uintptr]error{vidiocEnumFrameSizes: syscall.ENODEV}
	node, _ = openFakeNode(t, n)
	if _, err = node.enumFormats(); err == nil || !isErrno(err, syscall.ENODEV) {
		t.Fatalf("error %v", err)
	}
}

func isErrno(err error, errno syscall.Errno) bool {
	for err != nil {
		if e, ok := err.(syscall.Errno); ok {
			return e == errno
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// a driver that never says EINVAL cannot make the listing run away
func TestEnumFormatsStopsAtTheLimits(t *testing.T) {
	calls := 0
	node := &v4l2Node{fd: 1, sys: v4l2Sys{ioctl: func(fd int, req uintptr, arg unsafe.Pointer) error {
		calls++
		switch req {
		case vidiocEnumFmt:
			(*v4l2FmtDesc)(arg).PixelFormat = pixel("YUYV")
		case vidiocEnumFrameSizes:
			e := (*v4l2FrmSizeEnum)(arg)
			e.Type, e.Union[0], e.Union[1] = v4l2FrmSizeDiscrete, 100+e.Index, 100
		case vidiocEnumFrameIntervals:
			e := (*v4l2FrmIvalEnum)(arg)
			e.Type, e.Union[0], e.Union[1] = v4l2FrmIvalDiscrete, 1, 30+e.Index
		}
		return nil
	}}}
	formats, err := node.enumFormats()
	if err != nil {
		t.Fatal(err)
	}
	if len(formats) != v4l2MaxFormats || len(formats[0].Sizes) != v4l2MaxSizes || len(formats[0].Sizes[0].Fps) != v4l2MaxIntervals {
		t.Fatalf("%d formats, %d sizes, %d rates", len(formats), len(formats[0].Sizes), len(formats[0].Sizes[0].Fps))
	}
	if calls != v4l2MaxFormats*(1+v4l2MaxSizes*(1+v4l2MaxIntervals)) {
		t.Errorf("%d calls", calls)
	}
}

func TestCapabilityCaps(t *testing.T) {
	// with V4L2_CAP_DEVICE_CAPS the capabilities of the node count, not those of the whole device
	meta := v4l2Capability{Capabilities: v4l2CapDeviceCaps | v4l2CapVideoCapture | 0x00800000, DeviceCaps: 0x00800000 | 0x04000000}
	if meta.isCapture() {
		t.Error("the metadata node is a capture node")
	}
	capture := v4l2Capability{Capabilities: v4l2CapDeviceCaps | v4l2CapVideoCapture, DeviceCaps: v4l2CapVideoCapture}
	if !capture.isCapture() {
		t.Error("capture node not recognized")
	}
	// an old driver without device_caps: the capabilities are all there is
	if old := (v4l2Capability{Capabilities: v4l2CapVideoCapture}); !old.isCapture() {
		t.Error("old driver")
	}
}

func ExampleVideoControlKeys() {
	fmt.Println(VideoControlKeys())
	// Output: [brightness contrast saturation hue white_balance_automatic gamma power_line_frequency white_balance_temperature sharpness backlight_compensation]
}
