package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListFlowsSkipsBuildAndOnlyFlowFolders(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "flows", "checkout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "build", "macos", "dmg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "flows", "checkout", "pay.yaml"), []byte("appId: com.test\n---\n- tapOn: OK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "build", "macos", "note.yaml"), []byte("not a real flow"), 0o644); err != nil {
		t.Fatal(err)
	}

	resp, err := listFlows(root)
	if err != nil {
		t.Fatalf("listFlows: %v", err)
	}
	if len(resp.Flows) != 1 {
		t.Fatalf("flows = %d, want 1", len(resp.Flows))
	}
	for _, f := range resp.Folders {
		if f == "build" || strings.HasPrefix(f, "build/") {
			t.Fatalf("build folder should be excluded, got %q", f)
		}
	}
	wantFolders := map[string]bool{"flows": true, "flows/checkout": true}
	if len(resp.Folders) != len(wantFolders) {
		t.Fatalf("folders = %v, want %v", resp.Folders, wantFolders)
	}
	for _, f := range resp.Folders {
		if !wantFolders[f] {
			t.Fatalf("unexpected folder %q", f)
		}
	}
}
