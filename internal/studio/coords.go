package studio

import (
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
)

func scaleTapCoordinates(driver core.Driver, x, y float64) (int, int) {
	return devicectl.ScaleTapCoordinates(driver, x, y)
}
