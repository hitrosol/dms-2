package partner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"dms-2/internal/modules/core/partner"
)

func TestValidateKindFields_PersonRejectsOrg(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindPerson, nil, &partner.OrgFieldsInput{LegalForm: pp("PT")})
	assert.ErrorIs(t, err, partner.ErrKindMismatch)
}

func TestValidateKindFields_OrgRejectsPerson(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindOrganization, &partner.PersonFieldsInput{Gender: pp("male")}, nil)
	assert.ErrorIs(t, err, partner.ErrKindMismatch)
}

func TestValidateKindFields_PersonValid(t *testing.T) {
	pp := func(s string) *string { return &s }
	err := partner.ValidateKindFields(partner.KindPerson, &partner.PersonFieldsInput{Gender: pp("male")}, nil)
	assert.NoError(t, err)
}
