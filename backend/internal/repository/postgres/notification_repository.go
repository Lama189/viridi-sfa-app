package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type NotificationRepository struct {
	db DB
}

func NewNotificationRepository(db DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) Add(ctx context.Context, n *domain.Notification) error {
	_, err := r.AddOnce(ctx, n)
	return err
}

func (r *NotificationRepository) AddOnce(ctx context.Context, n *domain.Notification) (bool, error) {
	payloadJSON, err := json.Marshal(n.Payload)
	if err != nil {
		return false, fmt.Errorf("marshal notification payload: %w", err)
	}
	const q = `
		INSERT INTO notifications (id, employee_id, title, body, notification_type, payload, is_read, created_at, read_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO NOTHING`
	tag, err := r.db.Exec(ctx, q, n.ID, n.EmployeeID, n.Title, n.Body, n.NotificationType, payloadJSON, n.IsRead, n.CreatedAt, n.ReadAt)
	if err != nil {
		return false, fmt.Errorf("insert notification: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *NotificationRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error) {
	const q = `
		SELECT id, employee_id, title, body, notification_type, payload, is_read, created_at, read_at
		FROM notifications WHERE id = $1`
	var n domain.Notification
	var payloadBytes []byte
	err := r.db.QueryRow(ctx, q, id).Scan(&n.ID, &n.EmployeeID, &n.Title, &n.Body, &n.NotificationType, &payloadBytes, &n.IsRead, &n.CreatedAt, &n.ReadAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get notification: %w", err)
	}
	if len(payloadBytes) > 0 {
		_ = json.Unmarshal(payloadBytes, &n.Payload)
	}
	return &n, nil
}

func (r *NotificationRepository) ListByEmployee(ctx context.Context, employeeID uuid.UUID, onlyUnread bool, limit, offset int) ([]*domain.Notification, error) {
	q := `SELECT id, employee_id, title, body, notification_type, payload, is_read, created_at, read_at FROM notifications WHERE employee_id = $1`
	if onlyUnread {
		q += ` AND is_read = FALSE`
	}
	q += ` ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	return r.scanMany(r.db.Query(ctx, q, employeeID, limit, offset))
}

func (r *NotificationRepository) CountUnreadByEmployee(ctx context.Context, employeeID uuid.UUID) (int, error) {
	const q = `SELECT COUNT(*) FROM notifications WHERE employee_id = $1 AND is_read = FALSE`
	var cnt int
	if err := r.db.QueryRow(ctx, q, employeeID).Scan(&cnt); err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return cnt, nil
}

func (r *NotificationRepository) Update(ctx context.Context, n *domain.Notification) error {
	const q = `UPDATE notifications SET is_read = $2, read_at = $3 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, n.ID, n.IsRead, n.ReadAt)
	if err != nil {
		return fmt.Errorf("update notification: %w", err)
	}
	return nil
}

func (r *NotificationRepository) MarkAllAsRead(ctx context.Context, employeeID uuid.UUID) error {
	const q = `UPDATE notifications SET is_read = TRUE, read_at = now() WHERE employee_id = $1 AND is_read = FALSE`
	_, err := r.db.Exec(ctx, q, employeeID)
	if err != nil {
		return fmt.Errorf("mark all notifications read: %w", err)
	}
	return nil
}

func (r *NotificationRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM notifications WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete notification: %w", err)
	}
	return nil
}

func (r *NotificationRepository) scanMany(rows pgx.Rows, err error) ([]*domain.Notification, error) {
	if err != nil {
		return nil, fmt.Errorf("query notifications: %w", err)
	}
	defer rows.Close()

	var result []*domain.Notification
	for rows.Next() {
		var n domain.Notification
		var payloadBytes []byte
		if err := rows.Scan(&n.ID, &n.EmployeeID, &n.Title, &n.Body, &n.NotificationType, &payloadBytes, &n.IsRead, &n.CreatedAt, &n.ReadAt); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		if len(payloadBytes) > 0 {
			_ = json.Unmarshal(payloadBytes, &n.Payload)
		}
		result = append(result, &n)
	}
	return result, rows.Err()
}
