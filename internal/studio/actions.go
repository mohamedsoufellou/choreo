package studio

import (
	"encoding/json"
	"net/http"
	"strings"
)

// ActionRequest is the body for POST /api/action.
type ActionRequest struct {
	Action     string  `json:"action"`
	AppID      string  `json:"appId,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Text       string  `json:"text,omitempty"`
	ClearState bool    `json:"clearState,omitempty"`
	StartX     float64 `json:"startX,omitempty"`
	StartY     float64 `json:"startY,omitempty"`
	EndX       float64 `json:"endX,omitempty"`
	EndY       float64 `json:"endY,omitempty"`
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no device attached"})
		return
	}

	var req ActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	scaleSwipeCoords(driver, &req)
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))

	step, err := stepForAction(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	result, err := s.executeOnDriver(driver, step)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if s.manualRecord.enabled {
		appID := s.resolveForegroundAppID(strings.TrimSpace(req.AppID))
		go s.captureAppMapAfterAction(appID, manualActionFromStep(step))
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": result.Message,
		"action":  req.Action,
	})
}
