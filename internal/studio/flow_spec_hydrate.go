package studio

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mohamedsoufellou/choreo/pkg/flow"
	"gopkg.in/yaml.v3"
)

const agentMaxFlowSpecSteps = 80

// FlowSpec is minimal JSON from submit_flow_spec; server hydrates Maestro YAML.
type FlowSpec struct {
	Name             string            `json:"name"`
	AppID            string            `json:"appId"`
	LaunchApp        bool              `json:"launchApp"`
	UseRecordedSteps *bool             `json:"useRecordedSteps"`
	Steps            []json.RawMessage `json:"steps"`
}

func parseFlowSpec(input json.RawMessage) (FlowSpec, error) {
	var spec FlowSpec
	if err := json.Unmarshal(input, &spec); err != nil {
		return spec, fmt.Errorf("invalid flow spec JSON: %w", err)
	}
	spec.Name = strings.TrimSpace(spec.Name)
	spec.AppID = strings.TrimSpace(spec.AppID)
	if spec.Name == "" {
		return spec, fmt.Errorf("name is required")
	}
	useRecorded := spec.UseRecordedSteps == nil || *spec.UseRecordedSteps
	if useRecorded {
		// Steps may come from exploration journal at submit time.
		return spec, nil
	}
	if len(spec.Steps) == 0 && !spec.LaunchApp {
		return spec, fmt.Errorf("steps is required (or set launchApp: true, or useRecordedSteps: true)")
	}
	if len(spec.Steps) > agentMaxFlowSpecSteps {
		return spec, fmt.Errorf("too many steps (max %d)", agentMaxFlowSpecSteps)
	}
	return spec, nil
}

func hydrateFlowSpec(spec FlowSpec) (string, error) {
	var b strings.Builder
	if spec.AppID != "" {
		fmt.Fprintf(&b, "appId: %s\n", spec.AppID)
	}
	b.WriteString("---\n")

	stepLines := make([]string, 0, len(spec.Steps)+1)
	if spec.LaunchApp {
		stepLines = append(stepLines, "- launchApp")
	}
	for i, raw := range spec.Steps {
		line, err := flowSpecStepToYAML(raw)
		if err != nil {
			return "", fmt.Errorf("step %d: %w", i+1, err)
		}
		stepLines = append(stepLines, line)
	}

	stepsYAML := strings.Join(stepLines, "\n")
	if _, err := flow.ParseStepsYAML(stepsYAML); err != nil {
		return "", fmt.Errorf("invalid steps: %w", err)
	}
	b.WriteString(stepsYAML)
	if !strings.HasSuffix(stepsYAML, "\n") {
		b.WriteString("\n")
	}
	return b.String(), nil
}

func flowSpecStepToYAML(raw json.RawMessage) (string, error) {
	raw = json.RawMessage(strings.TrimSpace(string(raw)))
	if len(raw) == 0 {
		return "", fmt.Errorf("empty step")
	}

	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return maestroStepFragmentToLine(asString)
	}

	var asMap map[string]any
	if err := json.Unmarshal(raw, &asMap); err != nil {
		return "", fmt.Errorf("step must be a string or object")
	}
	if len(asMap) == 0 {
		return "", fmt.Errorf("empty step object")
	}
	yamlBytes, err := yaml.Marshal(asMap)
	if err != nil {
		return "", err
	}
	fragment := strings.TrimSpace(string(yamlBytes))
	return maestroStepFragmentToLine(fragment)
}

func maestroStepFragmentToLine(fragment string) (string, error) {
	fragment = strings.TrimSpace(fragment)
	if fragment == "" {
		return "", fmt.Errorf("empty step")
	}
	if strings.HasPrefix(fragment, "- ") {
		fragment = strings.TrimPrefix(fragment, "- ")
	}
	// Validate single step
	if _, err := flow.ParseStepsYAML(fragment); err != nil {
		return "", err
	}
	return "- " + fragment, nil
}
