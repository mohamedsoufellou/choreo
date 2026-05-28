package studio

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mohamedsoufellou/choreo/pkg/config"
)

const agentUsageMaxHistory = 50

type modelPricing struct {
	InputPer1M      float64
	OutputPer1M     float64
	CacheReadPer1M  float64
	CacheWritePer1M float64
}

var modelPricingTable = map[string]modelPricing{
	"deepseek/deepseek-v4-flash:free": {0, 0, 0, 0},
	"deepseek/deepseek-v4-flash":      {0.11, 0.22, 0.02, 0},
	"deepseek/deepseek-v4-pro":        {0.27, 1.10, 0.05, 0},
	"anthropic/claude-3.5-haiku":      {0.80, 4.0, 0.08, 0},
	"anthropic/claude-3.5-sonnet":     {3.0, 15.0, 0.30, 0},
	"anthropic/claude-sonnet-4":       {3.0, 15.0, 0.30, 0},
	"anthropic/claude-opus-4":         {15.0, 75.0, 1.50, 0},
	"google/gemini-2.0-flash-001":     {0.10, 0.40, 0.025, 0},
	"openai/gpt-4o-mini":              {0.15, 0.60, 0.075, 0},
	"openai/gpt-4o":                   {2.50, 10.0, 1.25, 0},
	"claude-sonnet-4-20250514":        {3.0, 15.0, 0.30, 3.75},
	"claude-opus-4-20250514":          {15.0, 75.0, 1.50, 18.75},
	"claude-3-5-sonnet-20241022":      {3.0, 15.0, 0.30, 3.75},
	"claude-3-5-haiku-20241022":       {0.80, 4.0, 0.08, 1.0},
}

type AgentLLMUsageTotals struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	EstimatedCostUSD         float64 `json:"estimatedCostUsd"`
	RequestCount             int     `json:"requestCount"`
}

type AgentLLMUsageStep struct {
	At                       time.Time `json:"at"`
	Iteration                int       `json:"iteration"`
	Model                    string    `json:"model"`
	Provider                 string    `json:"provider"`
	InputTokens              int       `json:"inputTokens"`
	OutputTokens             int       `json:"outputTokens"`
	CacheReadInputTokens     int       `json:"cacheReadInputTokens,omitempty"`
	CacheCreationInputTokens int       `json:"cacheCreationInputTokens,omitempty"`
	EstimatedCostUSD         float64   `json:"estimatedCostUsd"`
	ReportedCostUSD          *float64  `json:"reportedCostUsd,omitempty"`
	DurationMs               int64     `json:"durationMs,omitempty"`
}

type AgentLLMUsageSession struct {
	ID        string              `json:"id"`
	StartedAt time.Time           `json:"startedAt"`
	EndedAt   *time.Time          `json:"endedAt,omitempty"`
	Provider  string              `json:"provider"`
	Model     string              `json:"model"`
	Steps     []AgentLLMUsageStep `json:"steps"`
	Totals    AgentLLMUsageTotals `json:"totals"`
}

type AgentUsageResponse struct {
	Current *AgentLLMUsageSession  `json:"current,omitempty"`
	History []AgentLLMUsageSession `json:"history"`
	AllTime AgentLLMUsageTotals    `json:"allTime"`
}

type agentUsageStore struct {
	mu      sync.Mutex
	current *AgentLLMUsageSession
	history []AgentLLMUsageSession
	allTime AgentLLMUsageTotals
}

func (s *Server) agentUsagePath() string {
	return filepath.Join(config.GetHome(), "agent-usage-log.json")
}

func (s *Server) loadAgentUsageFromDisk() {
	if s.agentUsage == nil {
		s.agentUsage = &agentUsageStore{}
	}
	data, err := os.ReadFile(s.agentUsagePath())
	if err != nil {
		return
	}
	var persisted struct {
		History []AgentLLMUsageSession `json:"history"`
		AllTime AgentLLMUsageTotals    `json:"allTime"`
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		return
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	s.agentUsage.history = persisted.History
	s.agentUsage.allTime = persisted.AllTime
}

func (s *Server) persistAgentUsage() {
	if s.agentUsage == nil {
		return
	}
	s.agentUsage.mu.Lock()
	payload := struct {
		History []AgentLLMUsageSession `json:"history"`
		AllTime AgentLLMUsageTotals    `json:"allTime"`
	}{
		History: append([]AgentLLMUsageSession(nil), s.agentUsage.history...),
		AllTime: s.agentUsage.allTime,
	}
	s.agentUsage.mu.Unlock()

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	path := s.agentUsagePath()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o600)
}

func (s *Server) beginAgentUsageSession(provider, model string) {
	if s.agentUsage == nil {
		s.agentUsage = &agentUsageStore{}
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	now := time.Now().UTC()
	s.agentUsage.current = &AgentLLMUsageSession{
		ID:        now.Format("20060102T150405.000") + "-" + randomUsageID(),
		StartedAt: now,
		Provider:  provider,
		Model:     model,
		Steps:     nil,
	}
}

func randomUsageID() string {
	return fmt.Sprintf("%06d", time.Now().UnixNano()%1_000_000)
}

func (s *Server) currentAgentUsageTotals() AgentLLMUsageTotals {
	if s.agentUsage == nil {
		return AgentLLMUsageTotals{}
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	if s.agentUsage.current == nil {
		return AgentLLMUsageTotals{}
	}
	return sumUsageSteps(s.agentUsage.current.Steps)
}

func (s *Server) endAgentUsageSession() {
	if s.agentUsage == nil {
		return
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	if s.agentUsage.current == nil {
		return
	}
	now := time.Now().UTC()
	s.agentUsage.current.EndedAt = &now
	s.agentUsage.current.Totals = sumUsageSteps(s.agentUsage.current.Steps)
	s.agentUsage.history = append([]AgentLLMUsageSession{*s.agentUsage.current}, s.agentUsage.history...)
	if len(s.agentUsage.history) > agentUsageMaxHistory {
		s.agentUsage.history = s.agentUsage.history[:agentUsageMaxHistory]
	}
	mergeTotals(&s.agentUsage.allTime, s.agentUsage.current.Totals)
	s.agentUsage.current = nil
	go s.persistAgentUsage()
}

func (s *Server) recordAgentLLMStep(iteration int, provider, model string, usage anthropicUsage, reportedCost *float64, duration time.Duration) AgentLLMUsageStep {
	step := AgentLLMUsageStep{
		At:                       time.Now().UTC(),
		Iteration:                iteration,
		Model:                    model,
		Provider:                 provider,
		InputTokens:              usage.InputTokens,
		OutputTokens:             usage.OutputTokens,
		CacheReadInputTokens:     usage.CacheReadInputTokens,
		CacheCreationInputTokens: usage.CacheCreationInputTokens,
		EstimatedCostUSD:         estimateLLMCostUSD(model, usage),
		ReportedCostUSD:          reportedCost,
	}
	if duration > 0 {
		step.DurationMs = duration.Milliseconds()
	}
	if reportedCost != nil && *reportedCost > 0 {
		step.EstimatedCostUSD = *reportedCost
	}

	if s.agentUsage == nil {
		s.agentUsage = &agentUsageStore{}
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	if s.agentUsage.current != nil {
		s.agentUsage.current.Steps = append(s.agentUsage.current.Steps, step)
		s.agentUsage.current.Totals = sumUsageSteps(s.agentUsage.current.Steps)
	}
	return step
}

func (s *Server) agentUsageSnapshot() AgentUsageResponse {
	if s.agentUsage == nil {
		s.agentUsage = &agentUsageStore{}
	}
	s.agentUsage.mu.Lock()
	defer s.agentUsage.mu.Unlock()
	resp := AgentUsageResponse{
		History: append([]AgentLLMUsageSession(nil), s.agentUsage.history...),
		AllTime: s.agentUsage.allTime,
	}
	if s.agentUsage.current != nil {
		cur := *s.agentUsage.current
		cur.Totals = sumUsageSteps(cur.Steps)
		resp.Current = &cur
	}
	return resp
}

func (s *Server) clearAgentUsageHistory() {
	if s.agentUsage == nil {
		s.agentUsage = &agentUsageStore{}
	}
	s.agentUsage.mu.Lock()
	s.agentUsage.history = nil
	s.agentUsage.allTime = AgentLLMUsageTotals{}
	cur := s.agentUsage.current
	s.agentUsage.mu.Unlock()
	go s.persistAgentUsage()
	_ = cur
}

func sumUsageSteps(steps []AgentLLMUsageStep) AgentLLMUsageTotals {
	var totals AgentLLMUsageTotals
	for _, step := range steps {
		totals.InputTokens += step.InputTokens
		totals.OutputTokens += step.OutputTokens
		totals.CacheReadInputTokens += step.CacheReadInputTokens
		totals.CacheCreationInputTokens += step.CacheCreationInputTokens
		totals.EstimatedCostUSD += step.EstimatedCostUSD
		totals.RequestCount++
	}
	totals.EstimatedCostUSD = roundUSD(totals.EstimatedCostUSD)
	return totals
}

func mergeTotals(dst *AgentLLMUsageTotals, add AgentLLMUsageTotals) {
	dst.InputTokens += add.InputTokens
	dst.OutputTokens += add.OutputTokens
	dst.CacheReadInputTokens += add.CacheReadInputTokens
	dst.CacheCreationInputTokens += add.CacheCreationInputTokens
	dst.EstimatedCostUSD = roundUSD(dst.EstimatedCostUSD + add.EstimatedCostUSD)
	dst.RequestCount += add.RequestCount
}

func estimateLLMCostUSD(model string, usage anthropicUsage) float64 {
	p, ok := lookupModelPricing(model)
	if !ok {
		return 0
	}
	cost := float64(usage.InputTokens) / 1e6 * p.InputPer1M
	cost += float64(usage.OutputTokens) / 1e6 * p.OutputPer1M
	cost += float64(usage.CacheReadInputTokens) / 1e6 * p.CacheReadPer1M
	cost += float64(usage.CacheCreationInputTokens) / 1e6 * p.CacheWritePer1M
	return roundUSD(cost)
}

func lookupModelPricing(model string) (modelPricing, bool) {
	if p, ok := modelPricingTable[model]; ok {
		return p, true
	}
	base := strings.Split(model, ":")[0]
	if p, ok := modelPricingTable[base]; ok {
		return p, true
	}
	return modelPricing{}, false
}

func roundUSD(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func emitLLMUsage(emit *agentEmitter, step AgentLLMUsageStep, sessionTotals AgentLLMUsageTotals) {
	if emit == nil {
		return
	}
	emit.send(map[string]any{
		"type":                     "llm_usage",
		"step":                     step,
		"sessionTotals":            sessionTotals,
		"inputTokens":              step.InputTokens,
		"outputTokens":             step.OutputTokens,
		"cacheReadInputTokens":     step.CacheReadInputTokens,
		"cacheCreationInputTokens": step.CacheCreationInputTokens,
		"estimatedCostUsd":         step.EstimatedCostUSD,
		"model":                    step.Model,
		"provider":                 step.Provider,
		"iteration":                step.Iteration,
		"durationMs":               step.DurationMs,
	})
}

func (s *Server) handleAgentUsage(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.agentUsageSnapshot())
	case http.MethodDelete:
		s.clearAgentUsageHistory()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
