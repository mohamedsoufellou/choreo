package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/networklog"
	"github.com/mohamedsoufellou/choreo/internal/studio/proxy"
	"nhooyr.io/websocket"
)

func (s *Server) networkSupported() bool {
	if s.proxy != nil {
		return true
	}
	driver, _, attached := s.session.driverSnapshot()
	return attached && driver != nil && FindNetworkLogProvider(driver) != nil
}

func (s *Server) collectNetworkEntries() []networklog.Entry {
	s.networkMu.Lock()
	defer s.networkMu.Unlock()

	entries := make([]networklog.Entry, 0, len(s.networkBuf.Snapshot()))
	seen := make(map[string]struct{})

	for _, e := range s.networkBuf.Snapshot() {
		entries = append(entries, e)
		seen[e.ID] = struct{}{}
	}

	driver, _, attached := s.session.driverSnapshot()
	if attached && driver != nil {
		if provider := FindNetworkLogProvider(driver); provider != nil {
			cdpEntries, next := provider.NetworkLogSnapshotSince(s.cdpSince)
			s.cdpSince = next
			for _, e := range cdpEntries {
				if _, ok := seen[e.ID]; ok {
					continue
				}
				entries = append(entries, e)
				seen[e.ID] = struct{}{}
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].StartedAt < entries[j].StartedAt
	})

	return entries
}

func (s *Server) collectNetworkSince(since int) ([]networklog.Entry, int) {
	all := s.collectNetworkEntries()
	if since < 0 {
		since = 0
	}
	if since >= len(all) {
		return nil, len(all)
	}
	out := make([]networklog.Entry, len(all)-since)
	copy(out, all[since:])
	return out, len(all)
}

func (s *Server) clearNetworkEntries() {
	s.networkMu.Lock()
	s.cdpSince = 0
	s.networkMu.Unlock()

	s.networkBuf.Clear()
	if s.findings != nil {
		s.findings.clear()
	}
	driver, _, attached := s.session.driverSnapshot()
	if attached && driver != nil {
		if provider := FindNetworkLogProvider(driver); provider != nil {
			provider.ClearNetworkLog()
		}
	}
}

// handleNetworkWS streams new network log entries to the client.
func (s *Server) handleNetworkWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	ctx := r.Context()
	since := 0
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	sendStatus := func() error {
		payload := map[string]any{
			"type":      "network_status",
			"supported": s.networkSupported(),
		}
		if s.proxy != nil {
			payload["proxy"] = s.proxy.Info()
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = conn.Write(writeCtx, websocket.MessageText, data)
		cancel()
		return err
	}
	if err := sendStatus(); err != nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			entries, next := s.collectNetworkSince(since)
			since = next
			if len(entries) == 0 {
				continue
			}
			data, err := json.Marshal(map[string]any{
				"type":    "network_batch",
				"entries": entries,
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

func (s *Server) handleNetworkClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.clearNetworkEntries()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleNetworkSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	payload := map[string]any{
		"supported": s.networkSupported(),
		"entries":   s.collectNetworkEntries(),
	}
	if s.proxy != nil {
		payload["proxy"] = s.proxy.Info()
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleNetworkProxyInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.proxy == nil {
		writeJSON(w, http.StatusOK, map[string]any{"running": false})
		return
	}
	writeJSON(w, http.StatusOK, s.proxy.Info())
}

func (s *Server) handleNetworkProxyCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || s.proxy == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	data, err := os.ReadFile(s.proxy.CertPath())
	if err != nil {
		http.Error(w, "cert unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="choreo-studio-ca.crt"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleNetworkProxyInstallCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.proxy == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "proxy not running"})
		return
	}
	certPath := s.proxy.CertPath()
	installed, simErr := proxy.InstallSimulatorCA(certPath)
	macTrusted, macErr := proxy.TrustMacCA(certPath)
	result := map[string]any{
		"status":  "ok",
		"message": "CA installed on booted iOS simulator and Mac keychain",
		"cert":    proxy.CertStatusFor(certPath),
	}
	if !installed && simErr != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":   "failed to install cert on booted simulator",
			"details": simErr,
		})
		return
	}
	if !macTrusted && macErr != "" {
		result["macCertError"] = macErr
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleNetworkProxySetupIOS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	result, err := s.setupIOSNetworkCapture()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) setupIOSNetworkCapture() (map[string]any, error) {
	if s.proxy == nil {
		return nil, fmt.Errorf("proxy not running")
	}

	result := map[string]any{"status": "ok", "steps": []string{}}
	steps := []string{}
	certPath := s.proxy.CertPath()

	if installed, simErr := proxy.InstallSimulatorCA(certPath); installed {
		steps = append(steps, "CA cert installed on simulator")
	} else if simErr != "" {
		result["certError"] = simErr
	}

	if trusted, macErr := proxy.TrustMacCA(certPath); trusted {
		steps = append(steps, "CA cert trusted on Mac login keychain")
	} else if macErr != "" {
		result["macCertError"] = macErr
	}
	result["cert"] = proxy.CertStatusFor(certPath)

	macStatus, err := s.proxy.EnableMacProxy()
	if err != nil {
		return nil, err
	}
	steps = append(steps, fmt.Sprintf("Mac proxy enabled on %q", macStatus.Service))
	result["steps"] = steps
	result["macProxy"] = macStatus
	result["message"] = "Network capture active — use your app in the simulator"
	return result, nil
}

func (s *Server) autoSetupIOSNetworkCapture() {
	if result, err := s.setupIOSNetworkCapture(); err != nil {
		fmt.Printf("  ⚠ Network capture setup failed: %v\n", err)
		return
	} else if msg, _ := result["message"].(string); msg != "" {
		fmt.Printf("  ✓ %s\n", msg)
	}
}

func (s *Server) teardownNetworkCapture() {
	if s.proxy != nil {
		_ = s.proxy.DisableMacProxy()
	}
}

func (s *Server) handleNetworkProxyEnableMac(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.proxy == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "proxy not running"})
		return
	}
	status, err := s.proxy.EnableMacProxy()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "macProxy": status})
}

func (s *Server) handleNetworkProxyDisableMac(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.proxy == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if err := s.proxy.DisableMacProxy(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"macProxy": s.proxy.Info().MacProxy,
	})
}
