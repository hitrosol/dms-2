package modulekit

import "context"

type RoleSpec struct {
	Code        string
	Label       string
	Description string
	PartnerKind string // "person", "organization", or "" for either
	ProfileURL  string // pattern with {partner_id}
	Icon        string
}

// PartnerRoleProvider is OPTIONAL — modules with roles implement, others skip.
// Type-asserted at use (not added to Module interface).
type PartnerRoleProvider interface {
	Roles() []RoleSpec
	RolesForPartner(ctx context.Context, partnerID int64) ([]string, error)
}
