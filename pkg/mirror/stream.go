package mirror

import (
	"context"
	"time"
)

const (
	// DefaultStreamFPS matches WDA MJPEG framerate for studio mirroring.
	DefaultStreamFPS = 30
)

// PushLatestFrame sends frame to out, dropping any unread frame when the channel is full.
func PushLatestFrame(out chan []byte, frame []byte) {
	select {
	case out <- frame:
	default:
		select {
		case <-out:
		default:
		}
		select {
		case out <- frame:
		default:
		}
	}
}

// RunScreenshotStream polls capture at targetFPS, encodes frames as JPEG, and pushes them to a
// buffered channel. The channel is closed when ctx is cancelled or capture fails repeatedly.
func RunScreenshotStream(ctx context.Context, capture func() ([]byte, error)) <-chan []byte {
	return RunScreenshotStreamWithConfig(ctx, capture, StreamMaxWidth, DefaultJPEGQuality, DefaultStreamFPS)
}

// RunScreenshotStreamWithConfig is like RunScreenshotStream with explicit encode and rate settings.
func RunScreenshotStreamWithConfig(ctx context.Context, capture func() ([]byte, error), maxWidth, quality, targetFPS int) <-chan []byte {
	if targetFPS <= 0 {
		targetFPS = DefaultStreamFPS
	}
	interval := time.Second / time.Duration(targetFPS)

	ch := make(chan []byte, 1)
	go func() {
		defer close(ch)
		failures := 0
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			start := time.Now()
			raw, err := capture()
			if err != nil || len(raw) == 0 {
				failures++
				if failures >= 10 {
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(20 * time.Millisecond):
				}
				continue
			}
			failures = 0

			jpeg, err := EncodeScreenFrame(raw, maxWidth, quality)
			if err != nil {
				failures++
				if failures >= 10 {
					return
				}
				continue
			}

			select {
			case ch <- jpeg:
			case <-ctx.Done():
				return
			default:
				select {
				case <-ch:
				default:
				}
				select {
				case ch <- jpeg:
				case <-ctx.Done():
					return
				default:
				}
			}

			if elapsed := time.Since(start); elapsed < interval {
				select {
				case <-ctx.Done():
					return
				case <-time.After(interval - elapsed):
				}
			}
		}
	}()
	return ch
}
