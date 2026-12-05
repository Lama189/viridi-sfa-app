package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type EmployeeRepository struct {
	db DB
}

func NewEmployeeRepository(db DB) *EmployeeRepository {
	return &EmployeeRepository{db: db}
}

func (r *EmployeeRepository) Add(ctx context.Context, e *domain.Employee) error {
	const q = `
		INSERT INTO employees (id, phone, password_hash, role, full_name, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := r.db.Exec(ctx, q, e.ID, e.Phone, e.PasswordHash, toDBEnum(e.Role), e.FullName, e.IsActive, e.CreatedAt, e.UpdatedAt)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrUserAlreadyExists
		}
		return fmt.Errorf("insert employee: %w", err)
	}
	return nil
}

func (r *EmployeeRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Employee, error) {
	const q = `SELECT id, phone, password_hash, role::text, full_name, is_active, created_at, updated_at FROM employees WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *EmployeeRepository) GetByPhone(ctx context.Context, phone string) (*domain.Employee, error) {
	const q = `SELECT id, phone, password_hash, role::text, full_name, is_active, created_at, updated_at FROM employees WHERE phone = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, phone))
}

func (r *EmployeeRepository) ExistsByPhone(ctx context.Context, phone string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM employees WHERE phone = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, phone).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists employee by phone: %w", err)
	}
	return exists, nil
}

func (r *EmployeeRepository) ListAll(ctx context.Context, role *domain.EmployeeRole, onlyActive *bool) ([]*domain.Employee, error) {
	var conds []string
	var args []any
	idx := 1

	if role != nil {
		conds = append(conds, fmt.Sprintf("role = $%d", idx))
		args = append(args, toDBEnum(*role))
		idx++
	}
	if onlyActive != nil {
		conds = append(conds, fmt.Sprintf("is_active = $%d", idx))
		args = append(args, *onlyActive)
		idx++
	}

	q := `SELECT id, phone, password_hash, role::text, full_name, is_active, created_at, updated_at FROM employees`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY created_at DESC"

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list employees: %w", err)
	}
	defer rows.Close()

	var result []*domain.Employee
	for rows.Next() {
		var e domain.Employee
		var roleStr string
		if err := rows.Scan(&e.ID, &e.Phone, &e.PasswordHash, &roleStr, &e.FullName, &e.IsActive, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan employee: %w", err)
		}
		e.Role = fromDBEnum[domain.EmployeeRole](roleStr)
		result = append(result, &e)
	}
	return result, rows.Err()
}

func (r *EmployeeRepository) Update(ctx context.Context, e *domain.Employee) error {
	const q = `
		UPDATE employees
		SET phone = $2, password_hash = $3, role = $4, full_name = $5, is_active = $6, updated_at = $7
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q, e.ID, e.Phone, e.PasswordHash, toDBEnum(e.Role), e.FullName, e.IsActive, e.UpdatedAt)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrUserAlreadyExists
		}
		return fmt.Errorf("update employee: %w", err)
	}
	return nil
}

func (r *EmployeeRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM employees WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete employee: %w", err)
	}
	return nil
}

func (r *EmployeeRepository) scanOne(row pgx.Row) (*domain.Employee, error) {
	var e domain.Employee
	var roleStr string
	err := row.Scan(&e.ID, &e.Phone, &e.PasswordHash, &roleStr, &e.FullName, &e.IsActive, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan employee: %w", err)
	}
	e.Role = fromDBEnum[domain.EmployeeRole](roleStr)
	return &e, nil
}
