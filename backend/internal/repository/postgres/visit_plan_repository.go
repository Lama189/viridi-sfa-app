package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VisitPlanRepository struct {
	db DB
}

func NewVisitPlanRepository(db DB) *VisitPlanRepository {
	return &VisitPlanRepository{db: db}
}

func (r *VisitPlanRepository) Add(ctx context.Context, p *domain.VisitPlan) error {
	const q = `INSERT INTO visit_plans (id, employee_id, plan_date, status) VALUES ($1,$2,$3,$4)`
	_, err := r.db.Exec(ctx, q, p.ID, p.EmployeeID, p.PlanDate, toDBEnum(p.Status))
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrVisitPlanAlreadyExists
		}
		return fmt.Errorf("insert visit plan: %w", err)
	}
	return nil
}

func (r *VisitPlanRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitPlan, error) {
	const q = `SELECT id, employee_id, plan_date, status::text FROM visit_plans WHERE id = $1`
	return r.scanOneWithItems(ctx, r.db.QueryRow(ctx, q, id))
}

func (r *VisitPlanRepository) GetByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time) (*domain.VisitPlan, error) {
	const q = `SELECT id, employee_id, plan_date, status::text FROM visit_plans WHERE employee_id = $1 AND plan_date = $2::date`
	return r.scanOneWithItems(ctx, r.db.QueryRow(ctx, q, employeeID, planDate))
}

func (r *VisitPlanRepository) ListByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*domain.VisitPlan, error) {
	const q = `SELECT id, employee_id, plan_date, status::text FROM visit_plans WHERE employee_id = $1 ORDER BY plan_date DESC`
	rows, err := r.db.Query(ctx, q, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list visit plans: %w", err)
	}
	defer rows.Close()

	var result []*domain.VisitPlan
	for rows.Next() {
		var p domain.VisitPlan
		var statusStr string
		if err := rows.Scan(&p.ID, &p.EmployeeID, &p.PlanDate, &statusStr); err != nil {
			return nil, fmt.Errorf("scan visit plan: %w", err)
		}
		p.Status = fromDBEnum[domain.VisitPlanStatus](statusStr)
		result = append(result, &p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	itemRepo := NewVisitPlanItemRepository(r.db)
	for _, p := range result {
		items, err := itemRepo.ListByPlan(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		p.Items = items
	}
	return result, nil
}

func (r *VisitPlanRepository) FindNextPlanForRetailPoint(ctx context.Context, employeeID, retailPointID uuid.UUID, fromDate time.Time) (*domain.VisitPlan, error) {
	const q = `
		SELECT vp.id, vp.employee_id, vp.plan_date, vp.status::text
		FROM visit_plans vp
		JOIN visit_plan_items vpi ON vpi.visit_plan_id = vp.id
		WHERE vp.employee_id = $1
		  AND vpi.retail_point_id = $2
		  AND vp.plan_date >= $3::date
		  AND vp.status = 'PLANNED'
		  AND vpi.status = 'PENDING'
		ORDER BY vp.plan_date ASC
		LIMIT 1`
	return r.scanOneWithItems(ctx, r.db.QueryRow(ctx, q, employeeID, retailPointID, fromDate))
}

func (r *VisitPlanRepository) DeleteAll(ctx context.Context, fromDate *time.Time) error {
	if fromDate != nil {
		const q = `DELETE FROM visit_plans WHERE plan_date >= $1::date`
		_, err := r.db.Exec(ctx, q, *fromDate)
		if err != nil {
			return fmt.Errorf("delete visit plans from date: %w", err)
		}
		return nil
	}
	const q = `DELETE FROM visit_plans`
	_, err := r.db.Exec(ctx, q)
	if err != nil {
		return fmt.Errorf("delete all visit plans: %w", err)
	}
	return nil
}

func (r *VisitPlanRepository) scanOneWithItems(ctx context.Context, row pgx.Row) (*domain.VisitPlan, error) {
	var p domain.VisitPlan
	var statusStr string
	err := row.Scan(&p.ID, &p.EmployeeID, &p.PlanDate, &statusStr)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan visit plan: %w", err)
	}
	p.Status = fromDBEnum[domain.VisitPlanStatus](statusStr)

	items, err := NewVisitPlanItemRepository(r.db).ListByPlan(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	p.Items = items
	return &p, nil
}
