// Package mirror provides shared helpers for Studio device screen mirroring.
package mirror

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
)

const (
	// StreamMaxWidth keeps preview frames small for fast encode and WebSocket transfer.
	StreamMaxWidth = 640
	// DefaultJPEGQuality matches the studio poll fallback encoder.
	DefaultJPEGQuality = 72
)

// EncodePNGFrame decodes PNG bytes, downscales if needed, and returns JPEG.
func EncodePNGFrame(png []byte, maxWidth, quality int) ([]byte, error) {
	if maxWidth <= 0 {
		maxWidth = StreamMaxWidth
	}
	if quality <= 0 {
		quality = DefaultJPEGQuality
	}
	img, _, err := image.Decode(bytes.NewReader(png))
	if err != nil {
		return nil, err
	}
	return encodeImage(img, maxWidth, quality)
}

// EncodeJPEGFrame returns JPEG bytes, downscaling only when the decoded width exceeds maxWidth.
func EncodeJPEGFrame(jpeg []byte, maxWidth, quality int) ([]byte, error) {
	if maxWidth <= 0 {
		maxWidth = StreamMaxWidth
	}
	if quality <= 0 {
		quality = DefaultJPEGQuality
	}
	img, _, err := image.Decode(bytes.NewReader(jpeg))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if b.Dx() <= maxWidth {
		out := make([]byte, len(jpeg))
		copy(out, jpeg)
		return out, nil
	}
	return encodeImage(img, maxWidth, quality)
}

// EncodeScreenFrame converts a screenshot payload (PNG or JPEG) into a stream-ready JPEG.
func EncodeScreenFrame(raw []byte, maxWidth, quality int) ([]byte, error) {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xD8 {
		return EncodeJPEGFrame(raw, maxWidth, quality)
	}
	return EncodePNGFrame(raw, maxWidth, quality)
}

func encodeImage(img image.Image, maxWidth, quality int) ([]byte, error) {
	img = downscale(img, maxWidth)
	var buf bytes.Buffer
	buf.Grow(128 * 1024)
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func downscale(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	sw := b.Dx()
	sh := b.Dy()
	if sw <= maxWidth || sh <= 0 {
		return src
	}

	dh := max(1, sh*maxWidth/sw)
	dst := image.NewNRGBA(image.Rect(0, 0, maxWidth, dh))

	srcN := asNRGBA(src)
	sb := srcN.Rect
	srcStride := srcN.Stride
	srcPix := srcN.Pix
	srcW := sb.Dx()
	srcH := sb.Dy()
	dstStride := dst.Stride

	for dy := 0; dy < dh; dy++ {
		sy := sb.Min.Y + dy*srcH/dh
		rowOffSy := sy - sb.Min.Y
		dRowBase := dy * dstStride

		for dx := 0; dx < maxWidth; dx++ {
			sx := sb.Min.X + dx*srcW/maxWidth
			sp := rowOffSy*srcStride + (sx-sb.Min.X)*4

			di := dRowBase + dx*4
			dst.Pix[di] = srcPix[sp]
			dst.Pix[di+1] = srcPix[sp+1]
			dst.Pix[di+2] = srcPix[sp+2]
			dst.Pix[di+3] = srcPix[sp+3]
		}
	}
	return dst
}

func asNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, img, b.Min, draw.Src)
	return dst
}
