package group

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrImplicationCycle = errors.New("group: implication would create cycle")

type ImplicationRepo struct{ db *pgxpool.Pool }

func NewImplicationRepo(db *pgxpool.Pool) *ImplicationRepo { return &ImplicationRepo{db: db} }

// Add inserts (parent → child). Returns ErrImplicationCycle if child can
// reach parent via existing implications.
func (r *ImplicationRepo) Add(ctx context.Context, parentID, childID int64) error {
	if parentID == childID {
		return ErrImplicationCycle
	}
	// Check if childID can already reach parentID via transitive closure.
	var exists bool
	err := r.db.QueryRow(ctx, `
		WITH RECURSIVE reach AS (
			SELECT implied_group_id AS id FROM core_group_implications WHERE group_id = $1
			UNION
			SELECT i.implied_group_id FROM core_group_implications i
			JOIN reach r ON r.id = i.group_id
		)
		SELECT EXISTS (SELECT 1 FROM reach WHERE id = $2)
	`, childID, parentID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("cycle check: %w", err)
	}
	if exists {
		return ErrImplicationCycle
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO core_group_implications (group_id, implied_group_id) VALUES ($1,$2)
		ON CONFLICT DO NOTHING
	`, parentID, childID)
	return err
}

func (r *ImplicationRepo) Remove(ctx context.Context, parentID, childID int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM core_group_implications WHERE group_id=$1 AND implied_group_id=$2`, parentID, childID)
	return err
}

// EffectiveGroups returns the transitive closure of groups for a given user.
func (r *ImplicationRepo) EffectiveGroups(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE direct AS (
			SELECT group_id FROM core_user_groups WHERE user_id = $1
		),
		closure AS (
			SELECT group_id FROM direct
			UNION
			SELECT i.implied_group_id
			FROM core_group_implications i
			JOIN closure c ON c.group_id = i.group_id
		)
		SELECT DISTINCT group_id FROM closure
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
