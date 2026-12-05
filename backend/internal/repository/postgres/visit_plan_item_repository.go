package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type VisitPlanItemRepository struct {
	db DB
}

func NewVisitPlanItemRepository(db DB) *VisitPlanItemRepository {
	return &VisitPlanItemRepository{db: db}
}

func (r *VisitPlanItemRepository) AddMany(ctx context.Context, items []*domain.VisitPlanItem) error {
	const q = `INSERT INTO visit_plan_items (id, visit_plan_id, retail_point_id, "order", status) VALUES ($1,$2,$3,$4,$5)`
	for _, it := range items {
		if _, err := r.db.Exec(ctx, q, it.ID, it.VisitPlanID, it.RetailPointID, it.Order, toDBEnum(it.Status)); err != nil {
			return fmt.Errorf("insert visit plan item: %w", err)
		}
	}
	return nil
}

func (r *VisitPlanItemRepository) ListByPlan(ctx context.Context, visitPlanID uuid.UUID) ([]*domain.VisitPlanItem, error) {
	const q = `SELECT id, visit_plan_id, retail_point_id, "order", status::text FROM visit_plan_items WHERE visit_plan_id = $1 ORDER BY "order" ASC`
	rows, err := r.db.Query(ctx, q, visitPlanID)
	if err != nil {
		return nil, fmt.Errorf("list visit plan items: %w", err)
	}
	defer rows.Close()

	var result []*domain.VisitPlanItem
	for rows.Next() {
		var it domain.VisitPlanItem
		var statusStr string
		if err := rows.Scan(&it.ID, &it.VisitPlanID, &it.RetailPointID, &it.Order, &statusStr); err != nil {
			return nil, fmt.Errorf("scan visit plan item: %w", err)
		}
		it.Status = fromDBEnum[domain.VisitPlanItemStatus](statusStr)
		result = append(result, &it)
	}
	return result, rows.Err()
}

func (r *VisitPlanItemRepository) DeleteByPlan(ctx context.Context, visitPlanID uuid.UUID) error {
	const q = `DELETE FROM visit_plan_items WHERE visit_plan_id = $1`
	_, err := r.db.Exec(ctx, q, visitPlanID)
	if err != nil {
		return fmt.Errorf("delete visit plan items: %w", err)
	}
	return nil
}

func (r *VisitPlanItemRepository) CountByPlanID(ctx context.Context, planID uuid.UUID) (int, error) {
	const q = `SELECT COUNT(*) FROM visit_plan_items WHERE visit_plan_id = $1`
	var cnt int
	if err := r.db.QueryRow(ctx, q, planID).Scan(&cnt); err != nil {
		return 0, fmt.Errorf("count visit plan items: %w", err)
	}
	return cnt, nil
}
