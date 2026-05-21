package audit

import (
	"context"
	"net"

	"dms-2/internal/modules/core/auth"
	"dms-2/internal/platform/modulekit"
)

type Logger struct{ repo *Repository }

func NewLogger(repo *Repository) *Logger { return &Logger{repo: repo} }

// Log implements modulekit.AuditAPI.
func (l *Logger) Log(ctx context.Context, e modulekit.AuditEntry) {
	uid, _ := auth.UserIDFromContext(ctx)
	var uidp *int64
	if uid != 0 {
		uidp = &uid
	}
	var ip *net.IP
	if v, ok := ctx.Value(ipKey{}).(net.IP); ok {
		ip = &v
	}
	var ua *string
	if v, ok := ctx.Value(uaKey{}).(string); ok && v != "" {
		ua = &v
	}
	entry := Entry{
		UserID:    uidp,
		Module:    e.Module,
		Action:    e.Action,
		IPAddress: ip,
		UserAgent: ua,
		Metadata:  e.Metadata,
		Success:   e.Success,
	}
	if e.ResourceType != "" {
		entry.ResourceType = &e.ResourceType
	}
	if e.ResourceID != "" {
		entry.ResourceID = &e.ResourceID
	}
	if e.ErrorMessage != "" {
		entry.ErrorMessage = &e.ErrorMessage
	}
	_ = l.repo.Insert(ctx, entry)
}

type ipKey struct{}
type uaKey struct{}

func WithIP(ctx context.Context, ip net.IP) context.Context { return context.WithValue(ctx, ipKey{}, ip) }
func WithUA(ctx context.Context, ua string) context.Context { return context.WithValue(ctx, uaKey{}, ua) }
