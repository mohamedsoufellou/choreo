package visualregression

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// StepComparison holds the comparison data for one step
type StepComparison struct {
	StepIndex    int         `json:"step_index"`
	StepName     string      `json:"step_name"`
	BaselinePath string      `json:"baseline_path"`
	CurrentPath  string      `json:"current_path"`
	DiffPath     string      `json:"diff_path"`
	Result       *DiffResult `json:"result"`
}

// GenerateHTMLReport creates an HTML report with side-by-side visual comparisons
func GenerateHTMLReport(flowName string, comparisons []StepComparison, outputPath string) error {
	var sb strings.Builder

	sb.WriteString(`<!DOCTYPE html>
<html>
<head>
<title>Visual Regression Report - ` + flowName + `</title>
<style>
body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; background: #1a1a2e; color: #eee; margin: 0; padding: 20px; }
h1 { color: #fff; border-bottom: 2px solid #333; padding-bottom: 10px; }
.step { background: #16213e; border-radius: 8px; margin: 20px 0; padding: 20px; }
.step-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 15px; }
.step-title { font-size: 18px; font-weight: 600; }
.badge { padding: 4px 12px; border-radius: 12px; font-size: 12px; font-weight: 600; }
.badge-pass { background: #00c853; color: #000; }
.badge-fail { background: #ff1744; color: #fff; }
.images { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 10px; }
.img-container { text-align: center; }
.img-container img { max-width: 100%; border-radius: 4px; border: 1px solid #333; }
.img-label { font-size: 12px; color: #888; margin-top: 5px; }
.stats { color: #888; font-size: 14px; margin-top: 10px; }
.summary { background: #0f3460; padding: 15px; border-radius: 8px; margin-bottom: 20px; }
</style>
</head>
<body>
<h1>Visual Regression Report: ` + flowName + `</h1>
`)

	passCount := 0
	failCount := 0
	for _, c := range comparisons {
		if c.Result != nil && c.Result.Match {
			passCount++
		} else {
			failCount++
		}
	}

	sb.WriteString(fmt.Sprintf(`<div class="summary">
<strong>Summary:</strong> %d steps compared — %d passed, %d failed
</div>`, len(comparisons), passCount, failCount))

	for _, c := range comparisons {
		badge := `<span class="badge badge-pass">PASS</span>`
		if c.Result != nil && !c.Result.Match {
			badge = `<span class="badge badge-fail">FAIL</span>`
		}

		sb.WriteString(fmt.Sprintf(`<div class="step">
<div class="step-header">
<span class="step-title">Step %d: %s</span>
%s
</div>
<div class="images">`, c.StepIndex, c.StepName, badge))

		// Baseline
		sb.WriteString(`<div class="img-container">`)
		if img := embedImage(c.BaselinePath); img != "" {
			sb.WriteString(fmt.Sprintf(`<img src="%s" alt="Baseline"/>`, img))
		} else {
			sb.WriteString(`<p style="color:#666">No baseline</p>`)
		}
		sb.WriteString(`<div class="img-label">Baseline</div></div>`)

		// Current
		sb.WriteString(`<div class="img-container">`)
		if img := embedImage(c.CurrentPath); img != "" {
			sb.WriteString(fmt.Sprintf(`<img src="%s" alt="Current"/>`, img))
		} else {
			sb.WriteString(`<p style="color:#666">No screenshot</p>`)
		}
		sb.WriteString(`<div class="img-label">Current</div></div>`)

		// Diff
		sb.WriteString(`<div class="img-container">`)
		if img := embedImage(c.DiffPath); img != "" {
			sb.WriteString(fmt.Sprintf(`<img src="%s" alt="Diff"/>`, img))
		} else {
			sb.WriteString(`<p style="color:#666">No diff</p>`)
		}
		sb.WriteString(`<div class="img-label">Diff Overlay</div></div>`)

		sb.WriteString(`</div>`) // .images

		if c.Result != nil {
			sb.WriteString(fmt.Sprintf(`<div class="stats">Diff: %.2f%% (%d/%d pixels changed)</div>`,
				c.Result.DiffPercent, c.Result.DiffPixels, c.Result.TotalPixels))
		}

		sb.WriteString(`</div>`) // .step
	}

	sb.WriteString(`</body></html>`)

	return os.WriteFile(outputPath, []byte(sb.String()), 0o644)
}

func embedImage(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
