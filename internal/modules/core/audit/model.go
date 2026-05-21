package audit

import (
	"net"
	"time"
)

type Entry struct {
	ID            int64                  `json:"id"`
	OccurredAt    time.Time              `json:"occurred_at"`
	UserID        *int64                 `json:"user_id,omitempty"`
	Module        string                 `json:"module"`
	Action        string                 `json:"action"`
	ResourceType  *string                `json:"resource_type,omitempty"`
	ResourceID    *string                `json:"resource_id,omitempty"`
	IPAddress     *net.IP                `json:"ip_address,omitempty"`
	UserAgent     *string                `json:"user_agent,omitempty"`
	Metadata      map[string]any         `json:"metadata,omitempty"`
	Success       bool                   `json:"success"`
	ErrorMessage  *string                `json:"error_message,omitempty"`
}
