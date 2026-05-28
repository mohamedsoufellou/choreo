package visualregression_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/mohamedsoufellou/choreo/internal/visualregression"
)

func writePNG(t *testing.T, path string, fill color.Color) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, fill)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func TestCompareIdenticalImages(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.png")
	curr := filepath.Join(dir, "curr.png")
	writePNG(t, base, color.White)
	writePNG(t, curr, color.White)

	result, err := visualregression.Compare(base, curr, 0)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if !result.Match || result.DiffPercent != 0 {
		t.Fatalf("expected exact match, got %+v", result)
	}
}

func TestCompareDimensionMismatch(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.png")
	curr := filepath.Join(dir, "curr.png")
	writePNG(t, base, color.White)

	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.White)
		}
	}
	f, err := os.Create(curr)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	result, err := visualregression.Compare(base, curr, 0)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if result.Match {
		t.Fatal("expected mismatch for different dimensions")
	}
}
