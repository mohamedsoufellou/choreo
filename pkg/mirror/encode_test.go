package mirror

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestEncodePNGFrame(t *testing.T) {
	png := makeTestPNG(1280, 720)

	jpegBytes, err := EncodePNGFrame(png, StreamMaxWidth, DefaultJPEGQuality)
	if err != nil {
		t.Fatalf("EncodePNGFrame: %v", err)
	}
	if len(jpegBytes) < 2 || jpegBytes[0] != 0xFF || jpegBytes[1] != 0xD8 {
		t.Fatalf("expected JPEG output, got %d bytes", len(jpegBytes))
	}

	img, err := jpeg.Decode(bytes.NewReader(jpegBytes))
	if err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
	if img.Bounds().Dx() != StreamMaxWidth {
		t.Fatalf("expected width %d, got %d", StreamMaxWidth, img.Bounds().Dx())
	}
}

func TestEncodeJPEGFramePassthrough(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 320, 480))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("jpeg encode: %v", err)
	}
	original := buf.Bytes()

	out, err := EncodeJPEGFrame(original, StreamMaxWidth, DefaultJPEGQuality)
	if err != nil {
		t.Fatalf("EncodeJPEGFrame: %v", err)
	}
	if !bytes.Equal(out, original) {
		t.Fatal("expected passthrough for small JPEG")
	}
}

func TestEncodeScreenFramePNG(t *testing.T) {
	png := makeTestPNG(800, 600)
	jpegBytes, err := EncodeScreenFrame(png, StreamMaxWidth, DefaultJPEGQuality)
	if err != nil {
		t.Fatalf("EncodeScreenFrame: %v", err)
	}
	if len(jpegBytes) < 2 || jpegBytes[0] != 0xFF || jpegBytes[1] != 0xD8 {
		t.Fatal("expected JPEG")
	}
}

func TestRunScreenshotStream(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	png := makeTestPNG(640, 480)
	calls := 0
	ch := RunScreenshotStreamWithConfig(ctx, func() ([]byte, error) {
		calls++
		return png, nil
	}, StreamMaxWidth, DefaultJPEGQuality, 60)

	frame, ok := <-ch
	if !ok {
		t.Fatal("expected at least one frame")
	}
	if len(frame) < 2 || frame[0] != 0xFF || frame[1] != 0xD8 {
		t.Fatal("expected JPEG frame")
	}
	if calls == 0 {
		t.Fatal("capture was not called")
	}

	cancel()
	for range ch {
	}
}

func makeTestPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(x % 256),
				G: uint8(y % 256),
				B: 128,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
