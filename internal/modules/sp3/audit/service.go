package audit

import (
	"context"
	"log/slog"
	"net"

	"dms-2/internal/modules/core/auth"
)

// UsernameResolver looks up a username for a user_id. Implemented by
// email.DBResolver (already used by F7/F15 for the same purpose).
type UsernameResolver interface {
	ResolveUsername(ctx context.Context, userID int64) (string, error)
}

type Service struct {
	repo     *Repository
	resolver UsernameResolver
}

func NewService(repo *Repository, resolver UsernameResolver) *Service {
	return &Service{repo: repo, resolver: resolver}
}

// Context keys for IP / UA. Set by middleware at the HTTP boundary; for
// non-HTTP callers (background jobs) these are nil.
type ipKey struct{}
type uaKey struct{}

func WithIP(ctx context.Context, ip net.IP) context.Context { return context.WithValue(ctx, ipKey{}, ip) }
func WithUA(ctx context.Context, ua string) context.Context { return context.WithValue(ctx, uaKey{}, ua) }

// Log is sync best-effort: insert errors are logged via slog and not
// propagated. The caller's transaction has already committed.
func (s *Service) Log(ctx context.Context, e Entry) {
	var actorID *int64
	var actorUsername *string
	if uid, ok := auth.UserIDFromContext(ctx); ok && uid != 0 {
		actorID = &uid
		if s.resolver != nil {
			if name, err := s.resolver.ResolveUsername(ctx, uid); err == nil && name != "" {
				actorUsername = &name
			}
		}
	}
	var ip *net.IP
	if v, ok := ctx.Value(ipKey{}).(net.IP); ok {
		ip = &v
	}
	var ua *string
	if v, ok := ctx.Value(uaKey{}).(string); ok && v != "" {
		ua = &v
	}
	// Default Success to true when caller did not explicitly opt in to failure.
	if e.ErrorMessage == "" {
		e.Success = true
	}
	if err := s.repo.Insert(ctx, e, actorID, actorUsername, ip, ua); err != nil {
		slog.Error("sp3 audit insert failed",
			"action", e.Action,
			"workspace_id", e.WorkspaceID,
			"document_id", e.DocumentID,
			"err", err,
		)
	}
}
