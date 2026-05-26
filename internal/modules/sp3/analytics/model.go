// Package analytics implements the SP3 dashboard (F16). Read-only aggregations
// over existing tables — no new persistence, no instrumentation.
package analytics

import "time"

type Summary struct {
	Scope    Scope    `json:"scope"`
	Counts   Counts   `json:"counts"`
	Workflow Workflow `json:"workflow"`
	Ack      Ack      `json:"ack"`
	Activity Activity `json:"activity"`
}

type Scope struct {
	WorkspaceID *int64    `json:"workspace_id,omitempty"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
}

type Counts struct {
	TotalActive     int            `json:"total_active"`
	ByType          map[string]int `json:"by_type"`
	ByStatus        map[string]int `json:"by_status"`
	AckPendingTotal int            `json:"ack_pending_total"`
}

type Workflow struct {
	AvgDaysToApproval *float64     `json:"avg_days_to_approval"`
	ApprovedPerDay    []DayCount   `json:"approved_per_day"`
	TopApprovers      []NamedCount `json:"top_approvers"`
}

type Ack struct {
	WorkspaceAvgRate float64           `json:"workspace_avg_rate"`
	TopPendingDocs   []TopPendingDoc   `json:"top_pending_docs"`
	PerWorkspace     []WorkspaceAckRow `json:"per_workspace"`
}

type Activity struct {
	PerDay          []DayCount     `json:"per_day"`
	ByCategory      map[string]int `json:"by_category"`
	TopContributors []NamedCount   `json:"top_contributors"`
}

type DayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type NamedCount struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Count    int    `json:"count"`
}

type TopPendingDoc struct {
	DocID    int64  `json:"doc_id"`
	Title    string `json:"title"`
	Pending  int    `json:"pending"`
	Eligible int    `json:"eligible"`
}

type WorkspaceAckRow struct {
	WorkspaceID int64   `json:"workspace_id"`
	Name        string  `json:"name"`
	DocCount    int     `json:"doc_count"`
	Rate        float64 `json:"rate"`
}

type QueryParams struct {
	WorkspaceIDs        []int64
	From                time.Time
	To                  time.Time
	IncludePerWorkspace bool
}
