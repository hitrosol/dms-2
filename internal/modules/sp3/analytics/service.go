package analytics

import (
	"context"
	"time"
)

type Service struct {
	repo *Repository
	az   Authorizer
}

func NewService(repo *Repository, az Authorizer) *Service {
	return &Service{repo: repo, az: az}
}

// Summary orchestrates the 4 repository methods + applies default date range.
func (s *Service) Summary(ctx context.Context, callerID int64, workspaceID *int64, from, to *time.Time) (Summary, error) {
	scope, err := Authorize(ctx, s.az, QueryRequest{CallerID: callerID, WorkspaceID: workspaceID})
	if err != nil {
		return Summary{}, err
	}

	toT := time.Now()
	if to != nil {
		toT = *to
	}
	fromT := toT.Add(-30 * 24 * time.Hour)
	if from != nil {
		fromT = *from
	}

	params := QueryParams{
		WorkspaceIDs:        scope.WorkspaceIDs,
		From:                fromT,
		To:                  toT,
		IncludePerWorkspace: scope.IncludePerWorkspace,
	}

	counts, err := s.repo.LoadCounts(ctx, params)
	if err != nil {
		return Summary{}, err
	}
	workflow, err := s.repo.LoadWorkflow(ctx, params)
	if err != nil {
		return Summary{}, err
	}
	ack, err := s.repo.LoadAck(ctx, params)
	if err != nil {
		return Summary{}, err
	}
	activity, err := s.repo.LoadActivity(ctx, params)
	if err != nil {
		return Summary{}, err
	}

	return Summary{
		Scope:    Scope{WorkspaceID: workspaceID, From: fromT, To: toT},
		Counts:   counts,
		Workflow: workflow,
		Ack:      ack,
		Activity: activity,
	}, nil
}
