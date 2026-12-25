package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VisitRepository struct {
	db DB
}

func NewVisitRepository(db DB) *VisitRepository {
	return &VisitRepository{db: db}
}

func (r *VisitRepository) Add(ctx context.Context, v *domain.Visit) error {
	const q = `INSERT INTO visits (id, employee_id, retail_point_id, status, started_at, finished_at) VALUES ($1,$2,$3,$4,$5,$6)`
	_, err := r.db.Exec(ctx, q, v.ID, v.EmployeeID, v.RetailPointID, toDBEnum(v.Status), v.StartedAt, v.FinishedAt)
	if err != nil {
		return fmt.Errorf("insert visit: %w", err)
	}
	return nil
}

func (r *VisitRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Visit, error) {
	const q = `SELECT id, employee_id, retail_point_id, status::text, started_at, finished_at FROM visits WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *VisitRepository) GetDetailsByID(ctx context.Context, id uuid.UUID) (*domain.VisitDetails, error) {
	v, err := r.GetByID(ctx, id)
	if err != nil || v == nil {
		return nil, err
	}
	rp, err := NewRetailPointRepository(r.db).GetByID(ctx, v.RetailPointID)
	if err != nil {
		return nil, err
	}
	debts, err := NewVisitDebtRepository(r.db).ListByVisit(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	media, err := NewVisitMediaRepository(r.db).ListByVisit(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	return &domain.VisitDetails{
		Visit:       v,
		RetailPoint: rp,
		Debts:       debts,
		Media:       media,
	}, nil
}

func (r *VisitRepository) ListByEmployee(ctx context.Context, employeeID uuid.UUID, active bool, limit int) ([]*domain.Visit, error) {
	q := `SELECT id, employee_id, retail_point_id, status::text, started_at, finished_at FROM visits WHERE employee_id = $1`
	if active {
		q += ` AND status = 'IN_PROGRESS' AND started_at IS NOT NULL AND finished_at IS NULL`
	}
	q += ` ORDER BY started_at DESC NULLS LAST LIMIT $2`
	return r.scanMany(r.db.Query(ctx, q, employeeID, limit))
}

func (r *VisitRepository) ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.Visit, error) {
	const q = `SELECT id, employee_id, retail_point_id, status::text, started_at, finished_at FROM visits WHERE retail_point_id = $1 ORDER BY started_at DESC NULLS LAST`
	return r.scanMany(r.db.Query(ctx, q, retailPointID))
}

func (r *VisitRepository) List(ctx context.Context, employeeID, retailPointID *uuid.UUID, status *domain.VisitStatus) ([]*domain.Visit, error) {
	var conds []string
	var args []any
	idx := 1

	if employeeID != nil {
		conds = append(conds, fmt.Sprintf("employee_id = $%d", idx))
		args = append(args, *employeeID)
		idx++
	}
	if retailPointID != nil {
		conds = append(conds, fmt.Sprintf("retail_point_id = $%d", idx))
		args = append(args, *retailPointID)
		idx++
	}
	if status != nil {
		conds = append(conds, fmt.Sprintf("status = $%d", idx))
		args = append(args, toDBEnum(*status))
		idx++
	}

	q := `SELECT id, employee_id, retail_point_id, status::text, started_at, finished_at FROM visits`
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY started_at DESC NULLS LAST"
	return r.scanMany(r.db.Query(ctx, q, args...))
}

func (r *VisitRepository) Update(ctx context.Context, v *domain.Visit) error {
	const q = `UPDATE visits SET employee_id = $2, retail_point_id = $3, status = $4, started_at = $5, finished_at = $6 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, v.ID, v.EmployeeID, v.RetailPointID, toDBEnum(v.Status), v.StartedAt, v.FinishedAt)
	if err != nil {
		return fmt.Errorf("update visit: %w", err)
	}
	return nil
}

func (r *VisitRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM visits WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete visit: %w", err)
	}
	return nil
}

func (r *VisitRepository) CountCompletedByPlan(ctx context.Context, planID, employeeID uuid.UUID) (int, error) {
	const q = `
		SELECT COUNT(DISTINCT vpi.retail_point_id)
		FROM visit_plan_items vpi
		JOIN visit_plans vp ON vp.id = vpi.visit_plan_id
		JOIN visits v ON v.retail_point_id = vpi.retail_point_id AND v.employee_id = vp.employee_id
		WHERE vp.id = $1 AND vp.employee_id = $2
		  AND v.status = 'COMPLETED'
		  AND (v.finished_at AT TIME ZONE 'Asia/Tashkent')::date = vp.plan_date`
	var cnt int
	if err := r.db.QueryRow(ctx, q, planID, employeeID).Scan(&cnt); err != nil {
		return 0, fmt.Errorf("count completed by plan: %w", err)
	}
	return cnt, nil
}

func (r *VisitRepository) scanOne(row pgx.Row) (*domain.Visit, error) {
	var v domain.Visit
	var statusStr string
	err := row.Scan(&v.ID, &v.EmployeeID, &v.RetailPointID, &statusStr, &v.StartedAt, &v.FinishedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan visit: %w", err)
	}
	v.Status = fromDBEnum[domain.VisitStatus](statusStr)
	return &v, nil
}

func (r *VisitRepository) scanMany(rows pgx.Rows, err error) ([]*domain.Visit, error) {
	if err != nil {
		return nil, fmt.Errorf("query visits: %w", err)
	}
	defer rows.Close()

	var result []*domain.Visit
	for rows.Next() {
		var v domain.Visit
		var statusStr string
		if err := rows.Scan(&v.ID, &v.EmployeeID, &v.RetailPointID, &statusStr, &v.StartedAt, &v.FinishedAt); err != nil {
			return nil, fmt.Errorf("scan visit: %w", err)
		}
		v.Status = fromDBEnum[domain.VisitStatus](statusStr)
		result = append(result, &v)
	}
	return result, rows.Err()
}
