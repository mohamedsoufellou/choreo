package uiautomator2

import (
	"context"
	"errors"

	"github.com/mohamedsoufellou/choreo/pkg/mirror"
)

// ScreenStream returns a continuous JPEG stream for Studio mirroring over the UIAutomator2 HTTP client.
func (d *Driver) ScreenStream(ctx context.Context) (<-chan []byte, error) {
	if d.client == nil {
		return nil, errors.New("uiautomator2 client not available")
	}
	ch := mirror.RunScreenshotStream(ctx, d.client.Screenshot)
	return ch, nil
}
