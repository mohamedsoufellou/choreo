package studio

import (
	"strings"

	"github.com/mohamedsoufellou/choreo/internal/devicectl"
)

func truncate(s string, max int) string {
	return devicectl.Truncate(s, max)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}
