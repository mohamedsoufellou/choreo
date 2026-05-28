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

const uxReportsDir = ".choreo/ux-reports"

func uxReportsRoot(root string) string {
	return filepath.Join(root, uxReportsDir)
}

func saveUxReport(root string, report *UxReport) (string, error) {
	if report == nil {
		return "", fmt.Errorf("report is nil")
	}
	dir := uxReportsRoot(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := report.SessionID + ".yaml"
	path := filepath.Join(dir, name)
	data, err := yaml.Marshal(report)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil { // #nosec G306
		return "", err
	}
	report.File = path
	return path, nil
}

func loadUxReport(root, sessionID string) (*UxReport, error) {
	path := filepath.Join(uxReportsRoot(root), sessionID+".yaml")
	data, err := os.ReadFile(path) //#nosec G304
	if err != nil {
		return nil, err
	}
	var report UxReport
	if err := yaml.Unmarshal(data, &report); err != nil {
		return nil, err
	}
	report.File = path
	return &report, nil
}

type UxReportSummary struct {
	SessionID string `json:"sessionId"`
	AppID     string `json:"appId"`
	Mission   string `json:"mission,omitempty"`
	Mode      string `json:"mode"`
	StartedAt string `json:"startedAt"`
	EndedAt   string `json:"endedAt"`
	Overall   int    `json:"overall"`
	Findings  int    `json:"findings"`
	Status    string `json:"status,omitempty"`
	File      string `json:"file"`
}

func listUxReports(root string) ([]UxReportSummary, error) {
	dir := uxReportsRoot(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []UxReportSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".yaml") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path) //#nosec G304
		if err != nil {
			continue
		}
		var report UxReport
		if err := yaml.Unmarshal(data, &report); err != nil {
			continue
		}
		out = append(out, UxReportSummary{
			SessionID: report.SessionID,
			AppID:     report.AppID,
			Mission:   report.Mission,
			Mode:      report.Mode,
			StartedAt: report.StartedAt,
			EndedAt:   report.EndedAt,
			Overall:   report.Scores.Overall,
			Findings:  len(report.Findings),
			Status:    report.Status,
			File:      path,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartedAt > out[j].StartedAt
	})
	return out, nil
}

func generateUxReportHTML(report *UxReport) string {
	if report == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>UX Report ")
	b.WriteString(report.SessionID)
	b.WriteString("</title><style>")
	b.WriteString("body{font-family:system-ui,sans-serif;max-width:900px;margin:2rem auto;padding:0 1rem;color:#111}")
	b.WriteString("h1{font-size:1.5rem}.scores{display:grid;grid-template-columns:repeat(5,1fr);gap:.75rem;margin:1rem 0}")
	b.WriteString(".score{background:#f4f4f5;border-radius:8px;padding:.75rem;text-align:center}")
	b.WriteString(".score strong{display:block;font-size:1.5rem}.finding{border-left:3px solid #ccc;padding:.5rem 1rem;margin:.5rem 0;background:#fafafa}")
	b.WriteString(".blocker{border-color:#dc2626}.major{border-color:#ea580c}.minor{border-color:#ca8a04}.positive{border-color:#16a34a}")
	b.WriteString("</style></head><body>")
	b.WriteString("<h1>UX Exploration Report</h1>")
	b.WriteString(fmt.Sprintf("<p><strong>App:</strong> %s &middot; <strong>Mode:</strong> %s</p>", report.AppID, report.Mode))
	if report.Mission != "" {
		b.WriteString(fmt.Sprintf("<p><strong>Mission:</strong> %s</p>", report.Mission))
	}
	b.WriteString(fmt.Sprintf("<p>%s → %s (%d ms)</p>", report.StartedAt, report.EndedAt, report.DurationMs))
	b.WriteString("<div class=\"scores\">")
	for _, dim := range []struct {
		label string
		val   int
	}{
		{"Overall", report.Scores.Overall},
		{"Coverage", report.Scores.Coverage},
		{"Stability", report.Scores.Stability},
		{"Friction", report.Scores.Friction},
		{"Clarity", report.Scores.Clarity},
	} {
		b.WriteString(fmt.Sprintf("<div class=\"score\"><strong>%d</strong>%s</div>", dim.val, dim.label))
	}
	b.WriteString("</div>")
	if report.Summary != "" {
		b.WriteString(fmt.Sprintf("<h2>Summary</h2><p>%s</p>", htmlEscape(report.Summary)))
	}
	b.WriteString(fmt.Sprintf("<h2>Findings (%d)</h2>", len(report.Findings)))
	for _, f := range report.Findings {
		cls := string(f.Severity)
		b.WriteString(fmt.Sprintf("<div class=\"finding %s\"><strong>[%s/%s]</strong> %s", cls, f.Severity, f.Category, htmlEscape(f.Description)))
		if f.Screen != "" {
			b.WriteString(fmt.Sprintf(" <em>(%s)</em>", htmlEscape(f.Screen)))
		}
		b.WriteString("</div>")
	}
	b.WriteString("</body></html>")
	return b.String()
}

func htmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func saveUxReportHTML(root string, report *UxReport) (string, error) {
	dir := uxReportsRoot(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, report.SessionID+".html")
	html := generateUxReportHTML(report)
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil { // #nosec G306
		return "", err
	}
	return path, nil
}

func uxReportModified(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return time.Now().Unix()
	}
	return info.ModTime().Unix()
}
