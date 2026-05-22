package partner

import "time"

type Kind string

const (
	KindPerson       Kind = "person"
	KindOrganization Kind = "organization"
)

type Partner struct {
	ID             int64
	Kind           Kind
	Name           string
	DisplayName    *string
	Email          *string
	Phone          *string
	TaxID          *string
	Website        *string
	Notes          *string
	Active         bool
	AddressLine    *string
	City           *string
	Province       *string
	PostalCode     *string
	CountryCode    *string
	Gender         *string
	BirthDate      *time.Time
	BirthPlace     *string
	NationalID     *string
	LegalForm      *string
	RegistrationNo *string
	EstablishedAt  *time.Time
	ParentID       *int64
	Lang           string
	Timezone       string
	CreatedAt      time.Time
	CreatedBy      *int64
	UpdatedAt      time.Time
	UpdatedBy      *int64
}

type BankAccount struct {
	ID         int64
	PartnerID  int64
	BankName   string
	AccountNo  string
	HolderName string
	Label      *string
	IsDefault  bool
	Active     bool
	CreatedAt  time.Time
	CreatedBy  *int64
	UpdatedAt  time.Time
	UpdatedBy  *int64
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

type BankAccountInput struct {
	BankName   string  `json:"bank_name"   validate:"required,max=100"`
	AccountNo  string  `json:"account_no"  validate:"required,max=50"`
	HolderName string  `json:"holder_name" validate:"required,max=255"`
	Label      *string `json:"label"       validate:"omitempty,max=50"`
	IsDefault  *bool   `json:"is_default"`
}

type ListFilter struct {
	Kind   *Kind
	Search *string
	Active *bool
	Limit  int
	Offset int
}
