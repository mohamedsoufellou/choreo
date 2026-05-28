package studio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	anthropicMessagesURL      = "https://api.anthropic.com/v1/messages"
	anthropicVersion          = "2023-06-01"
	anthropicBetaPromptCache  = "prompt-caching-2024-07-31"
	agentMaxTokens            = 4096
	agentMaxBodyBytes         = 256 * 1024
	defaultAgentMaxIterations = 64
	agentMaxIterationsCap     = 512
	agentMaxHistoryMsgs       = 6
	agentMaxAnthropicMsgs     = 24
	agentMaxToolResultChars   = 4096
	agentMaxFileContext       = 8 * 1024
)

func agentMaxIterations() int {
	v := strings.TrimSpace(os.Getenv("CHOREO_AGENT_MAX_ITERATIONS"))
	if v == "" {
		return defaultAgentMaxIterations
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return defaultAgentMaxIterations
	}
	if n > agentMaxIterationsCap {
		return agentMaxIterationsCap
	}
	return n
}

func agentMaxIterationsError() string {
	limit := agentMaxIterations()
	return fmt.Sprintf(
		"agent reached maximum iterations (%d). Set CHOREO_AGENT_MAX_ITERATIONS (max %d) to allow more tool steps.",
		limit, agentMaxIterationsCap,
	)
}

// AgentMessage is a chat message from the frontend (simple text).
type AgentMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AgentValidationError mirrors frontend validation errors.
type AgentValidationError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// AgentPlatformInfo is a subset of platform info sent as context.
type AgentPlatformInfo struct {
	Platform   string `json:"platform,omitempty"`
	OSVersion  string `json:"osVersion,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
	DeviceID   string `json:"deviceId,omitempty"`
	AppID      string `json:"appId,omitempty"`
}

// AgentContext carries workspace and editor state for the assistant.
type AgentContext struct {
	ActiveFile       string                 `json:"activeFile,omitempty"`
	FileContent      string                 `json:"fileContent,omitempty"`
	ValidationErrors []AgentValidationError `json:"validationErrors,omitempty"`
	RecentEvents     []Event                `json:"recentEvents,omitempty"`
	Flows            []string               `json:"flows,omitempty"`
	PlatformInfo     *AgentPlatformInfo     `json:"platformInfo,omitempty"`
	WorkspaceRoot    string                 `json:"workspaceRoot,omitempty"`
	AppID            string                 `json:"appId,omitempty"`
	Attached         bool                   `json:"attached,omitempty"`
	Running          bool                   `json:"running,omitempty"`
	CurrentTask      string                 `json:"currentTask,omitempty"`
}

// AgentChatRequest is the body for POST /api/agent/chat.
type AgentChatRequest struct {
	Messages []AgentMessage `json:"messages"`
	Context  AgentContext   `json:"context"`
	Turbo    bool           `json:"turbo,omitempty"`
}

// AgentConfirmRequest is the body for POST /api/agent/confirm.
type AgentConfirmRequest struct {
	ID       string `json:"id"`
	Approved bool   `json:"approved"`
}

var agentConfirms sync.Map // map[string]chan bool

type agentEmitter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func (e *agentEmitter) send(ev map[string]any) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	fmt.Fprintf(e.w, "data: %s\n\n", data)
	e.flusher.Flush()
}

func (s *Server) handleAgentChat(w http.ResponseWriter, r *http.Request) {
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

	var req AgentChatRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, agentMaxBodyBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(req.Messages) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "messages required"})
		return
	}

	req.Context.WorkspaceRoot = s.opts.RootDir

	provider := st.EffectiveProvider()
	model := st.EffectiveModel()
	apiKey := st.EffectiveAPIKey()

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
		"type":    "status",
		"phase":   "started",
		"message": "Connected — starting agent…",
	})
	s.resetAgentJournal()
	s.setAgentChatTurbo(req.Turbo)
	emit.send(map[string]any{
		"type":    "status",
		"phase":   "preparing",
		"message": "Preparing agent context…",
	})
	defer s.setAgentChatTurbo(false)
	s.beginAgentUsageSession(provider, model)
	s.beginAgentChatLLM(provider, model)
	defer func() {
		s.endAgentUsageSession()
		s.endAgentChatLLM()
	}()

	var loopErr error
	switch provider {
	case providerOpenRouter:
		loopErr = s.runOpenRouterAgentLoop(r, apiKey, model, provider, req, emit)
	default:
		loopErr = s.runAnthropicAgentLoop(r, apiKey, model, provider, req, emit)
	}
	if loopErr != nil {
		emit.send(map[string]any{"type": "error", "message": loopErr.Error()})
	}
	emit.send(map[string]any{"type": "done"})
	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func (s *Server) beginAgentChatLLM(provider, model string) {
	s.agentChatMu.Lock()
	defer s.agentChatMu.Unlock()
	s.agentChatProvider = provider
	s.agentChatModel = model
}

func (s *Server) endAgentChatLLM() {
	s.agentChatMu.Lock()
	defer s.agentChatMu.Unlock()
	s.agentChatProvider = ""
	s.agentChatModel = ""
}

func (s *Server) agentVisionEnabled() bool {
	s.agentChatMu.Lock()
	provider := s.agentChatProvider
	model := s.agentChatModel
	s.agentChatMu.Unlock()
	if provider == "" && model == "" {
		return true
	}
	if provider == providerOpenRouter {
		return openRouterModelSupportsVision(model)
	}
	return modelSupportsVision(provider, model)
}

func agentTextOnlySystemNote(provider, model string) string {
	if modelSupportsVision(provider, model) {
		return ""
	}
	return "\n\nVision note: this model is text-only (no screenshots). Prefer get_app_map and cached element lists; avoid observe_screen(force=true)."
}

func (s *Server) handleAgentConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req AgentConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
		return
	}
	v, ok := agentConfirms.Load(req.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "confirmation not found or expired"})
		return
	}
	ch, ok := v.(chan bool)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "invalid confirmation state"})
		return
	}
	select {
	case ch <- req.Approved:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeJSON(w, http.StatusConflict, map[string]string{"error": "confirmation already resolved"})
	}
}
