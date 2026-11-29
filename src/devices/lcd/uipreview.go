package lcd

// Package: LCD Controller
// Draft rendering for the live preview of the custom LCD modes in the modern UI.
//
// A draft is a profile that is not saved. It is rendered with the same drawing code the devices use, but the
// stored profile is neither read nor changed, so a preview can never disturb a device that is rendering the saved
// profile at the same time, and nothing is persisted.
// License: GPL-3.0 or later

import (
	"OpenLinkHub/src/common"
	"errors"
	"image"
	"math"
	"os"
	"runtime/debug"
	"sync"
	"time"
)

const (
	// previewAnimationIdle is how long loaded frames of a background are kept after the last preview
	previewAnimationIdle = time.Minute
	// previewDelayFallback is the delay shown for frames without one, the pause the lsh image loop uses
	previewDelayFallback = 10
)

// previewFreeMemory hands memory back to the system after the private frames were dropped (tests replace it)
var previewFreeMemory = debug.FreeOSMemory

var (
	previewAnimationMutex  sync.Mutex
	previewAnimationName   string
	previewAnimationStamp  string
	previewAnimationFrames []AnimationFrames
	previewAnimationTimer  *time.Timer
)

// RenderArcDraft renders the arc mode with a draft profile. The border of the arc starts where InitArc puts it
// for the draft's gap, which is also where it starts after a restart.
func RenderArcDraft(draft Arc, arcType, sensor, value int) []byte {
	mutex.Lock()
	defer mutex.Unlock()
	return renderArc(&draft, math.Pi/2+draft.GapRadians, arcType, sensor, value)
}

// RenderDoubleArcDraft renders the double arc mode with a draft profile
func RenderDoubleArcDraft(draft DoubleArc, values []float32) []byte {
	return renderDoubleArc(&draft, values)
}

// RenderDotsDraft renders the dots mode with a draft profile
func RenderDotsDraft(draft Dots, values []float32) []byte {
	return renderDots(&draft, values)
}

// RenderFillDraft renders the fill mode with a draft profile
func RenderFillDraft(draft Fill, values []float32) []byte {
	return renderFill(&draft, values)
}

// AnimationPreview renders frames of the animation mode for a draft profile. The frames of the background are
// shared and read only, a frame is drawn on request, so editing the draft does not wait for the whole animation.
type AnimationPreview struct {
	profile Animation
	frames  []AnimationFrames
	delays  []float64
	enabled int
}

// NewAnimationPreview prepares the animation mode for a draft profile. The background must be an uploaded GIF.
func NewAnimationPreview(draft Animation) (*AnimationPreview, error) {
	frames, err := previewAnimationSource(draft.Background)
	if err != nil {
		return nil, err
	}

	// Delays come from the uploaded image, like in buildAnimationFrames. A frame without one gets the delay of the
	// profile, and the preview shows a small pause for what is left, the device would not sleep there.
	var raw []Frames
	if uploaded := GetLcdImage(draft.Background); uploaded != nil {
		raw = uploaded.Buffer
	}
	delays := make([]float64, len(frames))
	for i := range delays {
		if i < len(raw) {
			delays[i] = raw[i].Delay
		}
		if delays[i] == 0 && draft.FrameDelay > 0 {
			delays[i] = float64(draft.FrameDelay)
		}
		if delays[i] == 0 {
			delays[i] = previewDelayFallback
		}
	}

	enabled := 0
	for _, sensor := range draft.Sensors {
		if sensor.Enabled {
			enabled++
		}
	}
	draft.Images = nil
	return &AnimationPreview{profile: draft, frames: frames, delays: delays, enabled: enabled}, nil
}

// Frames returns the number of frames
func (p *AnimationPreview) Frames() int {
	return len(p.frames)
}

// Delays returns the delay of every frame in milliseconds
func (p *AnimationPreview) Delays() []float64 {
	return append([]float64(nil), p.delays...)
}

// Frame draws one frame, the index wraps around. It returns nil when the frame cannot be encoded.
func (p *AnimationPreview) Frame(index int, values []float32) []byte {
	n := len(p.frames)
	source := p.frames[((index%n)+n)%n].Canvas
	return drawAnimationFrame(image.NewRGBA(source.Bounds()), source, p.profile.Sensors, p.profile.SeparatorColor,
		int(p.profile.Margin), p.enabled, values)
}

// previewAnimationSource returns the loaded frames of an animation background. Frames the devices already hold
// are shared. Otherwise they are loaded into a private cache, so a preview never fills or prunes the cache the
// devices use. The private cache keeps one background and drops it after a minute without use.
func previewAnimationSource(background string) ([]AnimationFrames, error) {
	if !common.AlphanumericRegex.MatchString(background) {
		return nil, errors.New("invalid animation background")
	}
	path, contentType, ok := resolveUiImagePath(background)
	if !ok || contentType != "image/gif" {
		return nil, errors.New("animation background must be an uploaded gif")
	}

	mutex.Lock()
	shared := animation.Images[background]
	mutex.Unlock()
	if len(shared) > 0 {
		return shared, nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	stamp := uiFileStamp(info)

	previewAnimationMutex.Lock()
	defer previewAnimationMutex.Unlock()
	if previewAnimationName != background || previewAnimationStamp != stamp || len(previewAnimationFrames) == 0 {
		frames := buildAnimationFramesWithDelay(background, 0)
		if len(frames) == 0 {
			return nil, errors.New("unable to load animation background")
		}
		previewAnimationName, previewAnimationStamp, previewAnimationFrames = background, stamp, frames
	}
	if previewAnimationTimer == nil {
		previewAnimationTimer = time.AfterFunc(previewAnimationIdle, dropPreviewAnimation)
	} else {
		previewAnimationTimer.Reset(previewAnimationIdle)
	}
	return previewAnimationFrames, nil
}

// dropPreviewAnimation frees the private frames. A loaded animation is tens of MB of RGBA: like the other janitors
// (uiSource, uiState) it hands the memory back to the system now, not at some later collection.
func dropPreviewAnimation() {
	previewAnimationMutex.Lock()
	dropped := len(previewAnimationFrames) > 0
	previewAnimationName, previewAnimationStamp, previewAnimationFrames = "", "", nil
	previewAnimationMutex.Unlock()
	if dropped {
		go previewFreeMemory()
	}
}
