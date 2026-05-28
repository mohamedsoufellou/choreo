package studio

import (
	"strings"

	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"github.com/mohamedsoufellou/choreo/pkg/core"
)

func detectForegroundAppID(driver core.Driver) string {
	return devicectl.DetectForegroundAppID(driver)
}

func (s *Server) resolveForegroundAppID(preferred string) string {
	if id := strings.TrimSpace(preferred); id != "" {
		return id
	}
	driver, info, attached := s.session.driverSnapshot()
	if attached && info != nil {
		if id := strings.TrimSpace(info.AppID); id != "" {
			return id
		}
	}
	if attached {
		if id := detectForegroundAppID(driver); id != "" {
			return id
		}
	}
	return ""
}
