package notify

import (
	"fmt"
	"time"
)

type slackMessage struct {
	Blocks []slackBlock `json:"blocks"`
}

type slackBlock struct {
	Type   string      `json:"type"`
	Text   *slackText  `json:"text,omitempty"`
	Fields []slackText `json:"fields,omitempty"`
}

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (n *Notifier) sendSlack(result RunResult) error {
	emoji := "✅"
	color := "good"
	if result.Status == "failed" || result.Status == "error" {
		emoji = "❌"
		color = "danger"
	}
	_ = color // for future attachment-based messages

	blocks := []slackBlock{
		{
			Type: "header",
			Text: &slackText{Type: "plain_text", Text: fmt.Sprintf("%s Choreo Test: %s", emoji, result.FlowName)},
		},
		{
			Type: "section",
			Fields: []slackText{
				{Type: "mrkdwn", Text: fmt.Sprintf("*Status:*\n%s %s", emoji, result.Status)},
				{Type: "mrkdwn", Text: fmt.Sprintf("*Duration:*\n%s", result.Duration.Round(time.Millisecond))},
				{Type: "mrkdwn", Text: fmt.Sprintf("*Device:*\n%s", result.Device)},
				{Type: "mrkdwn", Text: fmt.Sprintf("*Platform:*\n%s", result.Platform)},
				{Type: "mrkdwn", Text: fmt.Sprintf("*Steps:*\n%d/%d passed", result.StepsPassed, result.StepsTotal)},
				{Type: "mrkdwn", Text: fmt.Sprintf("*Time:*\n%s", result.Timestamp.Format("15:04:05"))},
			},
		},
	}

	if result.Error != "" {
		blocks = append(blocks, slackBlock{
			Type: "section",
			Text: &slackText{Type: "mrkdwn", Text: fmt.Sprintf("*Error:*\n```%s```", result.Error)},
		})
	}

	msg := slackMessage{Blocks: blocks}
	return n.postWebhook(n.config.SlackWebhookURL, msg)
}
