package studio

import (
	"context"

	"github.com/mohamedsoufellou/choreo/pkg/core"
)

// FrameStreamer is implemented by drivers that can push pre-encoded JPEG frames
// continuously (e.g. WDA MJPEG broadcaster).
type FrameStreamer interface {
	ScreenStream(ctx context.Context) (<-chan []byte, error)
}

// FindFrameStreamer returns a FrameStreamer from d, unwrapping wrapper drivers.
func FindFrameStreamer(d core.Driver) FrameStreamer {
	if d == nil {
		return nil
	}
	if fs, ok := core.Unwrap(d).(FrameStreamer); ok {
		return fs
	}
	return nil
}
