package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type UxExploreRequest struct {
	Mission string `json:"mission,omitempty"`
	Mode    string `json:"mode,omitempty"` // open | mission | deep_review | turbo
	Turbo   bool   `json:"turbo,omitempty"`
	AppID   string `json:"appId,omitempty"`
}

var (
	uxExploreMu     sync.Mutex
	uxExploreCancel context.CancelFunc
)

func (s *Server) persistUxCheckpoint(session *uxSessionState, actx AgentContext) {
	if session == nil {
		return
	}
	if session.isTurbo() {
		s.persistUxCheckpointDebounced(session, actx)
		return
	}
	s.writeUxCheckpoint(session, actx)
}

func (s *Server) persistUxCheckpointDebounced(session *uxSessionState, actx AgentContext) {
	const debounce = 5 * time.Second
	s.uxCheckpointMu.Lock()
	if time.Since(s.uxCheckpointAt) < debounce {
		s.uxCheckpointMu.Unlock()
		return
	}
	s.uxCheckpointAt = time.Now()
	s.uxCheckpointMu.Unlock()
	s.writeUxCheckpoint(session, actx)
}

func (s *Server) writeUxCheckpoint(session *uxSessionState, actx AgentContext) {
	if session == nil {
		return
	}
	knownScreens := 0
	if m, _, err := s.loadAppMapForContext(actx); err == nil && m != nil {
		knownScreens = len(m.Screens)
	}
	scores := computeUxScores(session, knownScreens)
	session.setScores(scores)
	report := session.buildReport(s.opts.RootDir, "")
	report.Scores = scores
	report.Status = "in_progress"
	_, _ = saveUxReport(s.opts.RootDir, report)
}

func (s *Server) handleUxExplore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	settingsMu.Lock()
	st, err := LoadSettings()
	settingsMu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(st.EffectiveAPIKey()) == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "LLM API key not configured. Open Settings to add one."})
		return
	}

	driver, _, attached := s.session.driverSnapshot()
	if !attached || driver == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no device attached"})
		return
	}

	var req UxExploreRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, agentMaxBodyBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	mode := parseUxExploreMode(req.Mode, req.Mission)
	if mode == UxModeDeepReview && strings.TrimSpace(req.Mission) == "" {
		req.Mission = "Check my app for bugs, broken navigation, and UX issues"
	}

	appID := strings.TrimSpace(req.AppID)
	if appID == "" {
		if pi := driver.GetPlatformInfo(); pi != nil {
			appID = pi.AppID
		}
	}

	uxExploreMu.Lock()
	if uxExploreCancel != nil {
		uxExploreMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "UX exploration already running"})
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	uxExploreCancel = cancel
	uxExploreMu.Unlock()
	defer func() {
		uxExploreMu.Lock()
		uxExploreCancel = nil
		uxExploreMu.Unlock()
		cancel()
	}()

	session := newUxSession(appID, strings.TrimSpace(req.Mission), mode, req.Turbo)
	actx := s.buildUxAgentContext(appID)
	setUxActiveRun(session, actx)
	defer clearUxActiveRun()

	s.uxExploreMu.Lock()
	s.uxExploreActive = true
	s.uxExploreMode = mode
	s.uxExploreTurbo = session.isTurbo()
	s.uxExploreMu.Unlock()
	defer func() {
		s.uxExploreMu.Lock()
		s.uxExploreActive = false
		s.uxExploreMode = ""
		s.uxExploreTurbo = false
		s.uxExploreMu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming not supported"})
		return
	}

	emit := &agentEmitter{w: w, flusher: flusher}
	emit.send(map[string]any{
		"type":      "status",
		"phase":     "started",
		"message":   "UX Explorer connected",
		"sessionId": session.sessionID,
		"mode":      string(mode),
	})

	s.persistUxCheckpoint(session, actx)

	s.resetAgentJournal()
	s.beginAgentChatLLM(st.EffectiveProvider(), st.EffectiveModel())
	defer s.endAgentChatLLM()

	provider := st.EffectiveProvider()
	model := st.EffectiveModel()
	apiKey := st.EffectiveAPIKey()

	var loopErr error
	select {
	case <-ctx.Done():
		loopErr = ctx.Err()
	default:
		loopErr = s.runUxAgentLoop(r, apiKey, model, provider, session, actx, emit)
	}

	// Persist latest in-memory session on any exit (finish, stop, disconnect).
	s.writeUxCheckpoint(session, actx)
	s.finalizeInterruptedUxSession(r, session, actx, provider, model, apiKey, emit)

	if loopErr != nil && loopErr != context.Canceled {
		emit.send(map[string]any{"type": "error", "message": loopErr.Error()})
	}
	emit.send(map[string]any{"type": "done"})
	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func (s *Server) buildUxAgentContext(appID string) AgentContext {
	actx := AgentContext{
		WorkspaceRoot: s.opts.RootDir,
		AppID:         appID,
		Attached:      true,
	}
	driver, _, attached := s.session.driverSnapshot()
	if attached && driver != nil {
		if pi := driver.GetPlatformInfo(); pi != nil {
			actx.PlatformInfo = &AgentPlatformInfo{
				Platform:   pi.Platform,
				OSVersion:  pi.OSVersion,
				DeviceName: pi.DeviceName,
				DeviceID:   pi.DeviceID,
				AppID:      pi.AppID,
			}
			if actx.AppID == "" {
				actx.AppID = pi.AppID
			}
		}
	}
	return actx
}

func (s *Server) handleUxStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uxExploreMu.Lock()
	cancel := uxExploreCancel
	uxExploreMu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleUxReports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id != "" {
		report, err := loadUxReport(s.opts.RootDir, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, report)
		return
	}
	reports, err := listUxReports(s.opts.RootDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func registerUxReportStatic(mux *http.ServeMux, root string) {
	dir := uxReportsRoot(root)
	mux.Handle("/ux-reports/", http.StripPrefix("/ux-reports/", http.FileServer(http.Dir(dir))))
}

func uxReportRelPath(sessionID string) string {
	return filepath.Join(uxReportsDir, sessionID+".yaml")
}
