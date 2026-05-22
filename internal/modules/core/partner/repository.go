package partner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("partner not found")

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const partnerCols = `id, kind, name, display_name, email, phone, tax_id, website, notes, active,
  address_line, city, province, postal_code, country_code,
  gender, birth_date, birth_place, national_id,
  legal_form, registration_no, established_at, parent_id,
  lang, timezone, created_at, created_by, updated_at, updated_by`

func scan(row pgx.Row) (*Partner, error) {
	var p Partner
	err := row.Scan(
		&p.ID, &p.Kind, &p.Name, &p.DisplayName, &p.Email, &p.Phone, &p.TaxID, &p.Website, &p.Notes, &p.Active,
		&p.AddressLine, &p.City, &p.Province, &p.PostalCode, &p.CountryCode,
		&p.Gender, &p.BirthDate, &p.BirthPlace, &p.NationalID,
		&p.LegalForm, &p.RegistrationNo, &p.EstablishedAt, &p.ParentID,
		&p.Lang, &p.Timezone, &p.CreatedAt, &p.CreatedBy, &p.UpdatedAt, &p.UpdatedBy,
	)
	return &p, err
}

func parseDate(s *string) *time.Time {
	if s == nil || *s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return nil
	}
	return &t
}

func (r *Repository) Create(ctx context.Context, in CreateInput) (*Partner, error) {
	var addrLine, city, province, postal, cc *string
	if in.Address != nil {
		addrLine, city, province, postal, cc = in.Address.Line, in.Address.City, in.Address.Province, in.Address.PostalCode, in.Address.CountryCode
	}
	var gender, birthPlace, nationalID *string
	var birthDate *time.Time
	if in.Person != nil {
		gender, birthPlace, nationalID = in.Person.Gender, in.Person.BirthPlace, in.Person.NationalID
		birthDate = parseDate(in.Person.BirthDate)
	}
	var legalForm, regNo *string
	var estab *time.Time
	var parentID *int64
	if in.Org != nil {
		legalForm, regNo, parentID = in.Org.LegalForm, in.Org.RegistrationNo, in.Org.ParentID
		estab = parseDate(in.Org.EstablishedAt)
	}
	row := r.pool.QueryRow(ctx, `
	INSERT INTO core_partner (
		kind, name, display_name, email, phone, tax_id, website, notes, active,
		address_line, city, province, postal_code, country_code,
		gender, birth_date, birth_place, national_id,
		legal_form, registration_no, established_at, parent_id,
		lang, timezone
	) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,COALESCE($9,true),
		$10,$11,$12,$13,COALESCE($14,'ID'),
		$15,$16,$17,$18,
		$19,$20,$21,$22,
		COALESCE($23,'id'),COALESCE($24,'Asia/Jakarta'))
	RETURNING `+partnerCols,
		in.Kind, in.Name, in.DisplayName, in.Email, in.Phone, in.TaxID, in.Website, in.Notes, in.Active,
		addrLine, city, province, postal, cc,
		gender, birthDate, birthPlace, nationalID,
		legalForm, regNo, estab, parentID,
		in.Lang, in.Timezone)
	return scan(row)
}

func (r *Repository) Get(ctx context.Context, id int64) (*Partner, error) {
	p, err := scan(r.pool.QueryRow(ctx, `SELECT `+partnerCols+` FROM core_partner WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) (*Partner, error) {
	var sets []string
	var args []any
	i := 1
	add := func(col string, v any) {
		sets = append(sets, fmt.Sprintf("%s=$%d", col, i))
		args = append(args, v)
		i++
	}
	if in.Name != nil        { add("name", *in.Name) }
	if in.DisplayName != nil { add("display_name", in.DisplayName) }
	if in.Email != nil       { add("email", in.Email) }
	if in.Phone != nil       { add("phone", in.Phone) }
	if in.TaxID != nil       { add("tax_id", in.TaxID) }
	if in.Website != nil     { add("website", in.Website) }
	if in.Notes != nil       { add("notes", in.Notes) }
	if in.Active != nil      { add("active", *in.Active) }
	if in.Address != nil {
		if in.Address.Line != nil        { add("address_line", in.Address.Line) }
		if in.Address.City != nil        { add("city", in.Address.City) }
		if in.Address.Province != nil    { add("province", in.Address.Province) }
		if in.Address.PostalCode != nil  { add("postal_code", in.Address.PostalCode) }
		if in.Address.CountryCode != nil { add("country_code", in.Address.CountryCode) }
	}
	if in.Person != nil {
		if in.Person.Gender != nil     { add("gender", in.Person.Gender) }
		if in.Person.BirthDate != nil  { add("birth_date", parseDate(in.Person.BirthDate)) }
		if in.Person.BirthPlace != nil { add("birth_place", in.Person.BirthPlace) }
		if in.Person.NationalID != nil { add("national_id", in.Person.NationalID) }
	}
	if in.Org != nil {
		if in.Org.LegalForm != nil      { add("legal_form", in.Org.LegalForm) }
		if in.Org.RegistrationNo != nil { add("registration_no", in.Org.RegistrationNo) }
		if in.Org.EstablishedAt != nil  { add("established_at", parseDate(in.Org.EstablishedAt)) }
		if in.Org.ParentID != nil       { add("parent_id", in.Org.ParentID) }
	}
	if in.Lang != nil     { add("lang", *in.Lang) }
	if in.Timezone != nil { add("timezone", *in.Timezone) }
	if len(sets) == 0 {
		return r.Get(ctx, id)
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE core_partner SET %s WHERE id=$%d RETURNING %s`, strings.Join(sets, ", "), i, partnerCols)
	p, err := scan(r.pool.QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repository) Delete(ctx context.Context, id int64, hard bool) error {
	if hard {
		_, err := r.pool.Exec(ctx, `DELETE FROM core_partner WHERE id=$1`, id)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE core_partner SET active=false WHERE id=$1`, id)
	return err
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]*Partner, error) {
	var conds []string
	var args []any
	i := 1
	if f.Kind != nil {
		conds = append(conds, fmt.Sprintf("kind=$%d", i))
		args = append(args, *f.Kind)
		i++
	}
	if f.Active != nil {
		conds = append(conds, fmt.Sprintf("active=$%d", i))
		args = append(args, *f.Active)
		i++
	}
	if f.Search != nil {
		conds = append(conds, fmt.Sprintf("(name ILIKE $%d OR email::text ILIKE $%d OR tax_id ILIKE $%d OR national_id ILIKE $%d)", i, i, i, i))
		args = append(args, "%"+*f.Search+"%")
		i++
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	q := fmt.Sprintf(`SELECT %s FROM core_partner %s ORDER BY id DESC LIMIT %d OFFSET %d`, partnerCols, where, limit, f.Offset)
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Partner
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---- Bank Account methods ----

const bankCols = `id, partner_id, bank_name, account_no, holder_name, label, is_default, active,
  created_at, created_by, updated_at, updated_by`

func scanBank(row pgx.Row) (*BankAccount, error) {
	var b BankAccount
	err := row.Scan(&b.ID, &b.PartnerID, &b.BankName, &b.AccountNo, &b.HolderName, &b.Label,
		&b.IsDefault, &b.Active, &b.CreatedAt, &b.CreatedBy, &b.UpdatedAt, &b.UpdatedBy)
	return &b, err
}

func (r *Repository) CreateBankAccount(ctx context.Context, partnerID int64, in BankAccountInput) (*BankAccount, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if in.IsDefault != nil && *in.IsDefault {
		_, err := tx.Exec(ctx,
			`UPDATE core_partner_bank_account SET is_default=false WHERE partner_id=$1 AND is_default AND active`,
			partnerID)
		if err != nil {
			return nil, err
		}
	}
	b, err := scanBank(tx.QueryRow(ctx, `
		INSERT INTO core_partner_bank_account (partner_id, bank_name, account_no, holder_name, label, is_default)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6, false)) RETURNING `+bankCols,
		partnerID, in.BankName, in.AccountNo, in.HolderName, in.Label, in.IsDefault))
	if err != nil {
		return nil, err
	}
	return b, tx.Commit(ctx)
}

func (r *Repository) ListBankAccounts(ctx context.Context, partnerID int64) ([]*BankAccount, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+bankCols+` FROM core_partner_bank_account WHERE partner_id=$1
		 ORDER BY is_default DESC, created_at DESC`, partnerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*BankAccount
	for rows.Next() {
		b, err := scanBank(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Repository) GetBankAccount(ctx context.Context, partnerID, bankID int64) (*BankAccount, error) {
	b, err := scanBank(r.pool.QueryRow(ctx,
		`SELECT `+bankCols+` FROM core_partner_bank_account WHERE id=$1 AND partner_id=$2`,
		bankID, partnerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

func (r *Repository) UpdateBankAccount(ctx context.Context, partnerID, bankID int64, in BankAccountInput) (*BankAccount, error) {
	b, err := scanBank(r.pool.QueryRow(ctx, `
		UPDATE core_partner_bank_account
		SET bank_name=$1, account_no=$2, holder_name=$3, label=$4
		WHERE id=$5 AND partner_id=$6 RETURNING `+bankCols,
		in.BankName, in.AccountNo, in.HolderName, in.Label, bankID, partnerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return b, err
}

func (r *Repository) DeleteBankAccount(ctx context.Context, partnerID, bankID int64, hard bool) error {
	if hard {
		_, err := r.pool.Exec(ctx, `DELETE FROM core_partner_bank_account WHERE id=$1 AND partner_id=$2`, bankID, partnerID)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE core_partner_bank_account SET active=false WHERE id=$1 AND partner_id=$2`, bankID, partnerID)
	return err
}

func (r *Repository) SetDefaultBankAccount(ctx context.Context, partnerID, bankID int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`UPDATE core_partner_bank_account SET is_default=false
		 WHERE partner_id=$1 AND id<>$2 AND is_default AND active`,
		partnerID, bankID)
	if err != nil {
		return err
	}

	cmd, err := tx.Exec(ctx,
		`UPDATE core_partner_bank_account SET is_default=true
		 WHERE id=$1 AND partner_id=$2 AND active`,
		bankID, partnerID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}
