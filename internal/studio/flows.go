package studio

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
)

var (
	errFlowPathRequired = errors.New("path is required")
	errFlowPathInvalid  = errors.New("invalid path")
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

// addFlowFolderAncestors registers every parent directory of a flow file for the explorer tree.
func addFlowFolderAncestors(folderSet map[string]struct{}, flowRel string) {
	dir := filepath.ToSlash(filepath.Dir(flowRel))
	if dir == "." {
		return
	}
	parts := strings.Split(dir, "/")
	for i := 1; i <= len(parts); i++ {
		folderSet[strings.Join(parts[:i], "/")] = struct{}{}
	}
}

func listFlows(rootDir string) (FlowsResponse, error) {
	if rootDir == "" {
		rootDir = "."
	}
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return FlowsResponse{}, err
	}

	resp := FlowsResponse{
		Flows:   []FlowSummary{},
		Folders: []string{},
	}
	folderSet := map[string]struct{}{}

	err = filepath.WalkDir(rootAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path == rootAbs {
				return nil
			}
			if shouldSkipFlowWalkDir(filepath.Base(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		rel, relErr := filepath.Rel(rootAbs, path)
		if relErr != nil {
			return nil
		}
		name := filepath.Base(path)
		summary := FlowSummary{Path: path, RelPath: filepath.ToSlash(rel), Name: name, Valid: true}
		parsed, parseErr := flow.ParseFile(path)
		if parseErr != nil {
			summary.Valid = false
			if pe, ok := parseErr.(*flow.ParseError); ok {
				summary.Error = pe.Message
			} else {
				summary.Error = parseErr.Error()
			}
		} else if parsed.Config.Name != "" {
			summary.Name = parsed.Config.Name
		}
		resp.Flows = append(resp.Flows, summary)
		addFlowFolderAncestors(folderSet, rel)
		return nil
	})
	if err != nil {
		return FlowsResponse{}, err
	}
	for dir := range folderSet {
		resp.Folders = append(resp.Folders, dir)
	}
	return resp, nil
}

func listReports(rootDir string) ([]ReportSummary, error) {
	reportsDir := filepath.Join(rootDir, "reports")
	entries, err := os.ReadDir(reportsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []ReportSummary{}, nil
		}
		return nil, err
	}

	out := []ReportSummary{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		indexPath := filepath.Join(reportsDir, entry.Name(), "index.html")
		info, statErr := os.Stat(indexPath)
		if statErr != nil {
			continue
		}
		out = append(out, ReportSummary{
			Path:      indexPath,
			Name:      entry.Name(),
			Modified:  info.ModTime().Unix(),
			ReportURL: "/reports/" + entry.Name() + "/index.html",
		})
	}
	return out, nil
}

func normalizeFlowRelPath(name string) (string, error) {
	name = strings.TrimSpace(filepath.ToSlash(name))
	name = strings.TrimPrefix(name, "./")
	name = strings.Trim(name, "/")
	if name == "" {
		return "", errFlowPathRequired
	}
	if strings.Contains(name, "..") {
		return "", errFlowPathInvalid
	}
	if !strings.HasSuffix(strings.ToLower(name), ".yaml") && !strings.HasSuffix(strings.ToLower(name), ".yml") {
		name += ".yaml"
	}
	return name, nil
}

func normalizeFolderRelPath(name string) (string, error) {
	name = strings.TrimSpace(filepath.ToSlash(name))
	name = strings.TrimPrefix(name, "./")
	name = strings.Trim(name, "/")
	if name == "" {
		return "", errFlowPathRequired
	}
	if strings.Contains(name, "..") {
		return "", errFlowPathInvalid
	}
	return name, nil
}
