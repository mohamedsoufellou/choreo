package studio

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/networklog"
	"github.com/mohamedsoufellou/choreo/internal/securityscan"
	"nhooyr.io/websocket"
)

type findingsStore struct {
	mu      sync.RWMutex
	byReq   map[string][]securityscan.Finding
	all     []securityscan.Finding
	seenReq map[string]struct{}
}

func newFindingsStore() *findingsStore {
	return &findingsStore{
		byReq:   make(map[string][]securityscan.Finding),
		seenReq: make(map[string]struct{}),
	}
}

func (f *findingsStore) scanEntry(entry networklog.Entry) []securityscan.Finding {
	if entry.Status == 0 && !entry.Failed {
		return nil
	}
	f.mu.Lock()
	if _, ok := f.seenReq[entry.ID]; ok {
		f.mu.Unlock()
		return nil
	}
	f.seenReq[entry.ID] = struct{}{}
	f.mu.Unlock()

	findings := securityscan.Scan(entry)
	if len(findings) == 0 {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byReq[entry.ID] = findings
	f.all = append(f.all, findings...)
	return findings
}

func (f *findingsStore) snapshot() []securityscan.Finding {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]securityscan.Finding, len(f.all))
	copy(out, f.all)
	return out
}

func (f *findingsStore) forRequest(id string) []securityscan.Finding {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := f.byReq[id]
	if len(out) == 0 {
		return nil
	}
	cp := make([]securityscan.Finding, len(out))
	copy(cp, out)
	return cp
}

func (f *findingsStore) countsByRequest() map[string]map[string]int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make(map[string]map[string]int)
	for reqID, list := range f.byReq {
		counts := make(map[string]int)
		for _, finding := range list {
			counts[string(finding.Severity)]++
		}
		out[reqID] = counts
	}
	return out
}

func (f *findingsStore) clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byReq = make(map[string][]securityscan.Finding)
	f.all = nil
	f.seenReq = make(map[string]struct{})
}

func (s *Server) initSecurityScan() {
	if s.findings == nil {
		s.findings = newFindingsStore()
	}
}

func (s *Server) scanNetworkEntries(entries []networklog.Entry) []securityscan.Finding {
	s.initSecurityScan()
	var batch []securityscan.Finding
	for _, e := range entries {
		if found := s.findings.scanEntry(e); len(found) > 0 {
			batch = append(batch, found...)
		}
	}
	return batch
}

func (s *Server) handleSecurityFindings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.initSecurityScan()
	reqID := r.URL.Query().Get("requestId")
	payload := map[string]any{"findings": s.findings.snapshot()}
	if reqID != "" {
		payload["findings"] = s.findings.forRequest(reqID)
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleSecurityWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx := r.Context()
	since := 0
	findingsSince := 0
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			entries, next := s.collectNetworkSince(since)
			since = next
			newFindings := s.scanNetworkEntries(entries)

			allFindings := s.findings.snapshot()
			if len(newFindings) == 0 && len(allFindings) == findingsSince {
				continue
			}
			findingsSince = len(allFindings)

			data, err := json.Marshal(map[string]any{
				"type":          "security_batch",
				"findings":      newFindings,
				"requestCounts": s.findings.countsByRequest(),
				"totalFindings": len(allFindings),
			})
			if err != nil {
				continue
			}
			writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Write(writeCtx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
