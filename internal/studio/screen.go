package studio

import (
	"context"
	"net/http"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/mirror"
	"nhooyr.io/websocket"
)

func (s *Server) handleScreenWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx := r.Context()
	frameCh := make(chan []byte, 1)

	go s.produceFrames(ctx, frameCh)

	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-frameCh:
			writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err = conn.Write(writeCtx, websocket.MessageBinary, frame)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

func (s *Server) produceFrames(ctx context.Context, frameCh chan []byte) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		driver, _, attached := s.session.driverSnapshot()
		if !attached || driver == nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}

		if fs := FindFrameStreamer(driver); fs != nil {
			streamCtx, cancel := context.WithCancel(ctx)
			ch, err := fs.ScreenStream(streamCtx)
			if err == nil {
				s.pumpStream(streamCtx, ch, frameCh)
				cancel()
				continue
			}
			cancel()
		}

		s.pollFrames(ctx, driver, frameCh)
	}
}

func (s *Server) pumpStream(ctx context.Context, in <-chan []byte, out chan []byte) {
	for {
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-in:
			if !ok {
				return
			}
			mirror.PushLatestFrame(out, frame)
		}
	}
}

func (s *Server) pollFrames(ctx context.Context, driver core.Driver, frameCh chan []byte) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		driver, _, attached := s.session.driverSnapshot()
		if !attached || driver == nil {
			return
		}

		raw, err := driver.Screenshot()
		if err != nil || len(raw) == 0 {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		frame, err := mirror.EncodeScreenFrame(raw, mirror.StreamMaxWidth, mirror.DefaultJPEGQuality)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		mirror.PushLatestFrame(frameCh, frame)
	}
}
