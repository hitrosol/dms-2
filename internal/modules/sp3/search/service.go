// Package search implements workspace-scoped full-text search across
// native and imported documents (F17).
package search

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrForbidden = errors.New("search: forbidden")

type RoleChecker interface {
	IsWorkspaceMember(ctx context.Context, workspaceID, userID int64) (bool, error)
}

type Service struct {
	db   *pgxpool.Pool
	auth RoleChecker
}

func NewService(db *pgxpool.Pool, auth RoleChecker) *Service {
	return &Service{db: db, auth: auth}
}

type Hit struct {
	DocumentID     int64   `json:"document_id"`
	Title          string  `json:"title"`
	Type           string  `json:"type"`
	DocumentNumber *string `json:"document_number,omitempty"`
	Status         string  `json:"status"`
	Snippet        string  `json:"snippet"`
	HasPDF         bool    `json:"has_pdf"`
	Rank           float64 `json:"rank"`
	// Populated by SearchAll (global search) so the UI can show which
	// workspace a hit belongs to. Empty when returned from workspace-scoped
	// Search (caller already knows the workspace).
	WorkspaceID   int64  `json:"workspace_id,omitempty"`
	WorkspaceName string `json:"workspace_name,omitempty"`
}

func (s *Service) Search(ctx context.Context, callerID, workspaceID int64, q string, typeFilter string, limit int) ([]Hit, error) {
	ok, err := s.auth.IsWorkspaceMember(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrForbidden
	}

	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if q == "" {
		return []Hit{}, nil
	}

	typeCond := ""
	args := []any{q, workspaceID, limit}
	if typeFilter != "" {
		typeCond = " AND d.type = $4"
		args = append(args, typeFilter)
	}
	query := fmt.Sprintf(`
		SELECT d.id, d.title, d.type, d.document_number, d.status,
		       coalesce(ts_rank(d.search_tsv, q) + ts_rank(s.body_tsv, q), 0) AS rank,
		       coalesce(ts_headline('simple', s.body_text, q,
		         'MaxFragments=2,MinWords=5,MaxWords=15'), '') AS snippet,
		       EXISTS(SELECT 1 FROM sp3_document_import i WHERE i.document_id = d.id) AS has_pdf
		FROM sp3_document d
		LEFT JOIN sp3_document_search s ON s.document_id = d.id
		CROSS JOIN plainto_tsquery('simple', $1) q
		WHERE d.workspace_id = $2 AND d.status != 'archived'
		  AND (d.search_tsv @@ q OR s.body_tsv @@ q)
		  %s
		ORDER BY rank DESC, d.id DESC
		LIMIT $3
	`, typeCond)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search query: %w", err)
	}
	defer rows.Close()

	var out []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.DocumentID, &h.Title, &h.Type, &h.DocumentNumber, &h.Status,
			&h.Rank, &h.Snippet, &h.HasPDF); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// SearchAllFilters are the optional facet filters supported by global
// search. Empty fields are ignored. workspaceID=0 means any workspace.
type SearchAllFilters struct {
	Type        string
	WorkspaceID int64
	Status      string
}

// SearchAll runs the same FTS query as Search but across every workspace
// the caller is a member of (via sp3_workspace_member). Each hit carries
// its workspace id + name so the UI can render context. Optional facet
// filters (type, workspace, status) narrow the result set further.
func (s *Service) SearchAll(ctx context.Context, callerID int64, q string, f SearchAllFilters, limit int) ([]Hit, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if q == "" {
		return []Hit{}, nil
	}

	conds := ""
	args := []any{q, callerID, limit}
	add := func(col, val string) {
		args = append(args, val)
		conds += fmt.Sprintf(" AND %s = $%d", col, len(args))
	}
	if f.Type != "" {
		add("d.type", f.Type)
	}
	if f.Status != "" {
		add("d.status::text", f.Status)
	}
	if f.WorkspaceID != 0 {
		args = append(args, f.WorkspaceID)
		conds += fmt.Sprintf(" AND d.workspace_id = $%d", len(args))
	}
	query := fmt.Sprintf(`
		SELECT d.id, d.title, d.type, d.document_number, d.status,
		       coalesce(ts_rank(d.search_tsv, q) + ts_rank(s.body_tsv, q), 0) AS rank,
		       coalesce(ts_headline('simple', s.body_text, q,
		         'MaxFragments=2,MinWords=5,MaxWords=15'), '') AS snippet,
		       EXISTS(SELECT 1 FROM sp3_document_import i WHERE i.document_id = d.id) AS has_pdf,
		       d.workspace_id, w.name AS workspace_name
		FROM sp3_document d
		JOIN sp3_workspace_member m
		  ON m.workspace_id = d.workspace_id AND m.user_id = $2
		JOIN sp3_workspace w ON w.id = d.workspace_id
		LEFT JOIN sp3_document_search s ON s.document_id = d.id
		CROSS JOIN plainto_tsquery('simple', $1) q
		WHERE d.status != 'archived'
		  AND (d.search_tsv @@ q OR s.body_tsv @@ q)
		  %s
		ORDER BY rank DESC, d.id DESC
		LIMIT $3
	`, conds)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search all query: %w", err)
	}
	defer rows.Close()

	var out []Hit
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.DocumentID, &h.Title, &h.Type, &h.DocumentNumber, &h.Status,
			&h.Rank, &h.Snippet, &h.HasPDF, &h.WorkspaceID, &h.WorkspaceName); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
