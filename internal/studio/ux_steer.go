package studio

import (
	"encoding/json"
	"net/http"
)

type uxSteerRequest struct {
	Message string `json:"message"`
}

func (s *Server) handleUxSteer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req uxSteerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, agentMaxBodyBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !enqueueUxSteerMessage(req.Message) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "no UX exploration running"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
