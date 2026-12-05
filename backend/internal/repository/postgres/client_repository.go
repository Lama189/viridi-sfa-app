package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ClientRepository struct {
	db DB
}

func NewClientRepository(db DB) *ClientRepository {
	return &ClientRepository{db: db}
}

func (r *ClientRepository) Add(ctx context.Context, c *domain.Client) error {
	const q = `
		INSERT INTO clients (id, phone, password_hash, full_name, telegram_chat_id, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := r.db.Exec(ctx, q, c.ID, c.Phone, c.PasswordHash, c.FullName, c.TelegramChatID, c.IsActive, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrUserAlreadyExists
		}
		return fmt.Errorf("insert client: %w", err)
	}
	return nil
}

func (r *ClientRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Client, error) {
	const q = `SELECT id, phone, password_hash, full_name, telegram_chat_id, is_active, created_at, updated_at FROM clients WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *ClientRepository) GetByPhone(ctx context.Context, phone string) (*domain.Client, error) {
	const q = `SELECT id, phone, password_hash, full_name, telegram_chat_id, is_active, created_at, updated_at FROM clients WHERE phone = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, phone))
}

func (r *ClientRepository) GetByTelegramChatID(ctx context.Context, telegramChatID int64) (*domain.Client, error) {
	const q = `SELECT id, phone, password_hash, full_name, telegram_chat_id, is_active, created_at, updated_at FROM clients WHERE telegram_chat_id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, telegramChatID))
}

func (r *ClientRepository) ExistsByPhone(ctx context.Context, phone string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM clients WHERE phone = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, phone).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists client by phone: %w", err)
	}
	return exists, nil
}

func (r *ClientRepository) ListAll(ctx context.Context, onlyActive bool) ([]*domain.Client, error) {
	q := `SELECT id, phone, password_hash, full_name, telegram_chat_id, is_active, created_at, updated_at FROM clients`
	if onlyActive {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	defer rows.Close()

	var result []*domain.Client
	for rows.Next() {
		var c domain.Client
		if err := rows.Scan(&c.ID, &c.Phone, &c.PasswordHash, &c.FullName, &c.TelegramChatID, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan client: %w", err)
		}
		result = append(result, &c)
	}
	return result, rows.Err()
}

func (r *ClientRepository) Update(ctx context.Context, c *domain.Client) error {
	const q = `
		UPDATE clients
		SET phone = $2, password_hash = $3, full_name = $4, telegram_chat_id = $5, is_active = $6, updated_at = $7
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q, c.ID, c.Phone, c.PasswordHash, c.FullName, c.TelegramChatID, c.IsActive, c.UpdatedAt)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrUserAlreadyExists
		}
		return fmt.Errorf("update client: %w", err)
	}
	return nil
}

func (r *ClientRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM clients WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete client: %w", err)
	}
	return nil
}

func (r *ClientRepository) scanOne(row pgx.Row) (*domain.Client, error) {
	var c domain.Client
	err := row.Scan(&c.ID, &c.Phone, &c.PasswordHash, &c.FullName, &c.TelegramChatID, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan client: %w", err)
	}
	return &c, nil
}
