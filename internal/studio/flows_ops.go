package studio

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type flowFolderRequest struct {
	Path string `json:"path"`
}

type flowMoveRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (s *Server) handleFlowFolder(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handleFlowFolderCreate(w, r)
	case http.MethodDelete:
		s.handleFlowFolderDelete(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleFlowFolderCreate(w http.ResponseWriter, r *http.Request) {
	var req flowFolderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rel, err := normalizeFolderRelPath(req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dest := filepath.Join(s.opts.RootDir, filepath.FromSlash(rel))
	if err := s.guardPath(dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dest, "relPath": rel})
}

func (s *Server) handleFlowMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req flowMoveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	fromRel, err := normalizeFlowRelPath(req.From)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	toRel, err := normalizeFlowRelPath(req.To)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	from := filepath.Join(s.opts.RootDir, filepath.FromSlash(fromRel))
	to := filepath.Join(s.opts.RootDir, filepath.FromSlash(toRel))
	if err := s.guardPath(from); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.guardPath(to); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, err := os.Stat(from); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "source file not found"})
		return
	}
	if _, err := os.Stat(to); err == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "destination already exists"})
		return
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := os.Rename(from, to); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": to, "relPath": toRel})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".yaml" && ext != ".yml" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only flow YAML files can be deleted"})
		return
	}
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleFlowFolderDelete(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	folderRel, err := normalizeFolderRelPath(rel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dest := filepath.Join(s.opts.RootDir, filepath.FromSlash(folderRel))
	if err := s.guardPath(dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "folder not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if len(entries) > 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "folder is not empty"})
		return
	}
	if err := os.Remove(dest); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
