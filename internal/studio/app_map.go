package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mohamedsoufellou/choreo/internal/devicectl"
	"gopkg.in/yaml.v3"
)

const (
	appMapVersion     = 1
	appMapDir         = ".choreo/apps"
	maxScreenElements = 40
	maxPathsPerApp    = 20
	maxNavEdges       = 100
)

// AppMap is a compact, persistent discovery cache for an app under test.
type AppMap struct {
	Version   int                    `yaml:"version" json:"version"`
	AppID     string                 `yaml:"appId" json:"appId"`
	Platform  string                 `yaml:"platform,omitempty" json:"platform,omitempty"`
	UpdatedAt string                 `yaml:"updatedAt,omitempty" json:"updatedAt,omitempty"`
	Screens   map[string]ScreenEntry `yaml:"screens,omitempty" json:"screens,omitempty"`
	Nav       []NavEdge              `yaml:"nav,omitempty" json:"nav,omitempty"`
	Paths     map[string]PathEntry   `yaml:"paths,omitempty" json:"paths,omitempty"`
	ManualLog []ManualCaptureEntry   `yaml:"manualLog,omitempty" json:"manualLog,omitempty"`
}

// ScreenEntry describes a discovered screen with interactive elements only.
type ScreenEntry struct {
	Fingerprint string              `yaml:"fingerprint"`
	Activity    string              `yaml:"activity,omitempty"`
	Screen      string              `yaml:"screen,omitempty"`
	Elements    []DiscoveredElement `yaml:"elements,omitempty"`
	SeenCount   int                 `yaml:"seenCount,omitempty"`
	LastSeen    string              `yaml:"lastSeen,omitempty"`
}

// DiscoveredElement is a token-efficient element record (short YAML keys in file).
type DiscoveredElement struct {
	Text string `yaml:"text,omitempty"`
	ID   string `yaml:"id,omitempty"`
	Role string `yaml:"role,omitempty"`
	X    int    `yaml:"x,omitempty" json:"x,omitempty"` // tap center (device px)
	Y    int    `yaml:"y,omitempty" json:"y,omitempty"`
}

func (el DiscoveredElement) hasCenter() bool {
	return el.X > 0 && el.Y > 0
}

// NavEdge records a transition discovered during exploration.
type NavEdge struct {
	From   string `yaml:"from" json:"from"`
	Step   string `yaml:"step" json:"step"`
	To     string `yaml:"to" json:"to"`
	Source string `yaml:"source,omitempty" json:"source,omitempty"` // manual | agent
}

// PathEntry is a proven step sequence (e.g. from a completed exploration).
type PathEntry struct {
	Steps     []string `yaml:"steps"`
	UpdatedAt string   `yaml:"updatedAt,omitempty"`
}

func appMapPath(root, appID string) string {
	slug := sanitizeAppID(appID)
	return filepath.Join(root, appMapDir, slug+".yaml")
}

func sanitizeAppID(appID string) string {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return "unknown-app"
	}
	re := regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
	slug := re.ReplaceAllString(appID, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "unknown-app"
	}
	return slug
}

func loadAppMap(path string) (*AppMap, error) {
	data, err := os.ReadFile(path) //#nosec G304
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var m AppMap
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse app map: %w", err)
	}
	if m.Screens == nil {
		m.Screens = map[string]ScreenEntry{}
	}
	if m.Paths == nil {
		m.Paths = map[string]PathEntry{}
	}
	return &m, nil
}

func saveAppMap(path string, m *AppMap) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	m.Version = appMapVersion
	m.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644) //#nosec G306
}

func mergeScreenEntry(existing ScreenEntry, incoming ScreenEntry) ScreenEntry {
	out := existing
	if incoming.Fingerprint != "" {
		out.Fingerprint = incoming.Fingerprint
	}
	if incoming.Activity != "" {
		out.Activity = incoming.Activity
	}
	if incoming.Screen != "" {
		out.Screen = incoming.Screen
	}
	out.Elements = mergeElements(existing.Elements, incoming.Elements)
	out.SeenCount = existing.SeenCount + 1
	out.LastSeen = time.Now().UTC().Format(time.RFC3339)
	return out
}

func mergeElements(existing, incoming []DiscoveredElement) []DiscoveredElement {
	seen := map[string]struct{}{}
	out := make([]DiscoveredElement, 0, len(existing)+len(incoming))
	add := func(el DiscoveredElement) {
		key := elementKey(el)
		if key == "" || key == "|" {
			return
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, el)
	}
	for _, el := range existing {
		add(el)
	}
	for _, el := range incoming {
		key := elementKey(el)
		if key == "" || key == "|" {
			add(el)
			continue
		}
		// Prefer incoming coords when existing entry lacks them.
		for i := range out {
			if elementKey(out[i]) == key && !out[i].hasCenter() && el.hasCenter() {
				out[i].X = el.X
				out[i].Y = el.Y
				seen[key] = struct{}{}
				goto nextIncoming
			}
		}
		add(el)
	nextIncoming:
	}
	if len(out) > maxScreenElements {
		out = out[:maxScreenElements]
	}
	return out
}

func elementKey(el DiscoveredElement) string {
	return strings.ToLower(strings.TrimSpace(el.Text)) + "|" + strings.TrimSpace(el.ID)
}

func mergeNavEdge(edges []NavEdge, edge NavEdge) []NavEdge {
	if edge.From == "" || edge.To == "" || edge.Step == "" {
		return edges
	}
	for _, e := range edges {
		if e.From == edge.From && e.Step == edge.Step && e.To == edge.To {
			return edges
		}
	}
	if edge.Source == "" {
		edge.Source = "agent"
	}
	edges = append(edges, edge)
	if len(edges) > maxNavEdges {
		edges = edges[len(edges)-maxNavEdges:]
	}
	return edges
}

func mergePathEntry(paths map[string]PathEntry, name string, steps []string) {
	if name == "" || len(steps) == 0 {
		return
	}
	paths[name] = PathEntry{
		Steps:     steps,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if len(paths) > maxPathsPerApp {
		// drop oldest by UpdatedAt
		type kv struct {
			k string
			t string
		}
		items := make([]kv, 0, len(paths))
		for k, v := range paths {
			items = append(items, kv{k, v.UpdatedAt})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].t < items[j].t })
		for _, item := range items[:len(items)-maxPathsPerApp] {
			delete(paths, item.k)
		}
	}
}

func screenFingerprint(elements []DiscoveredElement) string {
	if len(elements) == 0 {
		return ""
	}
	keys := make([]string, 0, len(elements))
	for _, el := range elements {
		k := elementKey(el)
		if k != "" && k != "|" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) > 30 {
		keys = keys[:30]
	}
	sum := sha256.Sum256([]byte(strings.Join(keys, "\n")))
	return hex.EncodeToString(sum[:6])
}

func deriveScreenKey(activity, screen string, elements []DiscoveredElement, existingScreens map[string]ScreenEntry) string {
	if s := slugify(activity); s != "" {
		return s
	}
	if s := slugify(screen); s != "" {
		return s
	}
	fp := screenFingerprint(elements)

	var labelKey string
	for _, el := range elements {
		if t := slugify(el.Text); len(t) >= 3 && len(t) <= 24 {
			labelKey = t
			break
		}
	}

	if labelKey != "" && existingScreens != nil {
		if entry, ok := existingScreens[labelKey]; ok && entry.Fingerprint != "" && entry.Fingerprint != fp {
			if fp != "" {
				return "screen-" + fp
			}
		}
	}

	if labelKey != "" {
		return labelKey
	}
	if fp != "" {
		return "screen-" + fp
	}
	return "unknown"
}

func slugify(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ToLower(s)
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

// compactAppMapSummary returns a token-efficient text summary for the LLM.
func compactAppMapSummary(m *AppMap, path string, currentScreen string) string {
	if m == nil || len(m.Screens) == 0 {
		return "No app map cached yet. Explore with observe_screen to build .choreo/apps/."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "app: %s (%s) | %d screens", m.AppID, m.Platform, len(m.Screens))
	if m.UpdatedAt != "" {
		fmt.Fprintf(&b, " | updated %s", strings.Split(m.UpdatedAt, "T")[0])
	}
	b.WriteString("\n")
	if currentScreen != "" {
		fmt.Fprintf(&b, "current: %s\n", currentScreen)
	}
	b.WriteString("screens:\n")
	keys := make([]string, 0, len(m.Screens))
	for k := range m.Screens {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s := m.Screens[k]
		fmt.Fprintf(&b, "  %s[%d]: %s\n", k, len(s.Elements), formatElementsInline(s.Elements, 6))
	}
	if len(m.Nav) > 0 {
		b.WriteString("nav:\n")
		limit := len(m.Nav)
		if limit > 12 {
			limit = 12
		}
		for _, e := range m.Nav[:limit] {
			fmt.Fprintf(&b, "  %s -(%s)-> %s\n", e.From, e.Step, e.To)
		}
		if len(m.Nav) > limit {
			fmt.Fprintf(&b, "  …+%d more\n", len(m.Nav)-limit)
		}
	}
	if len(m.Paths) > 0 {
		b.WriteString("paths:\n")
		pkeys := make([]string, 0, len(m.Paths))
		for k := range m.Paths {
			pkeys = append(pkeys, k)
		}
		sort.Strings(pkeys)
		for _, k := range pkeys {
			fmt.Fprintf(&b, "  %s (%d steps)\n", k, len(m.Paths[k].Steps))
		}
	}
	fmt.Fprintf(&b, "file: %s\n", path)
	return b.String()
}

func formatElementsInline(elements []DiscoveredElement, max int) string {
	if len(elements) == 0 {
		return "(empty)"
	}
	if max <= 0 || max > len(elements) {
		max = len(elements)
	}
	parts := make([]string, 0, max)
	for i, el := range elements {
		if i >= max {
			break
		}
		p := el.Text
		if p == "" {
			p = el.ID
		}
		if p == "" {
			continue
		}
		if el.ID != "" && el.Text != "" {
			p = fmt.Sprintf("%s(id=%s)", devicectl.Truncate(p, 24), devicectl.Truncate(el.ID, 20))
		} else {
			p = devicectl.Truncate(p, 32)
		}
		parts = append(parts, p)
	}
	if len(elements) > max {
		return strings.Join(parts, ", ") + fmt.Sprintf(", +%d", len(elements)-max)
	}
	return strings.Join(parts, ", ")
}

func compactScreenSummary(key string, s ScreenEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "screen: %s (%d elements", key, len(s.Elements))
	if s.Activity != "" {
		fmt.Fprintf(&b, ", activity=%s", s.Activity)
	}
	if s.Screen != "" {
		fmt.Fprintf(&b, ", screen=%s", s.Screen)
	}
	b.WriteString(")\n")
	for _, el := range s.Elements {
		line := "  -"
		if el.Role != "" {
			line += " [" + el.Role + "]"
		}
		if el.Text != "" {
			line += " \"" + truncate(el.Text, 60) + "\""
		}
		if el.ID != "" {
			line += " id=" + truncate(el.ID, 40)
		}
		b.WriteString(line + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func findScreenByFingerprint(m *AppMap, fp string) (string, ScreenEntry, bool) {
	if m == nil || fp == "" {
		return "", ScreenEntry{}, false
	}
	for k, s := range m.Screens {
		if s.Fingerprint == fp {
			return k, s, true
		}
	}
	return "", ScreenEntry{}, false
}
