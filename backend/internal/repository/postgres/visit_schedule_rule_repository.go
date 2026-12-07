package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VisitScheduleRuleRepository struct {
	db DB
}

func NewVisitScheduleRuleRepository(db DB) *VisitScheduleRuleRepository {
	return &VisitScheduleRuleRepository{db: db}
}

func (r *VisitScheduleRuleRepository) Add(ctx context.Context, rule *domain.VisitScheduleRule) error {
	const q = `INSERT INTO visit_schedule_rules (id, retail_point_id, weekday, is_active) VALUES ($1,$2,$3,$4)`
	_, err := r.db.Exec(ctx, q, rule.ID, rule.RetailPointID, int(rule.Weekday), rule.IsActive)
	if err != nil {
		return fmt.Errorf("insert visit schedule rule: %w", err)
	}
	return nil
}

func (r *VisitScheduleRuleRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitScheduleRule, error) {
	const q = `SELECT id, retail_point_id, weekday, is_active FROM visit_schedule_rules WHERE id = $1`
	var rule domain.VisitScheduleRule
	var wd int
	err := r.db.QueryRow(ctx, q, id).Scan(&rule.ID, &rule.RetailPointID, &wd, &rule.IsActive)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get visit schedule rule: %w", err)
	}
	rule.Weekday = domain.Weekday(wd)
	return &rule, nil
}

func (r *VisitScheduleRuleRepository) Update(ctx context.Context, rule *domain.VisitScheduleRule) error {
	const q = `UPDATE visit_schedule_rules SET weekday = $2, is_active = $3 WHERE id = $1`
	_, err := r.db.Exec(ctx, q, rule.ID, int(rule.Weekday), rule.IsActive)
	if err != nil {
		return fmt.Errorf("update visit schedule rule: %w", err)
	}
	return nil
}

func (r *VisitScheduleRuleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM visit_schedule_rules WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete visit schedule rule: %w", err)
	}
	return nil
}

func (r *VisitScheduleRuleRepository) ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.VisitScheduleRule, error) {
	const q = `SELECT id, retail_point_id, weekday, is_active FROM visit_schedule_rules WHERE retail_point_id = $1 ORDER BY weekday ASC`
	return r.scanMany(r.db.Query(ctx, q, retailPointID))
}

func (r *VisitScheduleRuleRepository) ListByRetailPoints(ctx context.Context, retailPointIDs []uuid.UUID) ([]*domain.VisitScheduleRule, error) {
	if len(retailPointIDs) == 0 {
		return nil, nil
	}
	const q = `SELECT id, retail_point_id, weekday, is_active FROM visit_schedule_rules WHERE retail_point_id = ANY($1) ORDER BY weekday ASC`
	return r.scanMany(r.db.Query(ctx, q, retailPointIDs))
}

func (r *VisitScheduleRuleRepository) GetActiveRulesByWeekday(ctx context.Context, weekday domain.Weekday) ([]*domain.VisitScheduleRule, error) {
	const q = `SELECT id, retail_point_id, weekday, is_active FROM visit_schedule_rules WHERE weekday = $1 AND is_active = TRUE`
	return r.scanMany(r.db.Query(ctx, q, int(weekday)))
}

func (r *VisitScheduleRuleRepository) GetActiveRulesForDay(ctx context.Context, day time.Time) ([]*domain.VisitScheduleRule, error) {
	wd := domain.Weekday((int(day.Weekday()) + 6) % 7)
	return r.GetActiveRulesByWeekday(ctx, wd)
}

func (r *VisitScheduleRuleRepository) ReplaceForRetailPoint(ctx context.Context, retailPointID uuid.UUID, rules []*domain.VisitScheduleRule) error {
	const delQ = `DELETE FROM visit_schedule_rules WHERE retail_point_id = $1`
	if _, err := r.db.Exec(ctx, delQ, retailPointID); err != nil {
		return fmt.Errorf("delete old visit schedule rules: %w", err)
	}
	for _, rule := range rules {
		if err := r.Add(ctx, rule); err != nil {
			return err
		}
	}
	return nil
}

func (r *VisitScheduleRuleRepository) scanMany(rows pgx.Rows, err error) ([]*domain.VisitScheduleRule, error) {
	if err != nil {
		return nil, fmt.Errorf("query visit schedule rules: %w", err)
	}
	defer rows.Close()

	var result []*domain.VisitScheduleRule
	for rows.Next() {
		var rule domain.VisitScheduleRule
		var wd int
		if err := rows.Scan(&rule.ID, &rule.RetailPointID, &wd, &rule.IsActive); err != nil {
			return nil, fmt.Errorf("scan visit schedule rule: %w", err)
		}
		rule.Weekday = domain.Weekday(wd)
		result = append(result, &rule)
	}
	return result, rows.Err()
}
