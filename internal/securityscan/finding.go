package securityscan

import "time"

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// Finding is a security issue detected in a captured HTTP request/response.
type Finding struct {
	ID          string   `json:"id"`
	RequestID   string   `json:"requestId"`
	Severity    Severity `json:"severity"`
	Category    string   `json:"category"`
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	Evidence    string   `json:"evidence,omitempty"`
	Remediation string   `json:"remediation,omitempty"`
	Tier        int      `json:"tier"`
	CreatedAt   int64    `json:"createdAt"`
}

func newFinding(requestID, category string, severity Severity, title, detail, evidence, remediation string) Finding {
	return Finding{
		ID:          requestID + ":" + category,
		RequestID:   requestID,
		Severity:    severity,
		Category:    category,
		Title:       title,
		Detail:      detail,
		Evidence:    evidence,
		Remediation: remediation,
		Tier:        1,
		CreatedAt:   time.Now().UnixMilli(),
	}
}
