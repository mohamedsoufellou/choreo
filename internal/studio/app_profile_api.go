package studio

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
)

func (s *Server) handleAppProfile(w http.ResponseWriter, r *http.Request) {
	appID := strings.TrimSpace(r.URL.Query().Get("appId"))
	if appID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "appId is required"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleAppProfileGet(w, appID)
	case http.MethodPut:
		s.handleAppProfilePut(w, r, appID)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAppProfileGet(w http.ResponseWriter, appID string) {
	path := appProfilePath(s.opts.RootDir, appID)
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	m, _ := loadAppMap(appMapPath(s.opts.RootDir, appID))
	writeJSON(w, http.StatusOK, buildAppProfileResponse(s.opts.RootDir, appID, m))
}

func (s *Server) handleAppProfilePut(w http.ResponseWriter, r *http.Request, appID string) {
	path := appProfilePath(s.opts.RootDir, appID)
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	var p AppProfile
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p.AppID = appID

	if !profileHasContent(&p) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		m, _ := loadAppMap(appMapPath(s.opts.RootDir, appID))
		writeJSON(w, http.StatusOK, buildAppProfileResponse(s.opts.RootDir, appID, m))
		return
	}

	if err := saveAppProfile(path, &p); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	m, _ := loadAppMap(appMapPath(s.opts.RootDir, appID))
	writeJSON(w, http.StatusOK, buildAppProfileResponse(s.opts.RootDir, appID, m))
}
