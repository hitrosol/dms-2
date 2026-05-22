package partner

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"dms-2/internal/platform/modulekit"
)

type AttachedRole struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	ProfileURL string `json:"profile_url"`
	Icon       string `json:"icon"`
}

type RoleService struct{ registry *modulekit.Registry }

func NewRoleService(reg *modulekit.Registry) *RoleService { return &RoleService{registry: reg} }

func (s *RoleService) AttachedRoles(ctx context.Context, partnerID int64) ([]AttachedRole, error) {
	providers := s.registry.CollectRoleProviders()
	type result struct {
		entry modulekit.RoleProviderEntry
		codes []string
		err   error
	}
	results := make([]result, len(providers))

	var wg sync.WaitGroup
	for i, e := range providers {
		wg.Add(1)
		go func(i int, e modulekit.RoleProviderEntry) {
			defer wg.Done()
			codes, err := e.Provider.RolesForPartner(ctx, partnerID)
			results[i] = result{e, codes, err}
		}(i, e)
	}
	wg.Wait()

	var out []AttachedRole
	for _, r := range results {
		if r.err != nil {
			slog.ErrorContext(ctx, "RolesForPartner failed",
				"module", r.entry.Module.Name(), "error", r.err)
			continue
		}
		for _, code := range r.codes {
			spec, ok := r.entry.Specs[code]
			if !ok {
				continue
			}
			out = append(out, AttachedRole{
				Code:  code,
				Label: spec.Label,
				Icon:  spec.Icon,
				ProfileURL: strings.ReplaceAll(spec.ProfileURL,
					"{partner_id}", strconv.FormatInt(partnerID, 10)),
			})
		}
	}
	return out, nil
}
