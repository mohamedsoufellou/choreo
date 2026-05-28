package studio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestHandleAppMapsList(t *testing.T) {
	dir := t.TempDir()
	path := appMapPath(dir, "com.test.app")
	m := &AppMap{
		AppID:    "com.test.app",
		Platform: "ios",
		Screens: map[string]ScreenEntry{
			"home": {Elements: []DiscoveredElement{{Text: "Go"}}},
		},
		Paths: map[string]PathEntry{},
	}
	if err := saveAppMap(path, m); err != nil {
		t.Fatalf("save: %v", err)
	}

	s := &Server{opts: Options{RootDir: dir}}
	req := httptest.NewRequest(http.MethodGet, "/api/app-maps", nil)
	rec := httptest.NewRecorder()
	s.handleAppMaps(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp appMapListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 1 || len(resp.Maps) != 1 {
		t.Fatalf("expected 1 map, got %+v", resp)
	}
	if resp.Maps[0].AppID != "com.test.app" {
		t.Fatalf("appId = %q", resp.Maps[0].AppID)
	}
}

func TestHandleAppMapDelete(t *testing.T) {
	dir := t.TempDir()
	path := appMapPath(dir, "com.delete.app")
	m := &AppMap{
		AppID: "com.delete.app",
		Screens: map[string]ScreenEntry{
			"home": {Elements: []DiscoveredElement{{Text: "Go"}}},
		},
		Paths: map[string]PathEntry{},
	}
	if err := saveAppMap(path, m); err != nil {
		t.Fatalf("save: %v", err)
	}

	s := &Server{opts: Options{RootDir: dir}}
	req := httptest.NewRequest(http.MethodDelete, "/api/app-maps?appId=com.delete.app", nil)
	rec := httptest.NewRecorder()
	s.handleAppMaps(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected map file removed, stat err = %v", err)
	}

	// Idempotent 404 on second delete.
	req2 := httptest.NewRequest(http.MethodDelete, "/api/app-maps?appId=com.delete.app", nil)
	rec2 := httptest.NewRecorder()
	s.handleAppMaps(rec2, req2)
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", rec2.Code)
	}
}

func TestHandleAppMapDetail(t *testing.T) {
	dir := t.TempDir()
	path := appMapPath(dir, "com.detail.app")
	m := &AppMap{
		AppID: "com.detail.app",
		Screens: map[string]ScreenEntry{
			"login": {Elements: []DiscoveredElement{{Text: "Sign In", ID: "btn"}}},
		},
		Paths: map[string]PathEntry{},
	}
	if err := saveAppMap(path, m); err != nil {
		t.Fatalf("save: %v", err)
	}

	s := &Server{opts: Options{RootDir: dir}}
	req := httptest.NewRequest(http.MethodGet, "/api/app-maps?appId=com.detail.app", nil)
	rec := httptest.NewRecorder()
	s.handleAppMaps(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["appId"] != "com.detail.app" {
		t.Fatalf("appId = %v", resp["appId"])
	}
}
