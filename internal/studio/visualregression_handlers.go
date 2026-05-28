package studio

import (
	"encoding/json"
	"net/http"

	"github.com/mohamedsoufellou/choreo/internal/visualregression"
	"github.com/mohamedsoufellou/choreo/pkg/config"
)

// handleBaselinesRouter dispatches GET/DELETE for /api/baselines
func (s *Server) handleBaselinesRouter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleBaselines(w, r)
	case http.MethodDelete:
		s.handleBaselinesDelete(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleVisualRegressionConfigRouter dispatches GET/PUT for /api/visual-regression/config
func (s *Server) handleVisualRegressionConfigRouter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleVisualRegressionConfig(w, r)
	case http.MethodPut:
		s.handleVisualRegressionConfigUpdate(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleBaselines lists all baseline keys stored on disk.
func (s *Server) handleBaselines(w http.ResponseWriter, r *http.Request) {
	store := visualregression.NewBaselineStore(config.GetHome())
	keys, err := store.ListBaselines()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if keys == nil {
		keys = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"baselines": keys})
}

// handleBaselinesUpdate updates (or creates) a baseline from a screenshot on disk.
// POST /api/baselines/update
func (s *Server) handleBaselinesUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Key            string `json:"key"`
		ScreenshotPath string `json:"screenshot_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.Key == "" || req.ScreenshotPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key and screenshot_path are required"})
		return
	}
	store := visualregression.NewBaselineStore(config.GetHome())
	if err := store.UpdateBaseline(req.Key, req.ScreenshotPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleBaselinesDelete deletes a baseline by key.
func (s *Server) handleBaselinesDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.Key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key is required"})
		return
	}
	store := visualregression.NewBaselineStore(config.GetHome())
	if err := store.DeleteBaseline(req.Key); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleVisualRegressionConfig returns the current visual regression configuration.
func (s *Server) handleVisualRegressionConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := visualregression.LoadConfig(config.GetHome())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// handleVisualRegressionConfigUpdate saves the visual regression configuration.
func (s *Server) handleVisualRegressionConfigUpdate(w http.ResponseWriter, r *http.Request) {
	var cfg visualregression.Config
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if err := visualregression.SaveConfig(config.GetHome(), cfg); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}
