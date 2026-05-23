package partner

import "time"

type Kind string

const (
	KindPerson       Kind = "person"
	KindOrganization Kind = "organization"
)

type Partner struct {
	ID             int64      `json:"id"`
	Kind           Kind       `json:"kind"`
	Name           string     `json:"name"`
	DisplayName    *string    `json:"display_name,omitempty"`
	Email          *string    `json:"email,omitempty"`
	Phone          *string    `json:"phone,omitempty"`
	TaxID          *string    `json:"tax_id,omitempty"`
	Website        *string    `json:"website,omitempty"`
	Notes          *string    `json:"notes,omitempty"`
	Active         bool       `json:"active"`
	AddressLine    *string    `json:"address_line,omitempty"`
	City           *string    `json:"city,omitempty"`
	Province       *string    `json:"province,omitempty"`
	PostalCode     *string    `json:"postal_code,omitempty"`
	CountryCode    *string    `json:"country_code,omitempty"`
	Gender         *string    `json:"gender,omitempty"`
	BirthDate      *time.Time `json:"birth_date,omitempty"`
	BirthPlace     *string    `json:"birth_place,omitempty"`
	NationalID     *string    `json:"national_id,omitempty"`
	LegalForm      *string    `json:"legal_form,omitempty"`
	RegistrationNo *string    `json:"registration_no,omitempty"`
	EstablishedAt  *time.Time `json:"established_at,omitempty"`
	ParentID       *int64     `json:"parent_id,omitempty"`
	Lang           string     `json:"lang"`
	Timezone       string     `json:"timezone"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedBy      *int64     `json:"created_by,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
	UpdatedBy      *int64     `json:"updated_by,omitempty"`
}

type AddressInput struct {
	Line        *string `json:"line"         validate:"omitempty,max=500"`
	City        *string `json:"city"         validate:"omitempty,max=100"`
	Province    *string `json:"province"     validate:"omitempty,max=100"`
	PostalCode  *string `json:"postal_code"  validate:"omitempty,max=20"`
	CountryCode *string `json:"country_code" validate:"omitempty,len=2"`
}

type PersonFieldsInput struct {
	Gender     *string `json:"gender"      validate:"omitempty,oneof=male female other"`
	BirthDate  *string `json:"birth_date"  validate:"omitempty,datetime=2006-01-02"`
	BirthPlace *string `json:"birth_place" validate:"omitempty,max=100"`
	NationalID *string `json:"national_id" validate:"omitempty,len=16,numeric"`
}

func (p *PersonFieldsInput) Empty() bool {
	return p == nil || (p.Gender == nil && p.BirthDate == nil && p.BirthPlace == nil && p.NationalID == nil)
}

type OrgFieldsInput struct {
	LegalForm      *string `json:"legal_form"      validate:"omitempty,max=50"`
	RegistrationNo *string `json:"registration_no" validate:"omitempty,max=100"`
	EstablishedAt  *string `json:"established_at"  validate:"omitempty,datetime=2006-01-02"`
	ParentID       *int64  `json:"parent_id"       validate:"omitempty,gt=0"`
}

func (o *OrgFieldsInput) Empty() bool {
	return o == nil || (o.LegalForm == nil && o.RegistrationNo == nil && o.EstablishedAt == nil && o.ParentID == nil)
}

type CreateInput struct {
	Kind        Kind               `json:"kind"           validate:"required,oneof=person organization"`
	Name        string             `json:"name"           validate:"required,min=2,max=255"`
	DisplayName *string            `json:"display_name"   validate:"omitempty,max=255"`
	Email       *string            `json:"email"          validate:"omitempty,email,max=255"`
	Phone       *string            `json:"phone"          validate:"omitempty,max=50"`
	TaxID       *string            `json:"tax_id"         validate:"omitempty,max=50"`
	Website     *string            `json:"website"        validate:"omitempty,url,max=255"`
	Notes       *string            `json:"notes"`
	Active      *bool              `json:"active"`
	Address     *AddressInput      `json:"address"`
	Person      *PersonFieldsInput `json:"person"`
	Org         *OrgFieldsInput    `json:"organization"`
	Lang        *string            `json:"lang"     validate:"omitempty,oneof=id en"`
	Timezone    *string            `json:"timezone" validate:"omitempty,max=50"`
}

type UpdateInput struct {
	Name        *string            `json:"name"          validate:"omitempty,min=2,max=255"`
	DisplayName *string            `json:"display_name"  validate:"omitempty,max=255"`
	Email       *string            `json:"email"         validate:"omitempty,email,max=255"`
	Phone       *string            `json:"phone"         validate:"omitempty,max=50"`
	TaxID       *string            `json:"tax_id"        validate:"omitempty,max=50"`
	Website     *string            `json:"website"       validate:"omitempty,url,max=255"`
	Notes       *string            `json:"notes"`
	Active      *bool              `json:"active"`
	Address     *AddressInput      `json:"address"`
	Person      *PersonFieldsInput `json:"person"`
	Org         *OrgFieldsInput    `json:"organization"`
	Lang        *string            `json:"lang"     validate:"omitempty,oneof=id en"`
	Timezone    *string            `json:"timezone" validate:"omitempty,max=50"`
}

type ListFilter struct {
	Kind   *Kind
	Search *string
	Active *bool
	Limit  int
	Offset int
}
