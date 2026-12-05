package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type InviteCodeRepository struct {
	db DB
}

func NewInviteCodeRepository(db DB) *InviteCodeRepository {
	return &InviteCodeRepository{db: db}
}

func (r *InviteCodeRepository) Add(ctx context.Context, c *domain.ClientInviteCode) error {
	const q = `
		INSERT INTO retail_point_invite_codes (
			id, retail_point_id, encrypted_code, code_hash, is_active,
			last_activated_client_id, last_activated_at, created_by_employee_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`
	_, err := r.db.Exec(ctx, q,
		c.ID, c.RetailPointID, c.EncryptedCode, c.CodeHash, c.IsActive,
		c.LastActivatedClientID, c.LastActivatedAt, c.CreatedByEmployeeID, c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert invite code: %w", err)
	}
	return nil
}

func (r *InviteCodeRepository) AddMany(ctx context.Context, codes []*domain.ClientInviteCode) error {
	for _, c := range codes {
		if err := r.Add(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

func (r *InviteCodeRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.ClientInviteCode, error) {
	const q = `
		SELECT id, retail_point_id, encrypted_code, code_hash, is_active,
		       last_activated_client_id, last_activated_at, created_by_employee_id, created_at, updated_at
		FROM retail_point_invite_codes WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *InviteCodeRepository) GetByRetailPoint(ctx context.Context, retailPointID uuid.UUID) (*domain.ClientInviteCode, error) {
	const q = `
		SELECT id, retail_point_id, encrypted_code, code_hash, is_active,
		       last_activated_client_id, last_activated_at, created_by_employee_id, created_at, updated_at
		FROM retail_point_invite_codes WHERE retail_point_id = $1 AND is_active = TRUE LIMIT 1`
	return r.scanOne(r.db.QueryRow(ctx, q, retailPointID))
}

func (r *InviteCodeRepository) GetByCodeHash(ctx context.Context, codeHash string) (*domain.ClientInviteCode, error) {
	const q = `
		SELECT id, retail_point_id, encrypted_code, code_hash, is_active,
		       last_activated_client_id, last_activated_at, created_by_employee_id, created_at, updated_at
		FROM retail_point_invite_codes WHERE code_hash = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, codeHash))
}

func (r *InviteCodeRepository) Exists(ctx context.Context, retailPointID uuid.UUID, codeHash string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM retail_point_invite_codes WHERE retail_point_id = $1 AND code_hash = $2)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, retailPointID, codeHash).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists invite code: %w", err)
	}
	return exists, nil
}

func (r *InviteCodeRepository) Update(ctx context.Context, c *domain.ClientInviteCode) error {
	const q = `
		UPDATE retail_point_invite_codes
		SET encrypted_code = $2, code_hash = $3, is_active = $4,
		    last_activated_client_id = $5, last_activated_at = $6, updated_at = $7
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q, c.ID, c.EncryptedCode, c.CodeHash, c.IsActive, c.LastActivatedClientID, c.LastActivatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update invite code: %w", err)
	}
	return nil
}

func (r *InviteCodeRepository) scanOne(row pgx.Row) (*domain.ClientInviteCode, error) {
	var c domain.ClientInviteCode
	err := row.Scan(
		&c.ID, &c.RetailPointID, &c.EncryptedCode, &c.CodeHash, &c.IsActive,
		&c.LastActivatedClientID, &c.LastActivatedAt, &c.CreatedByEmployeeID, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan invite code: %w", err)
	}
	return &c, nil
}
