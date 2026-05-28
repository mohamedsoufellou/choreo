package studio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

// ManualCaptureEntry is one manual discovery snapshot saved to the app map.
type ManualCaptureEntry struct {
	At       string `json:"at" yaml:"at"`
	Screen   string `json:"screen" yaml:"screen"`
	Action   string `json:"action,omitempty" yaml:"action,omitempty"`
	Elements int    `json:"elements,omitempty" yaml:"elements,omitempty"`
	Source   string `json:"source" yaml:"source"`
}

type manualRecordState struct {
	enabled bool
}

type appMapCaptureRequest struct {
	AppID  string `json:"appId"`
	Action string `json:"action"`
}

func (s *Server) handleAppMapRecord(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Enabled bool   `json:"enabled"`
		AppID   string `json:"appId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.manualRecord.enabled = req.Enabled
	if req.Enabled {
		s.journalSetLastScreenKey("")
		s.journalSetLastAction("")
		appID := s.resolveForegroundAppID(strings.TrimSpace(req.AppID))
		if appID != "" {
			go func() {
				result, err := s.captureAppMap(appID, "", "manual")
				if err != nil {
					s.session.emit(Event{Type: "log", Message: "Discovery capture failed: " + err.Error()})
					return
				}
				screen, _ := result["screen"].(string)
				s.session.emit(Event{
					Type:    "discovery_capture",
					Message: fmt.Sprintf("Recording started — screen: %s", screen),
				})
			}()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": req.Enabled,
	})
}

func (s *Server) handleAppMapCapture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req appMapCaptureRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := s.captureAppMap(req.AppID, strings.TrimSpace(req.Action), "manual")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) captureAppMapAfterAction(appID, action string) {
	if !s.manualRecord.enabled {
		return
	}
	time.Sleep(400 * time.Millisecond)
	result, err := s.captureAppMap(appID, action, "manual")
	if err != nil {
		s.session.emit(Event{Type: "log", Message: "Discovery capture failed: " + err.Error()})
		return
	}
	screen, _ := result["screen"].(string)
	s.session.emit(Event{
		Type:    "discovery_capture",
		Message: fmt.Sprintf("Recorded screen: %s", screen),
	})
}

func (s *Server) captureAppMap(appID, action, source string) (map[string]any, error) {
	driver, info, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		return nil, fmt.Errorf("no device attached")
	}

	resolvedAppID := s.resolveForegroundAppID(appID)
	actx := AgentContext{AppID: resolvedAppID, Attached: true}
	if info != nil {
		actx.PlatformInfo = &AgentPlatformInfo{
			Platform:   info.Platform,
			OSVersion:  info.OSVersion,
			DeviceName: info.DeviceName,
			DeviceID:   info.DeviceID,
			AppID:      resolvedAppID,
		}
		if resolvedAppID != "" {
			info.AppID = resolvedAppID
		}
	}

	if action != "" {
		s.journalSetLastAction(action)
	}

	elements := []DiscoveredElement{}
	var hierarchyActivity, hierarchyScreen string
	if raw, err := driver.Hierarchy(); err == nil {
		elements, hierarchyActivity, hierarchyScreen = parseHierarchy(raw)
	}

	deviceCtx, _ := s.toolGetDeviceContext(actx)
	deviceMap, _ := deviceCtx.(map[string]any)
	deviceMap = mergeDeviceScreenContext(deviceMap, hierarchyActivity, hierarchyScreen)

	screenKey, _, err := s.updateAppMapFromObservation(actx, elements, deviceMap, source)
	if err != nil {
		return nil, err
	}

	if err := s.appendManualCapture(actx, screenKey, action, len(elements), source); err != nil {
		return nil, err
	}

	return map[string]any{
		"screen":        screenKey,
		"elementCount":  len(elements),
		"action":        action,
		"screenSummary": compactScreenSummary(screenKey, ScreenEntry{Elements: elements}),
		"file":          relWorkspacePath(s.opts.RootDir, appMapPath(s.opts.RootDir, s.resolveAppID(actx))),
	}, nil
}

func (s *Server) appendManualCapture(actx AgentContext, screen, action string, elementCount int, source string) error {
	m, path, err := s.loadAppMapForContext(actx)
	if err != nil {
		return err
	}
	entry := ManualCaptureEntry{
		At:       time.Now().UTC().Format(time.RFC3339),
		Screen:   screen,
		Action:   action,
		Elements: elementCount,
		Source:   source,
	}
	m.ManualLog = append(m.ManualLog, entry)
	if len(m.ManualLog) > 200 {
		m.ManualLog = m.ManualLog[len(m.ManualLog)-200:]
	}
	if action != "" && len(m.Nav) > 0 {
		last := &m.Nav[len(m.Nav)-1]
		if last.Source == "" {
			last.Source = source
		}
	}
	return saveAppMap(path, m)
}

func manualActionFromStep(step flow.Step) string {
	switch s := step.(type) {
	case *flow.TapOnPointStep:
		return fmt.Sprintf("tapOnPoint: {x: %d, y: %d}", s.X, s.Y)
	case *flow.SwipeStep:
		if s.StartX != 0 || s.StartY != 0 || s.EndX != 0 || s.EndY != 0 {
			return fmt.Sprintf("swipe: {startX: %d, startY: %d, endX: %d, endY: %d}", s.StartX, s.StartY, s.EndX, s.EndY)
		}
		if s.Direction != "" {
			return "swipe: " + s.Direction
		}
	}
	return step.Describe()
}
