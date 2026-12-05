package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type EmployeeDeviceRepository struct {
	db DB
}

func NewEmployeeDeviceRepository(db DB) *EmployeeDeviceRepository {
	return &EmployeeDeviceRepository{db: db}
}

func (r *EmployeeDeviceRepository) AddOrUpdate(ctx context.Context, d *domain.EmployeeDevice) error {
	const q = `
		INSERT INTO employee_devices (id, employee_id, fcm_token, device_type, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (fcm_token) DO UPDATE
		SET employee_id = EXCLUDED.employee_id,
		    device_type = EXCLUDED.device_type,
		    updated_at = EXCLUDED.updated_at`
	_, err := r.db.Exec(ctx, q, d.ID, d.EmployeeID, d.FCMToken, d.DeviceType, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert employee device: %w", err)
	}
	return nil
}

func (r *EmployeeDeviceRepository) ListByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*domain.EmployeeDevice, error) {
	const q = `SELECT id, employee_id, fcm_token, device_type, created_at, updated_at FROM employee_devices WHERE employee_id = $1`
	rows, err := r.db.Query(ctx, q, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list employee devices: %w", err)
	}
	defer rows.Close()

	var result []*domain.EmployeeDevice
	for rows.Next() {
		var d domain.EmployeeDevice
		if err := rows.Scan(&d.ID, &d.EmployeeID, &d.FCMToken, &d.DeviceType, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan employee device: %w", err)
		}
		result = append(result, &d)
	}
	return result, rows.Err()
}

func (r *EmployeeDeviceRepository) DeleteByToken(ctx context.Context, fcmToken string) error {
	const q = `DELETE FROM employee_devices WHERE fcm_token = $1`
	_, err := r.db.Exec(ctx, q, fcmToken)
	if err != nil {
		return fmt.Errorf("delete device by token: %w", err)
	}
	return nil
}

func (r *EmployeeDeviceRepository) DeleteByTokens(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}
	const q = `DELETE FROM employee_devices WHERE fcm_token = ANY($1)`
	_, err := r.db.Exec(ctx, q, tokens)
	if err != nil {
		return fmt.Errorf("delete devices by tokens: %w", err)
	}
	return nil
}

func (r *EmployeeDeviceRepository) DeleteByEmployee(ctx context.Context, employeeID uuid.UUID) error {
	const q = `DELETE FROM employee_devices WHERE employee_id = $1`
	_, err := r.db.Exec(ctx, q, employeeID)
	if err != nil {
		return fmt.Errorf("delete devices by employee: %w", err)
	}
	return nil
}
