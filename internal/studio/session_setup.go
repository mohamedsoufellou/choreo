package studio

import (
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
)

func ensureTapSession(driver core.Driver) error {
	return devicectl.EnsureTapSession(driver)
}
