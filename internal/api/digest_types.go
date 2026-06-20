package api

import "time"

const (
	SignalTypeChurn      = "churn_interaction"
	SignalTypeEscalation = "escalation"
	SignalTypeTicket     = "support_ticket"
)

// DigestSignal is the normalized shape for all three signal sources.
type DigestSignal struct {
	Type        string     `json:"type"`
	ID          string     `json:"id"`
	OccurredAt  time.Time  `json:"occurredAt"`
	Title       string     `json:"title"`
	Evidence    string     `json:"evidence,omitempty"`
	Severity    string     `json:"severity"` // critical | high | elevated
	Score       *float32   `json:"score,omitempty"`
	Link        string     `json:"link,omitempty"` // external URL (tickets); frontend derives internal routes
	CompanyID   string     `json:"companyId"`
	CompanyName string     `json:"companyName"`
	AckedBy     string     `json:"ackedBy,omitempty"`
	AckedAt     *time.Time `json:"ackedAt,omitempty"`
	// Disposition is set on acknowledged signals: "acknowledged" (re-surfaces
	// on new ticket activity) or "not_applicable" (permanently dismissed).
	Disposition string `json:"disposition,omitempty"`

	// updatedAt drives the ticket re-surface rule; not serialized.
	updatedAt time.Time
}

type DigestAccount struct {
	CompanyID     string         `json:"companyId"`
	CompanyName   string         `json:"companyName"`
	WorstSeverity string         `json:"worstSeverity"`
	Signals       []DigestSignal `json:"signals"`
}

type DigestResponse struct {
	Accounts     []DigestAccount `json:"accounts"`
	Acknowledged []DigestSignal  `json:"acknowledged"`
	Warnings     []string        `json:"warnings,omitempty"`
}
