package devicectl

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"github.com/mohamedsoufellou/choreo/pkg/mirror"
)

type interactiveSessionEnsurer interface {
	EnsureInteractiveSession() error
}

type activeAppReader interface {
	ActiveAppBundleID() (string, error)
}

// EnsureTapSession prepares the driver for coordinate taps (e.g. WDA interactive session).
func EnsureTapSession(driver core.Driver) error {
	if driver == nil {
		return fmt.Errorf("no driver")
	}
	inner := core.Unwrap(driver)
	if ensurer, ok := inner.(interactiveSessionEnsurer); ok {
		if err := ensurer.EnsureInteractiveSession(); err != nil {
			return fmt.Errorf("ensure interactive session: %w", err)
		}
	}
	return nil
}

// ExecuteStep runs one flow step on the driver.
func ExecuteStep(driver core.Driver, step flow.Step) (*core.CommandResult, error) {
	if err := EnsureTapSession(driver); err != nil {
		return nil, err
	}
	result := driver.Execute(step)
	if result == nil {
		return nil, fmt.Errorf("driver returned nil result")
	}
	if !result.Success {
		msg := result.Message
		if result.Error != nil {
			msg = result.Error.Error()
		}
		if msg == "" {
			msg = "action failed"
		}
		return result, fmt.Errorf("%s", msg)
	}
	return result, nil
}

// DetectForegroundAppID returns the foreground app bundle ID or package name.
func DetectForegroundAppID(driver core.Driver) string {
	if driver == nil {
		return ""
	}
	inner := core.Unwrap(driver)
	if r, ok := inner.(activeAppReader); ok {
		if id, err := r.ActiveAppBundleID(); err == nil {
			id = strings.TrimSpace(id)
			if id != "" && id != "com.apple.springboard" {
				return id
			}
		}
	}
	if info := driver.GetPlatformInfo(); info != nil {
		return strings.TrimSpace(info.AppID)
	}
	return ""
}

// ScaleTapCoordinates converts mirror click coordinates to device logical points.
func ScaleTapCoordinates(driver core.Driver, x, y float64) (int, int) {
	pi := driver.GetPlatformInfo()
	if pi == nil || pi.ScreenWidth <= 0 || pi.ScreenHeight <= 0 {
		return int(x + 0.5), int(y + 0.5)
	}

	logW := float64(pi.ScreenWidth)
	logH := float64(pi.ScreenHeight)

	if x >= 0 && x <= logW && y >= 0 && y <= logH {
		return int(x + 0.5), int(y + 0.5)
	}

	if png, err := driver.Screenshot(); err == nil {
		cfg, _, decErr := image.DecodeConfig(bytes.NewReader(png))
		if decErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			x = x * logW / float64(cfg.Width)
			y = y * logH / float64(cfg.Height)
			return int(x + 0.5), int(y + 0.5)
		}
	}

	if x > logW || y > logH {
		x /= 3
		y /= 3
	}
	return int(x + 0.5), int(y + 0.5)
}

// EncodeScreenshot captures and encodes a JPEG frame suitable for vision models.
func EncodeScreenshot(driver core.Driver) (jpeg []byte, info *core.PlatformInfo, err error) {
	if driver == nil {
		return nil, nil, fmt.Errorf("no driver")
	}
	raw, err := driver.Screenshot()
	if err != nil {
		return nil, nil, err
	}
	jpeg, err = mirror.EncodeScreenFrame(raw, mirror.StreamMaxWidth, mirror.DefaultJPEGQuality)
	if err != nil {
		return nil, nil, err
	}
	return jpeg, driver.GetPlatformInfo(), nil
}
