package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/networklog"
	"github.com/mohamedsoufellou/choreo/internal/studio/assets"
	"github.com/mohamedsoufellou/choreo/internal/studio/proxy"
	"github.com/mohamedsoufellou/choreo/pkg/emulator"
)

// Options configures the studio server.
type Options struct {
	RootDir string
	Config  *StudioConfig
}

// Server serves the studio UI and API.
type Server struct {
	opts      Options
	session   *Session
	http      *http.Server
	runMu     sync.Mutex
	runCancel context.CancelFunc

	networkBuf *networklog.Buffer
	proxy      *proxy.Server
	networkMu  sync.Mutex
	cdpSince   int
	findings   *findingsStore

	agentJournal agentJournalState
	agentUsage   *agentUsageStore

	agentChatMu       sync.Mutex
	agentChatProvider string
	agentChatModel    string

	uxExploreActive bool
	uxExploreMode   UxExploreMode
	uxExploreTurbo  bool
	agentChatTurbo  bool
	uxExploreMu     sync.Mutex

	uxCheckpointMu sync.Mutex
	uxCheckpointAt time.Time

	manualRecord manualRecordState
}

func (s *Server) isUxExploreActive() bool {
	s.uxExploreMu.Lock()
	defer s.uxExploreMu.Unlock()
	return s.uxExploreActive
}

func (s *Server) setAgentChatTurbo(enabled bool) {
	s.uxExploreMu.Lock()
	s.agentChatTurbo = enabled
	s.uxExploreMu.Unlock()
}

func (s *Server) agentTurboEnabled() bool {
	s.uxExploreMu.Lock()
	defer s.uxExploreMu.Unlock()
	return s.uxExploreTurbo || s.agentChatTurbo
}

// Serve starts the studio HTTP server until ctx is cancelled.
func Serve(ctx context.Context, addr string, opts Options) error {
	if opts.Config == nil {
		opts.Config = &StudioConfig{}
	}
	if opts.RootDir == "" {
		opts.RootDir = "."
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// addr might be ":9080"
		if strings.HasPrefix(addr, ":") {
			host = "127.0.0.1"
			port = strings.TrimPrefix(addr, ":")
		} else {
			return fmt.Errorf("invalid addr %q: %w", addr, err)
		}
	} else if host == "" {
		host = "127.0.0.1"
	}
	listenAddr := net.JoinHostPort(host, port)

	s := &Server{
		opts:       opts,
		session:    newSession(opts.Config),
		networkBuf: networklog.NewBuffer(),
		agentUsage: &agentUsageStore{},
	}
	s.loadAgentUsageFromDisk()

	p, err := proxy.New(s.networkBuf, proxy.Config{})
	if err != nil {
		return fmt.Errorf("network proxy: %w", err)
	}
	if err := p.Start(); err != nil {
		return fmt.Errorf("network proxy listen: %w", err)
	}
	s.proxy = p
	fmt.Printf("  Network proxy on %s:%d (for iOS/Android traffic capture)\n", p.Info().LocalHost, p.Info().LocalPort)

	mux := http.NewServeMux()
	s.registerRoutes(mux)

	s.http = &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.http.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.teardownNetworkCapture()
		_ = s.http.Shutdown(shutdownCtx)
		s.session.detach()
		return ctx.Err()
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/diagnostics", s.handleDiagnostics)
	mux.HandleFunc("/api/devices", s.handleDevices)
	mux.HandleFunc("/api/emulators/launch", s.handleLaunchEmulator)
	mux.HandleFunc("/api/attach", s.handleAttach)
	mux.HandleFunc("/api/detach", s.handleDetach)
	mux.HandleFunc("/api/flows", s.handleFlows)
	mux.HandleFunc("/api/flows/folder", s.handleFlowFolder)
	mux.HandleFunc("/api/flows/move", s.handleFlowMove)
	mux.HandleFunc("/api/file/delete", s.handleFileDelete)
	mux.HandleFunc("/api/run", s.handleRun)
	mux.HandleFunc("/api/stop", s.handleStop)
	mux.HandleFunc("/api/tap", s.handleTap)
	mux.HandleFunc("/api/action", s.handleAction)
	mux.HandleFunc("/api/file/new", s.handleFileNew)
	mux.HandleFunc("/api/file", s.handleFile)
	mux.HandleFunc("/api/validate", s.handleValidate)
	mux.HandleFunc("/api/reports", s.handleReports)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/settings/notifications", s.handleNotifications)
	mux.HandleFunc("/api/settings/notifications/test", s.handleNotificationsTest)
	mux.HandleFunc("/api/agent/chat", s.handleAgentChat)
	mux.HandleFunc("/api/agent/confirm", s.handleAgentConfirm)
	mux.HandleFunc("/api/agent/usage", s.handleAgentUsage)
	mux.HandleFunc("/api/ux/explore", s.handleUxExplore)
	mux.HandleFunc("/api/ux/answer", s.handleUxAnswer)
	mux.HandleFunc("/api/ux/stop", s.handleUxStop)
	mux.HandleFunc("/api/ux/steer", s.handleUxSteer)
	mux.HandleFunc("/api/ux/reports", s.handleUxReports)
	mux.HandleFunc("/api/app-maps", s.handleAppMaps)
	mux.HandleFunc("/api/app-profile", s.handleAppProfile)
	mux.HandleFunc("/api/app-map/capture", s.handleAppMapCapture)
	mux.HandleFunc("/api/app-map/record", s.handleAppMapRecord)
	mux.HandleFunc("/ws/screen", s.handleScreenWS)
	mux.HandleFunc("/ws/events", s.handleEventsWS)
	mux.HandleFunc("/ws/network", s.handleNetworkWS)
	mux.HandleFunc("/api/network", s.handleNetworkSnapshot)
	mux.HandleFunc("/api/network/clear", s.handleNetworkClear)
	mux.HandleFunc("/api/network/proxy", s.handleNetworkProxyInfo)
	mux.HandleFunc("/api/network/proxy/ca.crt", s.handleNetworkProxyCA)
	mux.HandleFunc("/api/network/proxy/install-cert", s.handleNetworkProxyInstallCert)
	mux.HandleFunc("/api/network/proxy/enable-mac", s.handleNetworkProxyEnableMac)
	mux.HandleFunc("/api/network/proxy/disable-mac", s.handleNetworkProxyDisableMac)
	mux.HandleFunc("/api/network/proxy/setup-ios", s.handleNetworkProxySetupIOS)
	mux.HandleFunc("/api/templates", s.handleTemplatesList)
	mux.HandleFunc("/api/security/findings", s.handleSecurityFindings)
	mux.HandleFunc("/api/baselines", s.handleBaselinesRouter)
	mux.HandleFunc("/api/baselines/update", s.handleBaselinesUpdate)
	mux.HandleFunc("/api/visual-regression/config", s.handleVisualRegressionConfigRouter)
	mux.HandleFunc("/ws/security", s.handleSecurityWS)
	mux.Handle("/reports/", http.StripPrefix("/reports/", http.FileServer(http.Dir(filepath.Join(s.opts.RootDir, "reports")))))
	registerUxReportStatic(mux, s.opts.RootDir)
	assets.RegisterStatic(mux)
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	devices, err := listDevices()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, devices)
}

func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req AttachRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp, err := s.attach(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleLaunchEmulator starts an Android emulator for the given AVD name.
// The serial of the newly booted emulator is returned so callers can auto-attach.
func (s *Server) handleLaunchEmulator(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		AVDName string `json:"avdName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	req.AVDName = strings.TrimSpace(req.AVDName)
	if req.AVDName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "avdName is required"})
		return
	}

	mgr := emulator.NewManager()
	// 5-minute boot timeout — generous enough for cold CI starts
	serial, err := mgr.Start(req.AVDName, 5*time.Minute)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"serial": serial})
}

func (s *Server) handleDetach(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.teardownNetworkCapture()
	s.manualRecord.enabled = false
	s.session.detach()
	s.session.emit(Event{Type: "detach", Message: "detached"})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleFlows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	resp, err := listFlows(s.opts.RootDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	runID, err := s.runFlow(req.Flow, req.StartStepIndex)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, RunResponse{RunID: runID})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.stopRun()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	reports, err := listReports(s.opts.RootDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, reports)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
