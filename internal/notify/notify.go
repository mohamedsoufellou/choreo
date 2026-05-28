package notify

import "time"

// Config holds notification settings.
type Config struct {
	SlackWebhookURL string `json:"slack_webhook_url,omitempty"`
	TeamsWebhookURL string `json:"teams_webhook_url,omitempty"`
	Enabled         bool   `json:"enabled"`
	NotifyOnSuccess bool   `json:"notify_on_success"`
	NotifyOnFailure bool   `json:"notify_on_failure"`
}

// RunResult contains the info to include in notifications.
type RunResult struct {
	FlowName    string        `json:"flow_name"`
	Status      string        `json:"status"` // "passed", "failed", "error"
	Duration    time.Duration `json:"duration"`
	Device      string        `json:"device"`
	Platform    string        `json:"platform"`
	Error       string        `json:"error,omitempty"`
	StepsPassed int           `json:"steps_passed"`
	StepsTotal  int           `json:"steps_total"`
	Timestamp   time.Time     `json:"timestamp"`
}

// Notifier sends notifications.
type Notifier struct {
	config Config
}

// New creates a new Notifier with the given config.
func New(cfg Config) *Notifier {
	return &Notifier{config: cfg}
}

// Notify sends the run result to all configured channels.
func (n *Notifier) Notify(result RunResult) error {
	if !n.config.Enabled {
		return nil
	}
	if result.Status == "passed" && !n.config.NotifyOnSuccess {
		return nil
	}
	if result.Status == "failed" && !n.config.NotifyOnFailure {
		return nil
	}

	var errs []error
	if n.config.SlackWebhookURL != "" {
		if err := n.sendSlack(result); err != nil {
			errs = append(errs, err)
		}
	}
	if n.config.TeamsWebhookURL != "" {
		if err := n.sendTeams(result); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// SendTest sends a test notification to verify webhook configuration.
func (n *Notifier) SendTest() error {
	result := RunResult{
		FlowName:    "Test Notification",
		Status:      "passed",
		Duration:    5 * time.Second,
		Device:      "Test Device",
		Platform:    "test",
		StepsPassed: 10,
		StepsTotal:  10,
		Timestamp:   time.Now(),
	}
	// Force send regardless of config filters
	var errs []error
	if n.config.SlackWebhookURL != "" {
		if err := n.sendSlack(result); err != nil {
			errs = append(errs, err)
		}
	}
	if n.config.TeamsWebhookURL != "" {
		if err := n.sendTeams(result); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}
