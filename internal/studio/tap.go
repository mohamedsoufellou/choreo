package studio

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

type TapRequest struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func (s *Server) handleTap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no device attached"})
		return
	}

	var req TapRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	x, y := scaleTapCoordinates(driver, req.X, req.Y)

	step := &flow.TapOnPointStep{
		BaseStep: flow.BaseStep{StepType: flow.StepTapOnPoint},
		X:        x,
		Y:        y,
	}

	result, err := s.executeOnDriver(driver, step)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if s.manualRecord.enabled {
		appID := s.resolveForegroundAppID("")
		action := fmt.Sprintf("tapOnPoint: {x: %d, y: %d}", x, y)
		go s.captureAppMapAfterAction(appID, action)
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"msg":    result.Message,
	})
}
