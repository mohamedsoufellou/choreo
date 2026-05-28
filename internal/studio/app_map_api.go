package studio

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type appMapSummaryResponse struct {
	AppID       string `json:"appId"`
	File        string `json:"file"`
	Platform    string `json:"platform,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	ScreenCount int    `json:"screenCount"`
	PathCount   int    `json:"pathCount"`
	NavCount    int    `json:"navCount"`
	ManualCount int    `json:"manualCount"`
}

type appMapListResponse struct {
	Maps  []appMapSummaryResponse `json:"maps"`
	Count int                     `json:"count"`
}

func (s *Server) handleAppMaps(w http.ResponseWriter, r *http.Request) {
	appID := strings.TrimSpace(r.URL.Query().Get("appId"))

	switch r.Method {
	case http.MethodGet:
		if appID != "" {
			s.handleAppMapDetail(w, appID)
			return
		}
		dir := filepath.Join(s.opts.RootDir, appMapDir)
		maps, err := listAppMapSummaries(s.opts.RootDir, dir)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, appMapListResponse{Maps: maps, Count: len(maps)})
	case http.MethodDelete:
		if appID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "appId is required"})
			return
		}
		s.handleAppMapDelete(w, appID)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAppMapDelete(w http.ResponseWriter, appID string) {
	path := appMapPath(s.opts.RootDir, appID)
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := deleteAppMapFile(path); err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "app map not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "deleted",
		"appId":   appID,
		"file":    relWorkspacePath(s.opts.RootDir, path),
		"message": "Discovery cache cleared — screens, navigation, and paths were removed. App profile was kept.",
	})
}

func deleteAppMapFile(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleAppMapDetail(w http.ResponseWriter, appID string) {
	path := appMapPath(s.opts.RootDir, appID)
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	m, err := loadAppMap(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if m == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "app map not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"appId":       m.AppID,
		"file":        relWorkspacePath(s.opts.RootDir, path),
		"map":         m,
		"summary":     compactAppMapSummary(m, relWorkspacePath(s.opts.RootDir, path), ""),
		"manualCount": len(m.ManualLog),
	})
}

func listAppMapSummaries(root, dir string) ([]appMapSummaryResponse, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []appMapSummaryResponse{}, nil
		}
		return nil, err
	}

	out := make([]appMapSummaryResponse, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if isAppProfileFile(name) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		path := filepath.Join(dir, name)
		if err := guardPathUnderRoot(root, path); err != nil {
			continue
		}
		m, err := loadAppMap(path)
		if err != nil || m == nil {
			continue
		}
		out = append(out, appMapSummarySummary(root, path, m))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].AppID < out[j].AppID
	})
	return out, nil
}

func appMapSummarySummary(root, path string, m *AppMap) appMapSummaryResponse {
	return appMapSummaryResponse{
		AppID:       m.AppID,
		File:        relWorkspacePath(root, path),
		Platform:    m.Platform,
		UpdatedAt:   m.UpdatedAt,
		ScreenCount: len(m.Screens),
		PathCount:   len(m.Paths),
		NavCount:    len(m.Nav),
		ManualCount: len(m.ManualLog),
	}
}

func guardPathUnderRoot(root, path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(abs, rootAbs+string(filepath.Separator)) && abs != rootAbs {
		return os.ErrPermission
	}
	return nil
}
