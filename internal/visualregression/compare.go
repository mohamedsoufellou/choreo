package visualregression

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// DiffResult holds the comparison outcome
type DiffResult struct {
	Match         bool    `json:"match"`
	DiffPercent   float64 `json:"diff_percent"` // percentage of pixels that differ
	DiffPixels    int     `json:"diff_pixels"`
	TotalPixels   int     `json:"total_pixels"`
	DiffImagePath string  `json:"diff_image_path,omitempty"` // path to generated diff overlay
}

// Compare two PNG images pixel-by-pixel, returns diff result and generates diff overlay image
func Compare(baselinePath, currentPath string, threshold float64) (*DiffResult, error) {
	baseImg, err := loadPNG(baselinePath)
	if err != nil {
		return nil, fmt.Errorf("load baseline: %w", err)
	}
	currImg, err := loadPNG(currentPath)
	if err != nil {
		return nil, fmt.Errorf("load current: %w", err)
	}

	baseBounds := baseImg.Bounds()
	currBounds := currImg.Bounds()

	// If dimensions differ, images don't match
	if baseBounds.Dx() != currBounds.Dx() || baseBounds.Dy() != currBounds.Dy() {
		return &DiffResult{
			Match:       false,
			DiffPercent: 100.0,
			TotalPixels: baseBounds.Dx() * baseBounds.Dy(),
			DiffPixels:  baseBounds.Dx() * baseBounds.Dy(),
		}, nil
	}

	totalPixels := baseBounds.Dx() * baseBounds.Dy()
	diffPixels := 0

	// Create diff overlay image
	diffImg := image.NewRGBA(baseBounds)

	for y := baseBounds.Min.Y; y < baseBounds.Max.Y; y++ {
		for x := baseBounds.Min.X; x < baseBounds.Max.X; x++ {
			basePixel := baseImg.At(x, y)
			currPixel := currImg.At(x, y)

			if !pixelsMatch(basePixel, currPixel) {
				diffPixels++
				// Red highlight for differences
				diffImg.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 180})
			} else {
				// Dim version of original for context
				r, g, b, _ := currPixel.RGBA()
				diffImg.Set(x, y, color.RGBA{
					R: uint8(r >> 8 / 3),
					G: uint8(g >> 8 / 3),
					B: uint8(b >> 8 / 3),
					A: 255,
				})
			}
		}
	}

	diffPercent := float64(diffPixels) / float64(totalPixels) * 100.0

	return &DiffResult{
		Match:       diffPercent <= threshold,
		DiffPercent: math.Round(diffPercent*100) / 100,
		DiffPixels:  diffPixels,
		TotalPixels: totalPixels,
	}, nil
}

// SaveDiffImage writes the diff overlay to disk
func SaveDiffImage(diffImg image.Image, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, diffImg)
}

// CompareAndSaveDiff compares and saves the diff overlay image
func CompareAndSaveDiff(baselinePath, currentPath, diffOutputPath string, threshold float64) (*DiffResult, error) {
	baseImg, err := loadPNG(baselinePath)
	if err != nil {
		return nil, fmt.Errorf("load baseline: %w", err)
	}
	currImg, err := loadPNG(currentPath)
	if err != nil {
		return nil, fmt.Errorf("load current: %w", err)
	}

	baseBounds := baseImg.Bounds()
	currBounds := currImg.Bounds()

	if baseBounds.Dx() != currBounds.Dx() || baseBounds.Dy() != currBounds.Dy() {
		return &DiffResult{
			Match:       false,
			DiffPercent: 100.0,
			TotalPixels: baseBounds.Dx() * baseBounds.Dy(),
			DiffPixels:  baseBounds.Dx() * baseBounds.Dy(),
		}, nil
	}

	totalPixels := baseBounds.Dx() * baseBounds.Dy()
	diffPixels := 0
	diffImg := image.NewRGBA(baseBounds)

	for y := baseBounds.Min.Y; y < baseBounds.Max.Y; y++ {
		for x := baseBounds.Min.X; x < baseBounds.Max.X; x++ {
			basePixel := baseImg.At(x, y)
			currPixel := currImg.At(x, y)

			if !pixelsMatch(basePixel, currPixel) {
				diffPixels++
				diffImg.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 180})
			} else {
				r, g, b, _ := currPixel.RGBA()
				diffImg.Set(x, y, color.RGBA{
					R: uint8(r >> 8 / 3),
					G: uint8(g >> 8 / 3),
					B: uint8(b >> 8 / 3),
					A: 255,
				})
			}
		}
	}

	diffPercent := float64(diffPixels) / float64(totalPixels) * 100.0
	result := &DiffResult{
		Match:       diffPercent <= threshold,
		DiffPercent: math.Round(diffPercent*100) / 100,
		DiffPixels:  diffPixels,
		TotalPixels: totalPixels,
	}

	if diffOutputPath != "" && diffPixels > 0 {
		if err := SaveDiffImage(diffImg, diffOutputPath); err != nil {
			return result, fmt.Errorf("save diff image: %w", err)
		}
		result.DiffImagePath = diffOutputPath
	}

	return result, nil
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// pixelsMatch checks if two pixels are perceptually equal (small tolerance for compression artifacts)
func pixelsMatch(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	// Tolerance of 2 (out of 65535) per channel for compression artifacts
	const tol = 2 * 256
	return absDiff(ar, br) <= tol &&
		absDiff(ag, bg) <= tol &&
		absDiff(ab, bb) <= tol &&
		absDiff(aa, ba) <= tol
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
