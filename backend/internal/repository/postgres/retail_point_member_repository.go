package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type RetailPointMemberRepository struct {
	db DB
}

func NewRetailPointMemberRepository(db DB) *RetailPointMemberRepository {
	return &RetailPointMemberRepository{db: db}
}

func (r *RetailPointMemberRepository) Add(ctx context.Context, m *domain.RetailPointMember) error {
	const q = `INSERT INTO retail_point_members (id, retail_point_id, client_id, created_at) VALUES ($1, $2, $3, $4)`
	_, err := r.db.Exec(ctx, q, m.ID, m.RetailPointID, m.ClientID, m.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert retail point member: %w", err)
	}
	return nil
}

func (r *RetailPointMemberRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointMember, error) {
	const q = `SELECT id, retail_point_id, client_id, created_at FROM retail_point_members WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *RetailPointMemberRepository) GetByTelegramID(ctx context.Context, telegramID int64) (*domain.RetailPointMember, error) {
	const q = `
		SELECT rpm.id, rpm.retail_point_id, rpm.client_id, rpm.created_at
		FROM retail_point_members rpm
		JOIN clients c ON c.id = rpm.client_id
		WHERE c.telegram_chat_id = $1
		LIMIT 1`
	return r.scanOne(r.db.QueryRow(ctx, q, telegramID))
}

func (r *RetailPointMemberRepository) GetByClientID(ctx context.Context, clientID uuid.UUID) ([]*domain.RetailPointMember, error) {
	const q = `SELECT id, retail_point_id, client_id, created_at FROM retail_point_members WHERE client_id = $1`
	return r.scanMany(r.db.Query(ctx, q, clientID))
}

func (r *RetailPointMemberRepository) GetByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.RetailPointMember, error) {
	const q = `SELECT id, retail_point_id, client_id, created_at FROM retail_point_members WHERE retail_point_id = $1`
	return r.scanMany(r.db.Query(ctx, q, retailPointID))
}

func (r *RetailPointMemberRepository) GetByRetailPointAndClient(ctx context.Context, retailPointID, clientID uuid.UUID) (*domain.RetailPointMember, error) {
	const q = `SELECT id, retail_point_id, client_id, created_at FROM retail_point_members WHERE retail_point_id = $1 AND client_id = $2`
	return r.scanOne(r.db.QueryRow(ctx, q, retailPointID, clientID))
}

func (r *RetailPointMemberRepository) Exists(ctx context.Context, retailPointID, clientID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM retail_point_members WHERE retail_point_id = $1 AND client_id = $2)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, retailPointID, clientID).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists retail point member: %w", err)
	}
	return exists, nil
}

func (r *RetailPointMemberRepository) Update(ctx context.Context, m *domain.RetailPointMember) error {
	const q = `UPDATE retail_point_members SET retail_point_id = $2, client_id = $3 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, m.ID, m.RetailPointID, m.ClientID)
	if err != nil {
		return fmt.Errorf("update retail point member: %w", err)
	}
	return nil
}

func (r *RetailPointMemberRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM retail_point_members WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete retail point member: %w", err)
	}
	return nil
}

func (r *RetailPointMemberRepository) scanOne(row pgx.Row) (*domain.RetailPointMember, error) {
	var m domain.RetailPointMember
	err := row.Scan(&m.ID, &m.RetailPointID, &m.ClientID, &m.CreatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan retail point member: %w", err)
	}
	return &m, nil
}

func (r *RetailPointMemberRepository) scanMany(rows pgx.Rows, err error) ([]*domain.RetailPointMember, error) {
	if err != nil {
		return nil, fmt.Errorf("query retail point members: %w", err)
	}
	defer rows.Close()

	var result []*domain.RetailPointMember
	for rows.Next() {
		var m domain.RetailPointMember
		if err := rows.Scan(&m.ID, &m.RetailPointID, &m.ClientID, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan retail point member: %w", err)
		}
		result = append(result, &m)
	}
	return result, rows.Err()
}
