package studio

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

// FileContent is the response for GET /api/file and the request body for PUT /api/file.
type FileContent struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

// ValidationResult is the response for POST /api/validate.
type ValidationResult struct {
	Valid  bool              `json:"valid"`
	Errors []ValidationError `json:"errors"`
}

// ValidationError is a single parse error.
type ValidationError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// NewFlowRequest is the body for POST /api/file/new.
type NewFlowRequest struct {
	Name     string `json:"name"`
	Template string `json:"template,omitempty"`
}

const defaultFlowTemplate = `---
# New Choreo flow
- launchApp: ""

- assertVisible: ""
`

// handleFileGet handles GET /api/file?path=...
func (s *Server) handleFileGet(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	if err := s.guardPath(path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	data, err := os.ReadFile(path) //#nosec G304 -- path guarded by guardPath
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, FileContent{
		Path:    path,
		Name:    filepath.Base(path),
		Content: string(data),
	})
}

// handleFilePut handles PUT /api/file with body { path, content }.
func (s *Server) handleFilePut(w http.ResponseWriter, r *http.Request) {
	var req FileContent
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if req.Path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	if err := s.guardPath(req.Path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	vr := validateYAML(req.Content, req.Path)
	if err := os.WriteFile(req.Path, []byte(req.Content), 0o644); err != nil { //#nosec G306
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"valid":  vr.Valid,
		"errors": vr.Errors,
	})
}

// handleFileNew handles POST /api/file/new with body { name, template? }.
func (s *Server) handleFileNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req NewFlowRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}
	rel, err := normalizeFlowRelPath(name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dest := filepath.Join(s.opts.RootDir, filepath.FromSlash(rel))
	if err := s.guardPath(dest); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if _, err := os.Stat(dest); err == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("file already exists: %s", rel)})
		return
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	content := req.Template
	if content == "" {
		content = defaultFlowTemplate
	}
	if err := os.WriteFile(dest, []byte(content), 0o644); err != nil { //#nosec G306
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dest, "relPath": rel})
}

// handleValidate handles POST /api/validate with body { content }.
func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, validateYAML(body.Content, ""))
}

// handleFile dispatches GET / PUT for /api/file.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleFileGet(w, r)
	case http.MethodPut:
		s.handleFilePut(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// guardPath ensures path is under rootDir and not a sensitive path.
func (s *Server) guardPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(s.opts.RootDir)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(abs, root+string(filepath.Separator)) && abs != root {
		return fmt.Errorf("path outside workspace: %s", path)
	}
	return nil
}

// validateYAML parses YAML content and returns a ValidationResult.
func validateYAML(content, sourcePath string) ValidationResult {
	if content == "" {
		return ValidationResult{Valid: true, Errors: []ValidationError{}}
	}
	_, err := flow.Parse([]byte(content), sourcePath)
	if err == nil {
		return ValidationResult{Valid: true, Errors: []ValidationError{}}
	}
	if pe, ok := err.(*flow.ParseError); ok {
		return ValidationResult{
			Valid: false,
			Errors: []ValidationError{{
				Line:    pe.Line,
				Message: pe.Message,
			}},
		}
	}
	return ValidationResult{
		Valid:  false,
		Errors: []ValidationError{{Line: 0, Message: err.Error()}},
	}
}
