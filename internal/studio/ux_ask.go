package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// normalizeUxAskKind maps LLM / OpenRouter quirks to canonical ask_user kinds.
func normalizeUxAskKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	k = strings.ReplaceAll(k, "-", "_")
	k = strings.ReplaceAll(k, " ", "_")
	switch k {
	case "manual_action", "confirm", "choice", "freeform":
		return k
	case "manual", "manualaction":
		return "manual_action"
	case "confirmation":
		return "confirm"
	case "choices":
		return "choice"
	case "free_form":
		return "freeform"
	default:
		return "manual_action"
	}
}

type UxAskAnswer struct {
	Approved bool   `json:"approved"`
	ChoiceID string `json:"choiceId,omitempty"`
	Text     string `json:"text,omitempty"`
}

var uxAsks sync.Map // map[string]chan UxAskAnswer

func (s *Server) waitForUxAsk(ctx context.Context, askID string, emit *agentEmitter) (UxAskAnswer, error) {
	ch := make(chan UxAskAnswer, 1)
	uxAsks.Store(askID, ch)
	defer uxAsks.Delete(askID)

	emit.send(map[string]any{
		"type":    "status",
		"phase":   "confirm",
		"message": "Waiting for your help…",
	})

	select {
	case ans := <-ch:
		return ans, nil
	case <-time.After(10 * time.Minute):
		return UxAskAnswer{}, fmt.Errorf("help request timed out after 10 minutes")
	case <-ctx.Done():
		return UxAskAnswer{}, ctx.Err()
	}
}

func (s *Server) handleUxAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       string `json:"id"`
		Approved bool   `json:"approved"`
		ChoiceID string `json:"choiceId,omitempty"`
		Text     string `json:"text,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	v, ok := uxAsks.Load(req.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "help request not found or expired"})
		return
	}
	ch, ok := v.(chan UxAskAnswer)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "invalid help state"})
		return
	}
	ans := UxAskAnswer{Approved: req.Approved, ChoiceID: req.ChoiceID, Text: req.Text}
	select {
	case ch <- ans:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusConflict, map[string]string{"error": "help request already resolved"})
	}
}
