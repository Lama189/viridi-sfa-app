package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type RetailPointAssignmentRepository struct {
	db DB
}

func NewRetailPointAssignmentRepository(db DB) *RetailPointAssignmentRepository {
	return &RetailPointAssignmentRepository{db: db}
}

func (r *RetailPointAssignmentRepository) Add(ctx context.Context, a *domain.RetailPointAssignment) error {
	const q = `INSERT INTO retail_point_assignments (id, retail_point_id, employee_id) VALUES ($1, $2, $3)`
	_, err := r.db.Exec(ctx, q, a.ID, a.RetailPointID, a.EmployeeID)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrRetailPointAssignmentAlreadyExists
		}
		return fmt.Errorf("insert retail point assignment: %w", err)
	}
	return nil
}

func (r *RetailPointAssignmentRepository) AddMany(ctx context.Context, assignments []*domain.RetailPointAssignment) error {
	for _, a := range assignments {
		if err := r.Add(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

func (r *RetailPointAssignmentRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointAssignment, error) {
	const q = `SELECT id, retail_point_id, employee_id FROM retail_point_assignments WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *RetailPointAssignmentRepository) GetByRetailPointID(ctx context.Context, retailPointID uuid.UUID) (*domain.RetailPointAssignment, error) {
	const q = `SELECT id, retail_point_id, employee_id FROM retail_point_assignments WHERE retail_point_id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, retailPointID))
}

func (r *RetailPointAssignmentRepository) ListByEmployeeID(ctx context.Context, employeeID uuid.UUID) ([]*domain.RetailPointAssignment, error) {
	const q = `SELECT id, retail_point_id, employee_id FROM retail_point_assignments WHERE employee_id = $1`
	rows, err := r.db.Query(ctx, q, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list assignments by employee: %w", err)
	}
	defer rows.Close()

	var result []*domain.RetailPointAssignment
	for rows.Next() {
		var a domain.RetailPointAssignment
		if err := rows.Scan(&a.ID, &a.RetailPointID, &a.EmployeeID); err != nil {
			return nil, fmt.Errorf("scan assignment: %w", err)
		}
		result = append(result, &a)
	}
	return result, rows.Err()
}

func (r *RetailPointAssignmentRepository) ExistsByRetailPointID(ctx context.Context, retailPointID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM retail_point_assignments WHERE retail_point_id = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, retailPointID).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists assignment: %w", err)
	}
	return exists, nil
}

func (r *RetailPointAssignmentRepository) Update(ctx context.Context, a *domain.RetailPointAssignment) error {
	const q = `UPDATE retail_point_assignments SET employee_id = $2, updated_at = now() WHERE id = $1`
	_, err := r.db.Exec(ctx, q, a.ID, a.EmployeeID)
	if err != nil {
		return fmt.Errorf("update assignment: %w", err)
	}
	return nil
}

func (r *RetailPointAssignmentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM retail_point_assignments WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete assignment: %w", err)
	}
	return nil
}

func (r *RetailPointAssignmentRepository) ClearEmployeeAssignments(ctx context.Context, retailPointIDs []uuid.UUID) error {
	if len(retailPointIDs) == 0 {
		return nil
	}
	const q = `DELETE FROM retail_point_assignments WHERE retail_point_id = ANY($1)`
	_, err := r.db.Exec(ctx, q, retailPointIDs)
	if err != nil {
		return fmt.Errorf("clear assignments: %w", err)
	}
	return nil
}

func (r *RetailPointAssignmentRepository) scanOne(row pgx.Row) (*domain.RetailPointAssignment, error) {
	var a domain.RetailPointAssignment
	err := row.Scan(&a.ID, &a.RetailPointID, &a.EmployeeID)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan assignment: %w", err)
	}
	return &a, nil
}
