package studio

import (
	"fmt"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/core"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
)

func (s *Server) attach(req AttachRequest) (*AttachResponse, error) {
	if req.DeviceID == "" {
		return nil, fmt.Errorf("deviceId is required")
	}

	cfg := s.session.configSnapshot()
	if cfg == nil || cfg.CreateDriver == nil {
		return nil, fmt.Errorf("studio driver factory not configured")
	}

	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if platform == "" {
		platform = inferPlatform(req.DeviceID)
	}
	if platform == "" {
		return nil, fmt.Errorf("could not infer platform; set platform explicitly")
	}

	driverName := strings.TrimSpace(req.Driver)
	if driverName == "" {
		driverName = cfg.Driver
	}

	attachCfg := *cfg
	attachCfg.Platform = platform
	attachCfg.Driver = driverName

	driver, cleanup, info, err := cfg.CreateDriver(&attachCfg, req.DeviceID)
	if err != nil {
		return nil, err
	}

	s.session.setDriver(driver, cleanup, info)
	if err := ensureTapSession(driver); err != nil {
		s.session.detach()
		return nil, err
	}
	if appID := detectForegroundAppID(driver); appID != "" && info != nil {
		info.AppID = appID
		// Fetch the installed version so the UI can display it
		if info.AppVersion == "" {
			type appVersionReader interface{ GetAppVersion(string) string }
			if vr, ok := core.Unwrap(driver).(appVersionReader); ok {
				info.AppVersion = vr.GetAppVersion(appID)
			}
		}
	}
	s.session.emit(Event{
		Type:    "attach",
		Message: fmt.Sprintf("Attached to %s (%s)", req.DeviceID, platform),
	})
	return &AttachResponse{PlatformInfo: info}, nil
}

func inferPlatform(deviceID string) string {
	if strings.HasPrefix(deviceID, "emulator-") {
		return "android"
	}
	if simulator.IsSimulator(deviceID) {
		return "ios"
	}
	return ""
}
