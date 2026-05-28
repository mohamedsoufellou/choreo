package devicelab

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/core"
)

type streamMockClient struct {
	mockDeviceLabClient
	screenshotPNG []byte
}

func (m *streamMockClient) Screenshot() ([]byte, error) {
	return m.screenshotPNG, nil
}

func TestScreenStream(t *testing.T) {
	png := makeStreamTestPNG(720, 1280)
	client := &streamMockClient{screenshotPNG: png}
	driver := &Driver{
		client: client,
		info:   &core.PlatformInfo{Platform: "android", DeviceID: "test-device"},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := driver.ScreenStream(ctx)
	if err != nil {
		t.Fatalf("ScreenStream: %v", err)
	}

	select {
	case frame := <-ch:
		if len(frame) < 2 || frame[0] != 0xFF || frame[1] != 0xD8 {
			t.Fatalf("expected JPEG frame, got %d bytes", len(frame))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for frame")
	}

	cancel()
	for range ch {
	}
}

func TestScreenStreamNilClient(t *testing.T) {
	driver := &Driver{}
	_, err := driver.ScreenStream(context.Background())
	if err == nil {
		t.Fatal("expected error for nil client")
	}
}

func makeStreamTestPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
