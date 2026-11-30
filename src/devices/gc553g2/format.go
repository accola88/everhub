package gc553g2

import (
	"errors"
	"math"
	"unsafe"
)

// CaptureFormat is the video node's negotiated output, independent of HDMI input timing.
type CaptureFormat struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	FourCC string  `json:"fourcc"`
	Fps    float64 `json:"fps"`
}

type v4l2Format struct {
	Type uint32
	_    [unsafe.Alignof(uintptr(0)) - 4]byte // alignment of the v4l2_format union
	Pix  struct {
		Width, Height, PixelFormat, Field uint32
		Rest                              [184]byte
	}
}

type v4l2StreamParm struct {
	Type, Capability, CaptureMode, Numerator, Denominator uint32
	Rest                                                  [184]byte
}

var (
	vidiocGFmt  = ioc(iocRead|iocWrite, v4l2IocType, 4, unsafe.Sizeof(v4l2Format{}))
	vidiocSFmt  = ioc(iocRead|iocWrite, v4l2IocType, 5, unsafe.Sizeof(v4l2Format{}))
	vidiocGParm = ioc(iocRead|iocWrite, v4l2IocType, 21, unsafe.Sizeof(v4l2StreamParm{}))
	vidiocSParm = ioc(iocRead|iocWrite, v4l2IocType, 22, unsafe.Sizeof(v4l2StreamParm{}))
)

func (n *v4l2Node) captureFormat() (*CaptureFormat, error) {
	format := v4l2Format{Type: v4l2BufTypeVideoCapture}
	if err := n.ioctl(vidiocGFmt, unsafe.Pointer(&format)); err != nil {
		return nil, err
	}
	info := &CaptureFormat{Width: int(format.Pix.Width), Height: int(format.Pix.Height), FourCC: fourCC(format.Pix.PixelFormat)}
	parm := v4l2StreamParm{Type: v4l2BufTypeVideoCapture}
	if n.ioctl(vidiocGParm, unsafe.Pointer(&parm)) == nil {
		info.Fps = fps(parm.Numerator, parm.Denominator)
	}
	return info, nil
}

func (f CaptureFormat) isAdvertised(formats []VideoFormat) bool {
	for _, format := range formats {
		if format.FourCC != f.FourCC {
			continue
		}
		for _, size := range format.Sizes {
			if size.Width != f.Width || size.Height != f.Height {
				continue
			}
			for _, rate := range size.Fps {
				if sameFrameRate(rate, f.Fps) {
					return true
				}
			}
		}
	}
	return false
}

func sameFrameRate(a, b float64) bool { return math.Abs(a-b) < .05 }

func (v *v4l2Video) SetCaptureFormat(want CaptureFormat) (*CaptureFormat, error) {
	if want.Width < 1 || want.Height < 1 || want.Fps <= 0 || want.Fps > 1000 || math.IsNaN(want.Fps) || len(want.FourCC) != 4 {
		return nil, &VideoError{Reason: VideoInvalid}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	node, _, err := v.openCapture()
	if err != nil {
		return nil, err
	}
	defer node.close()
	formats, err := node.enumFormats()
	if err != nil {
		return nil, videoFailure(node.path, "list the formats", err)
	}
	if !want.isAdvertised(formats) {
		return nil, &VideoError{Reason: VideoInvalid, Node: node.path}
	}
	if err := node.setCaptureFormat(want); err != nil {
		return nil, videoFailure(node.path, "change the capture format", err)
	}
	got, err := node.captureFormat()
	if err != nil {
		return nil, videoFailure(node.path, "read back the capture format", err)
	}
	return got, nil
}

func (n *v4l2Node) setCaptureFormat(want CaptureFormat) error {
	old := v4l2Format{Type: v4l2BufTypeVideoCapture}
	if err := n.ioctl(vidiocGFmt, unsafe.Pointer(&old)); err != nil {
		return err
	}
	oldRate := v4l2StreamParm{Type: v4l2BufTypeVideoCapture}
	if err := n.ioctl(vidiocGParm, unsafe.Pointer(&oldRate)); err != nil {
		return err
	}
	format := v4l2Format{Type: v4l2BufTypeVideoCapture}
	format.Pix.Width, format.Pix.Height = uint32(want.Width), uint32(want.Height)
	for i := range 4 {
		format.Pix.PixelFormat |= uint32(want.FourCC[i]) << (8 * i)
	}
	changed := old.Pix.Width != format.Pix.Width || old.Pix.Height != format.Pix.Height || old.Pix.PixelFormat != format.Pix.PixelFormat
	if changed {
		if err := n.ioctl(vidiocSFmt, unsafe.Pointer(&format)); err != nil {
			return err
		}
	} else if sameFrameRate(want.Fps, fps(oldRate.Numerator, oldRate.Denominator)) {
		return nil
	}
	// UVC intervals are multiples of 100 ns. The driver rounds to the closest
	// interval and reports the actual result. A running stream returns EBUSY.
	parm := v4l2StreamParm{
		Type: v4l2BufTypeVideoCapture, Numerator: uint32(math.Round(1e7 / want.Fps)), Denominator: 1e7,
	}
	if err := n.ioctl(vidiocSParm, unsafe.Pointer(&parm)); err != nil {
		if changed {
			if restore := n.ioctl(vidiocSFmt, unsafe.Pointer(&old)); restore != nil {
				return errors.Join(err, restore)
			}
			return errors.Join(err, n.ioctl(vidiocSParm, unsafe.Pointer(&oldRate)))
		}
		return err
	}
	return nil
}

func (d *Device) SetCaptureFormat(format CaptureFormat) (*CaptureFormat, error) {
	source, err := d.videoSource()
	if err != nil {
		return nil, err
	}
	setter, ok := source.(interface {
		SetCaptureFormat(CaptureFormat) (*CaptureFormat, error)
	})
	if !ok {
		return nil, &VideoError{Reason: VideoUnavailable}
	}
	return setter.SetCaptureFormat(format)
}
