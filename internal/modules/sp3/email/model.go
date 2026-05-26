// Package email implements the SP3 email outbox: persisted email rows plus a
// background worker that flushes them via SMTP. First consumer is mention
// notifications; F15 workflow emails will reuse the same infrastructure.
package email

import (
	"encoding/json"
	"time"
)

type Kind string

const (
	KindMention  Kind = "mention"
	KindWorkflow Kind = "workflow"
)

// Outbox is the persisted shape for one row in sp3_email_outbox. Created via
// (Repository).Enqueue, drained by Worker.
type Outbox struct {
	ID          int64
	ToUserID    int64
	Subject     string
	BodyText    string
	BodyHTML    *string
	Payload     json.RawMessage
	Kind        Kind
	CoalesceKey *string
	CreatedAt   time.Time
	SentAt      *time.Time
	Attempts    int
	LastError   *string
}

// EnqueueInput is what callers pass to Repository.Enqueue. CoalesceKey is
// optional; if set, repository deduplicates against rows in the coalesce
// window (see coalesce.go).
type EnqueueInput struct {
	ToUserID    int64
	Subject     string
	BodyText    string
	BodyHTML    *string
	Payload     json.RawMessage
	Kind        Kind
	CoalesceKey *string
}
