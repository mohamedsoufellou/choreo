package mcp

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

var flowWalkSkipDirs = map[string]struct{}{
	".git": {}, ".github": {}, ".choreo": {},
	"node_modules": {}, "pkg": {}, "web": {}, "vendor": {},
	"reports": {}, "cache": {}, "drivers": {}, "dist": {},
	"build": {}, "packaging": {}, "testdata": {},
}

func shouldSkipFlowWalkDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	_, skip := flowWalkSkipDirs[name]
	return skip
}

type flowSummary struct {
	Path    string `json:"path"`
	RelPath string `json:"relPath"`
	Name    string `json:"name"`
	Valid   bool   `json:"valid"`
	Error   string `json:"error,omitempty"`
}

func listWorkspaceFlows(rootDir string) ([]flowSummary, error) {
	if rootDir == "" {
		rootDir = "."
	}
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}

	out := []flowSummary{}
	err = filepath.WalkDir(rootAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != rootAbs && shouldSkipFlowWalkDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".yaml") &&
			!strings.HasSuffix(strings.ToLower(d.Name()), ".yml") {
			return nil
		}
		rel, err := filepath.Rel(rootAbs, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		entry := flowSummary{
			Path:    path,
			RelPath: rel,
			Name:    strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
			Valid:   true,
		}
		if _, parseErr := flow.ParseFile(path); parseErr != nil {
			entry.Valid = false
			entry.Error = parseErr.Error()
		}
		out = append(out, entry)
		return nil
	})
	return out, err
}

func resolveFlowPath(rootDir, path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("path is required")
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Join(rootDir, filepath.FromSlash(path)), nil
}

func (s *Server) toolListFlows(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, map[string]any, error) {
	flows, err := listWorkspaceFlows(s.cfg.RootDir)
	if err != nil {
		return toolError(err), nil, nil
	}
	paths := make([]string, len(flows))
	for i, f := range flows {
		paths[i] = f.RelPath
	}
	return nil, map[string]any{"flows": paths, "count": len(paths), "details": flows}, nil
}

type readFlowIn struct {
	Path string `json:"path" jsonschema:"Absolute or workspace-relative flow path"`
}

func (s *Server) toolReadFlow(_ context.Context, _ *mcp.CallToolRequest, in readFlowIn) (*mcp.CallToolResult, map[string]any, error) {
	path, err := resolveFlowPath(s.cfg.RootDir, in.Path)
	if err != nil {
		return toolError(err), nil, nil
	}
	data, err := os.ReadFile(path) //#nosec G304 -- path resolved under workspace
	if err != nil {
		return toolError(err), nil, nil
	}
	return nil, map[string]any{"path": path, "content": string(data)}, nil
}
