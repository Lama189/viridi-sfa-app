package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VisitDebtRepository struct {
	db DB
}

func NewVisitDebtRepository(db DB) *VisitDebtRepository {
	return &VisitDebtRepository{db: db}
}

func (r *VisitDebtRepository) Add(ctx context.Context, d *domain.VisitDebt) error {
	const q = `INSERT INTO visit_debts (id, visit_id, amount, comment, created_at) VALUES ($1,$2,$3,$4,$5)`
	_, err := r.db.Exec(ctx, q, d.ID, d.VisitID, d.Amount, d.Comment, d.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert visit debt: %w", err)
	}
	return nil
}

func (r *VisitDebtRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitDebt, error) {
	const q = `SELECT id, visit_id, amount, comment, created_at FROM visit_debts WHERE id = $1`
	var d domain.VisitDebt
	err := r.db.QueryRow(ctx, q, id).Scan(&d.ID, &d.VisitID, &d.Amount, &d.Comment, &d.CreatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get visit debt: %w", err)
	}
	return &d, nil
}

func (r *VisitDebtRepository) ListByVisit(ctx context.Context, visitID uuid.UUID) ([]*domain.VisitDebt, error) {
	const q = `SELECT id, visit_id, amount, comment, created_at FROM visit_debts WHERE visit_id = $1 ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, visitID))
}

func (r *VisitDebtRepository) ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.VisitDebt, error) {
	const q = `
		SELECT vd.id, vd.visit_id, vd.amount, vd.comment, vd.created_at
		FROM visit_debts vd
		JOIN visits v ON v.id = vd.visit_id
		WHERE v.retail_point_id = $1
		ORDER BY vd.created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, retailPointID))
}

func (r *VisitDebtRepository) Update(ctx context.Context, d *domain.VisitDebt) error {
	const q = `UPDATE visit_debts SET amount = $2, comment = $3 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, d.ID, d.Amount, d.Comment)
	if err != nil {
		return fmt.Errorf("update visit debt: %w", err)
	}
	return nil
}

func (r *VisitDebtRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM visit_debts WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete visit debt: %w", err)
	}
	return nil
}

func (r *VisitDebtRepository) CountByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, targetDate time.Time) (int, error) {
	const q = `
		SELECT COUNT(vd.id)
		FROM visit_debts vd
		JOIN visits v ON v.id = vd.visit_id
		WHERE v.employee_id = $1 AND (vd.created_at AT TIME ZONE 'Asia/Tashkent')::date = $2::date`
	var cnt int
	if err := r.db.QueryRow(ctx, q, employeeID, targetDate).Scan(&cnt); err != nil {
		return 0, fmt.Errorf("count visit debts: %w", err)
	}
	return cnt, nil
}

func (r *VisitDebtRepository) scanMany(rows pgx.Rows, err error) ([]*domain.VisitDebt, error) {
	if err != nil {
		return nil, fmt.Errorf("query visit debts: %w", err)
	}
	defer rows.Close()

	var result []*domain.VisitDebt
	for rows.Next() {
		var d domain.VisitDebt
		if err := rows.Scan(&d.ID, &d.VisitID, &d.Amount, &d.Comment, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan visit debt: %w", err)
		}
		result = append(result, &d)
	}
	return result, rows.Err()
}
