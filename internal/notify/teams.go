package notify

import (
	"fmt"
	"time"
)

type teamsMessage struct {
	Type       string         `json:"@type"`
	Context    string         `json:"@context"`
	ThemeColor string         `json:"themeColor"`
	Summary    string         `json:"summary"`
	Sections   []teamsSection `json:"sections"`
}

type teamsSection struct {
	ActivityTitle    string      `json:"activityTitle"`
	ActivitySubtitle string      `json:"activitySubtitle"`
	Facts            []teamsFact `json:"facts"`
	Markdown         bool        `json:"markdown"`
	Text             string      `json:"text,omitempty"`
}

type teamsFact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (n *Notifier) sendTeams(result RunResult) error {
	color := "00c853" // green
	emoji := "✅"
	if result.Status == "failed" || result.Status == "error" {
		color = "ff1744" // red
		emoji = "❌"
	}

	facts := []teamsFact{
		{Name: "Status", Value: fmt.Sprintf("%s %s", emoji, result.Status)},
		{Name: "Duration", Value: result.Duration.Round(time.Millisecond).String()},
		{Name: "Device", Value: result.Device},
		{Name: "Platform", Value: result.Platform},
		{Name: "Steps", Value: fmt.Sprintf("%d/%d passed", result.StepsPassed, result.StepsTotal)},
		{Name: "Time", Value: result.Timestamp.Format("2006-01-02 15:04:05")},
	}

	if result.Error != "" {
		facts = append(facts, teamsFact{Name: "Error", Value: result.Error})
	}

	msg := teamsMessage{
		Type:       "MessageCard",
		Context:    "http://schema.org/extensions",
		ThemeColor: color,
		Summary:    fmt.Sprintf("Choreo: %s - %s", result.FlowName, result.Status),
		Sections: []teamsSection{
			{
				ActivityTitle:    fmt.Sprintf("Choreo Test Run: %s", result.FlowName),
				ActivitySubtitle: fmt.Sprintf("Run completed at %s", result.Timestamp.Format("15:04:05")),
				Facts:            facts,
				Markdown:         true,
			},
		},
	}

	return n.postWebhook(n.config.TeamsWebhookURL, msg)
}
