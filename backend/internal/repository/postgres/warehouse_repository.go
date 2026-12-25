package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type WarehouseRepository struct {
	db DB
}

func NewWarehouseRepository(db DB) *WarehouseRepository {
	return &WarehouseRepository{db: db}
}

func (r *WarehouseRepository) Add(ctx context.Context, w *domain.Warehouse) error {
	const q = `INSERT INTO warehouses (id, name, address, is_active) VALUES ($1, $2, $3, $4)`
	_, err := r.db.Exec(ctx, q, w.ID, w.Name, w.Address, w.IsActive)
	if err != nil {
		return fmt.Errorf("insert warehouse: %w", err)
	}
	return nil
}

func (r *WarehouseRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	const q = `SELECT id, name, address, is_active FROM warehouses WHERE id = $1`
	var w domain.Warehouse
	err := r.db.QueryRow(ctx, q, id).Scan(&w.ID, &w.Name, &w.Address, &w.IsActive)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get warehouse: %w", err)
	}
	return &w, nil
}

func (r *WarehouseRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM warehouses WHERE name = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, name).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists warehouse by name: %w", err)
	}
	return exists, nil
}

func (r *WarehouseRepository) List(ctx context.Context, isActive *bool) ([]*domain.Warehouse, error) {
	q := `SELECT id, name, address, is_active FROM warehouses`
	var args []any
	if isActive != nil {
		q += ` WHERE is_active = $1`
		args = append(args, *isActive)
	}
	q += ` ORDER BY name ASC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list warehouses: %w", err)
	}
	defer rows.Close()

	var result []*domain.Warehouse
	for rows.Next() {
		var w domain.Warehouse
		if err := rows.Scan(&w.ID, &w.Name, &w.Address, &w.IsActive); err != nil {
			return nil, fmt.Errorf("scan warehouse: %w", err)
		}
		result = append(result, &w)
	}
	return result, rows.Err()
}

func (r *WarehouseRepository) Update(ctx context.Context, w *domain.Warehouse) error {
	const q = `UPDATE warehouses SET name = $2, address = $3, is_active = $4 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, w.ID, w.Name, w.Address, w.IsActive)
	if err != nil {
		return fmt.Errorf("update warehouse: %w", err)
	}
	return nil
}

func (r *WarehouseRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM warehouses WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete warehouse: %w", err)
	}
	return nil
}
