package gc553g2

import (
	"syscall"
	"testing"
)

func TestCaptureFormatSelectsAdvertisedMode(t *testing.T) {
	tree := standardTree(t, "SN123")
	nodes := standardNodes(tree)
	n := nodes[0]
	n.formats = []fakeFormat{
		{fourcc: "MJPG", sizes: []fakeSize{{w: 1920, h: 1080, intervals: [][2]uint32{{1, 60}}}}},
		{fourcc: "NV12", sizes: []fakeSize{{w: 1280, h: 720, intervals: [][2]uint32{{1, 120}}}}},
	}
	n.format.Type = v4l2BufTypeVideoCapture
	n.format.Pix.Width, n.format.Pix.Height, n.format.Pix.PixelFormat = 1280, 720, pixel("NV12")
	n.rate = v4l2StreamParm{Type: v4l2BufTypeVideoCapture, Numerator: 1, Denominator: 120}
	video, f := videoOver(tree, nodes...)
	original := CaptureFormat{Width: 1280, Height: 720, FourCC: "NV12", Fps: 120}
	info, err := video.Info()
	if err != nil || info.Current == nil || *info.Current != original {
		t.Fatalf("initial format: %+v, %v", info, err)
	}
	next := CaptureFormat{Width: 1920, Height: 1080, FourCC: "MJPG", Fps: 60}
	invalid := next
	invalid.Fps = 120 // available for a different resolution and pixel format only
	_, err = video.SetCaptureFormat(invalid)
	wantVideoError(t, err, VideoInvalid)
	if f.requests[vidiocSFmt] != 0 || f.requests[vidiocSParm] != 0 {
		t.Fatal("invalid format reached a write ioctl")
	}
	n.failOn = map[uintptr]error{vidiocSFmt: syscall.EBUSY}
	_, err = video.SetCaptureFormat(next)
	wantVideoError(t, err, VideoBusy)
	if f.requests[vidiocSParm] != 0 {
		t.Fatal("busy video node received a frame rate change")
	}
	n.failOn = map[uintptr]error{vidiocSParm: syscall.EINVAL}
	if _, err = video.SetCaptureFormat(next); err == nil {
		t.Fatal("frame rate failure was not reported")
	}
	n.failOn = nil
	if info, err := video.Info(); err != nil || info.Current == nil || *info.Current != original {
		t.Fatalf("rollback format: %+v, %v", info, err)
	}
	got, err := video.SetCaptureFormat(next)
	if err != nil || got.Width != next.Width || got.Height != next.Height || got.FourCC != next.FourCC || !sameFrameRate(got.Fps, next.Fps) {
		t.Fatalf("applied format: %+v, %v", got, err)
	}
	if info, err := video.Info(); err != nil || *info.Current != *got {
		t.Fatalf("reopened format: %+v, %v", info, err)
	}
}
