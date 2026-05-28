package studio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSaveAppProfile(t *testing.T) {
	dir := t.TempDir()
	path := appProfilePath(dir, "com.test.app")
	p := &AppProfile{
		AppID:        "com.test.app",
		Name:         "Test App",
		Description:  "A sample app for testing",
		Capabilities: []string{"login", "browse catalog"},
		Constraints:  []string{"requires network"},
	}
	if err := saveAppProfile(path, p); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := loadAppProfile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Name != "Test App" || len(loaded.Capabilities) != 2 {
		t.Fatalf("unexpected profile: %+v", loaded)
	}
}

func TestAutoDiscoverySnapshot(t *testing.T) {
	m := &AppMap{
		Screens: map[string]ScreenEntry{
			"home":     {},
			"cart":     {},
			"checkout": {},
		},
		Paths: map[string]PathEntry{
			"smoke": {Steps: []string{"tapOn: Go"}},
		},
		Nav: []NavEdge{{From: "home", Step: "tap", To: "cart"}},
	}
	s := autoDiscoverySnapshot(m)
	if !strings.Contains(s, "3 screens") || !strings.Contains(s, "smoke") {
		t.Fatalf("unexpected snapshot: %q", s)
	}
}

func TestCompactProfileForPrompt(t *testing.T) {
	text := compactProfileForPrompt(&AppProfile{
		Name:         "Shop",
		Description:  "E-commerce app",
		Capabilities: []string{"add to cart"},
	})
	if !strings.Contains(text, "Shop") || !strings.Contains(text, "add to cart") {
		t.Fatalf("unexpected prompt text: %q", text)
	}
}

func TestHandleAppProfileGetPut(t *testing.T) {
	dir := t.TempDir()
	s := &Server{opts: Options{RootDir: dir}}

	getReq := httptest.NewRequest(http.MethodGet, "/api/app-profile?appId=com.profile.app", nil)
	getRec := httptest.NewRecorder()
	s.handleAppProfile(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d", getRec.Code)
	}
	var getResp map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if getResp["hasManualProfile"] != false {
		t.Fatalf("expected no manual profile: %v", getResp)
	}

	body := `{"appId":"com.profile.app","name":"Profile App","description":"Test brief","capabilities":["checkout"]}`
	putReq := httptest.NewRequest(http.MethodPut, "/api/app-profile?appId=com.profile.app", strings.NewReader(body))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	s.handleAppProfile(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put status = %d body=%s", putRec.Code, putRec.Body.String())
	}

	getReq2 := httptest.NewRequest(http.MethodGet, "/api/app-profile?appId=com.profile.app", nil)
	getRec2 := httptest.NewRecorder()
	s.handleAppProfile(getRec2, getReq2)
	var getResp2 map[string]any
	if err := json.Unmarshal(getRec2.Body.Bytes(), &getResp2); err != nil {
		t.Fatalf("decode get2: %v", err)
	}
	if getResp2["hasManualProfile"] != true {
		t.Fatalf("expected manual profile: %v", getResp2)
	}
}

func TestToolGetAppProfile(t *testing.T) {
	s := testServerWithDriver(t, &agentMockDriver{})
	dir := s.opts.RootDir
	path := appProfilePath(dir, "com.test.app")
	if err := saveAppProfile(path, &AppProfile{
		AppID:       "com.test.app",
		Description: "Agent-facing brief",
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}

	out, err := s.toolGetAppProfile(AgentContext{AppID: "com.test.app", WorkspaceRoot: dir})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	m := out.(map[string]any)
	if m["hasManualProfile"] != true {
		t.Fatalf("expected profile: %v", m)
	}
}

func TestListAppMapsSkipsProfileFiles(t *testing.T) {
	dir := t.TempDir()
	if err := saveAppMap(appMapPath(dir, "com.test.app"), &AppMap{
		AppID: "com.test.app", Screens: map[string]ScreenEntry{"home": {}}, Paths: map[string]PathEntry{},
	}); err != nil {
		t.Fatalf("save map: %v", err)
	}
	if err := saveAppProfile(appProfilePath(dir, "com.test.app"), &AppProfile{
		AppID: "com.test.app", Description: "brief",
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}

	maps, err := listAppMapSummaries(dir, filepath.Join(dir, appMapDir))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(maps) != 1 {
		t.Fatalf("expected 1 map entry, got %d", len(maps))
	}
}
