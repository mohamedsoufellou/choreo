package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const appProfileVersion = 1

// AppProfileKnownFlow links a named journey to a flow file or app-map path key.
type AppProfileKnownFlow struct {
	Name string `yaml:"name" json:"name"`
	Ref  string `yaml:"ref,omitempty" json:"ref,omitempty"`
}

// AppProfile is a user-editable semantic brief for an app under test.
type AppProfile struct {
	Version      int                   `yaml:"version" json:"version"`
	AppID        string                `yaml:"appId" json:"appId"`
	Name         string                `yaml:"name,omitempty" json:"name,omitempty"`
	Description  string                `yaml:"description,omitempty" json:"description,omitempty"`
	Capabilities []string              `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`
	KnownFlows   []AppProfileKnownFlow `yaml:"knownFlows,omitempty" json:"knownFlows,omitempty"`
	Constraints  []string              `yaml:"constraints,omitempty" json:"constraints,omitempty"`
	Notes        string                `yaml:"notes,omitempty" json:"notes,omitempty"`
	UpdatedAt    string                `yaml:"updatedAt,omitempty" json:"updatedAt,omitempty"`
}

func appProfilePath(root, appID string) string {
	slug := sanitizeAppID(appID)
	return filepath.Join(root, appMapDir, slug+".profile.yaml")
}

func isAppProfileFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".profile.yaml") ||
		strings.HasSuffix(strings.ToLower(name), ".profile.yml")
}

func loadAppProfile(path string) (*AppProfile, error) {
	data, err := os.ReadFile(path) //#nosec G304
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var p AppProfile
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse app profile: %w", err)
	}
	return &p, nil
}

func saveAppProfile(path string, p *AppProfile) error {
	if p == nil {
		return fmt.Errorf("profile is nil")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	p.Version = appProfileVersion
	p.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644) //#nosec G306
}

func profileHasContent(p *AppProfile) bool {
	if p == nil {
		return false
	}
	if strings.TrimSpace(p.Name) != "" || strings.TrimSpace(p.Description) != "" || strings.TrimSpace(p.Notes) != "" {
		return true
	}
	return len(p.Capabilities) > 0 || len(p.Constraints) > 0 || len(p.KnownFlows) > 0
}

func autoDiscoverySnapshot(m *AppMap) string {
	if m == nil || len(m.Screens) == 0 {
		return "No discovery data yet — explore with observe_screen or perform_step."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d screens discovered", len(m.Screens))
	if len(m.Nav) > 0 {
		fmt.Fprintf(&b, ", %d navigation edges", len(m.Nav))
	}
	if len(m.Paths) > 0 {
		names := make([]string, 0, len(m.Paths))
		for k := range m.Paths {
			names = append(names, k)
		}
		sort.Strings(names)
		if len(names) > 8 {
			names = names[:8]
			fmt.Fprintf(&b, "; saved paths: %s, …", strings.Join(names, ", "))
		} else {
			fmt.Fprintf(&b, "; saved paths: %s", strings.Join(names, ", "))
		}
	}
	screenKeys := make([]string, 0, len(m.Screens))
	for k := range m.Screens {
		screenKeys = append(screenKeys, k)
	}
	sort.Strings(screenKeys)
	if len(screenKeys) > 12 {
		screenKeys = screenKeys[:12]
		fmt.Fprintf(&b, "; screens include: %s, …", strings.Join(screenKeys, ", "))
	} else {
		fmt.Fprintf(&b, "; screens: %s", strings.Join(screenKeys, ", "))
	}
	return b.String()
}

func compactProfileForPrompt(p *AppProfile) string {
	if p == nil || !profileHasContent(p) {
		return ""
	}
	var b strings.Builder
	if name := strings.TrimSpace(p.Name); name != "" {
		fmt.Fprintf(&b, "Name: %s\n", name)
	}
	if desc := strings.TrimSpace(p.Description); desc != "" {
		fmt.Fprintf(&b, "Description: %s\n", desc)
	}
	if len(p.Capabilities) > 0 {
		b.WriteString("Capabilities:\n")
		for _, c := range p.Capabilities {
			if c = strings.TrimSpace(c); c != "" {
				fmt.Fprintf(&b, "- %s\n", c)
			}
		}
	}
	if len(p.KnownFlows) > 0 {
		b.WriteString("Known flows:\n")
		for _, f := range p.KnownFlows {
			if f.Name == "" {
				continue
			}
			if f.Ref != "" {
				fmt.Fprintf(&b, "- %s (%s)\n", f.Name, f.Ref)
			} else {
				fmt.Fprintf(&b, "- %s\n", f.Name)
			}
		}
	}
	if len(p.Constraints) > 0 {
		b.WriteString("Constraints:\n")
		for _, c := range p.Constraints {
			if c = strings.TrimSpace(c); c != "" {
				fmt.Fprintf(&b, "- %s\n", c)
			}
		}
	}
	if notes := strings.TrimSpace(p.Notes); notes != "" {
		fmt.Fprintf(&b, "Notes: %s\n", notes)
	}
	return strings.TrimSpace(b.String())
}

func appProfilePromptHint(root, appID string) string {
	path := appProfilePath(root, appID)
	p, err := loadAppProfile(path)
	if err != nil || !profileHasContent(p) {
		return ""
	}
	text := compactProfileForPrompt(p)
	if len(text) > agentPromptProfileMaxChars {
		text = text[:agentPromptProfileMaxChars] + "\n…(truncated — use get_app_profile for full brief)"
	}
	return text
}

func buildAppProfileResponse(root, appID string, m *AppMap) map[string]any {
	path := appProfilePath(root, appID)
	p, err := loadAppProfile(path)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	hasManual := profileHasContent(p)
	snapshot := autoDiscoverySnapshot(m)

	out := map[string]any{
		"appId":                appID,
		"file":                 relWorkspacePathFromRoot(root, path),
		"hasManualProfile":     hasManual,
		"discoverySnapshot":    snapshot,
		"discoveryScreenCount": 0,
		"discoveryPathCount":   0,
	}
	if m != nil {
		out["discoveryScreenCount"] = len(m.Screens)
		out["discoveryPathCount"] = len(m.Paths)
	}
	if hasManual {
		out["profile"] = p
		out["summary"] = compactProfileForPrompt(p)
	} else {
		out["summary"] = snapshot
		out["hint"] = "No manual app profile yet — edit .choreo/apps/{appId}.profile.yaml or use the App Map profile tab."
	}
	if hasManual && snapshot != "" {
		out["discoverySnapshot"] = snapshot
	}
	return out
}
