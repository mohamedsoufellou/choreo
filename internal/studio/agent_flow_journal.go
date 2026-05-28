package studio

import (
	"encoding/json"
	"fmt"
	"strings"
)

func normalizeStepForCompare(yaml string) string {
	yaml = strings.TrimSpace(yaml)
	yaml = strings.TrimPrefix(yaml, "- ")
	yaml = strings.TrimSpace(yaml)
	yaml = strings.Join(strings.Fields(yaml), " ")
	return strings.ToLower(yaml)
}

func journalStepsToNormalized(steps []recordedStep) []string {
	out := make([]string, 0, len(steps))
	for _, st := range steps {
		if n := normalizeStepForCompare(st.YAML); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func flowSpecStepsToNormalized(rawSteps []json.RawMessage) ([]string, error) {
	out := make([]string, 0, len(rawSteps))
	for i, raw := range rawSteps {
		line, err := flowSpecStepToYAML(raw)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i+1, err)
		}
		if n := normalizeStepForCompare(line); n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

func recordedStepsToFlowSpecSteps(steps []recordedStep) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(steps))
	for _, st := range steps {
		yaml := strings.TrimPrefix(strings.TrimSpace(st.YAML), "- ")
		yaml = strings.TrimSpace(yaml)
		if yaml == "" {
			continue
		}
		raw, err := json.Marshal(yaml)
		if err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(raw))
	}
	return out, nil
}

// specStepsMatchJournal reports whether model-provided steps align with the journal
// (identical, or model steps are a contiguous subsequence of journal steps).
func specStepsMatchJournal(journal, model []string) bool {
	if len(model) == 0 {
		return true
	}
	if len(journal) == 0 {
		return false
	}
	if len(model) == len(journal) {
		for i := range model {
			if model[i] != journal[i] {
				return false
			}
		}
		return true
	}
	if len(model) > len(journal) {
		return false
	}
	for start := 0; start <= len(journal)-len(model); start++ {
		match := true
		for i := range model {
			if journal[start+i] != model[i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func diffSpecFromJournal(journal, model []string) map[string]any {
	inJournal := make(map[string]struct{}, len(journal))
	for _, s := range journal {
		inJournal[s] = struct{}{}
	}
	onlyInModel := make([]string, 0)
	for _, s := range model {
		if _, ok := inJournal[s]; !ok {
			onlyInModel = append(onlyInModel, s)
		}
	}
	return map[string]any{
		"journalStepCount": len(journal),
		"modelStepCount":   len(model),
		"onlyInModelSteps": onlyInModel,
		"match":            specStepsMatchJournal(journal, model),
	}
}

func journalContainsLaunchApp(steps []recordedStep) bool {
	for _, st := range steps {
		n := normalizeStepForCompare(st.YAML)
		if strings.HasPrefix(n, "launchapp") {
			return true
		}
	}
	return false
}
