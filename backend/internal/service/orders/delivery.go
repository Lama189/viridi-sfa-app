package orders

import (
	"context"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

func (s *Service) assignToNextVisit(ctx context.Context, u uow.UnitOfWork, o *domain.Order) error {
	assignment, err := u.RetailPointAssignments().GetByRetailPointID(ctx, o.RetailPointID)
	if err != nil {
		return err
	}
	if assignment == nil || assignment.EmployeeID == nil {
		s.logger.Warn("no agent assigned to retail point, delivery is not planned",
			slog.String("order_id", o.ID.String()),
			slog.String("retail_point_id", o.RetailPointID.String()),
		)
		return nil
	}

	fromDate := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, s.minDeliveryDaysOffset)
	plan, err := u.VisitPlans().FindNextPlanForRetailPoint(ctx, *assignment.EmployeeID, o.RetailPointID, fromDate)
	if err != nil {
		return err
	}
	if plan == nil {
		s.logger.Warn("no upcoming visit plan for retail point, delivery is not planned",
			slog.String("order_id", o.ID.String()),
			slog.String("retail_point_id", o.RetailPointID.String()),
		)
		return nil
	}

	if err := o.PlanDelivery(plan.ID); err != nil {
		return err
	}
	planDate := plan.PlanDate
	o.PlannedDeliveryDate = &planDate

	return u.Outbox().Add(ctx, domain.NewOutboxMessage(
		string(domain.OrderEventPlanned),
		domain.AggregateOrder,
		o.ID,
		map[string]any{
			"event_type":       string(domain.OrderEventPlanned),
			"order_id":         o.ID.String(),
			"warehouse_id":     o.WarehouseID.String(),
			"retail_point_id":  o.RetailPointID.String(),
			"created_by_id":    o.CreatedByID.String(),
			"planned_visit_id": plan.ID.String(),
			"plan_date":        plan.PlanDate.Format("2006-01-02"),
		},
		time.Now().UTC(),
	))
}

func resolveDeliveryVisit(ctx context.Context, u uow.UnitOfWork, o *domain.Order, employeeID uuid.UUID, visitID *uuid.UUID) (*uuid.UUID, error) {
	if visitID != nil {
		return visitID, nil
	}
	active, err := u.Visits().ListByEmployee(ctx, employeeID, true, 1)
	if err != nil {
		return nil, err
	}
	if len(active) > 0 && active[0].RetailPointID == o.RetailPointID {
		return &active[0].ID, nil
	}
	return nil, nil
}

func detachMismatchedPlan(ctx context.Context, u uow.UnitOfWork, o *domain.Order, visitID *uuid.UUID) error {
	if o.PlannedVisitID == nil {
		return nil
	}
	plan, err := u.VisitPlans().GetByID(ctx, *o.PlannedVisitID)
	if err != nil {
		return err
	}
	if plan == nil {
		return nil
	}
	if visitID != nil {
		visit, err := u.Visits().GetByID(ctx, *visitID)
		if err != nil {
			return err
		}
		if visit == nil {
			return nil
		}
		sameDay := visit.StartedAt == nil ||
			visit.StartedAt.UTC().Format("2006-01-02") == plan.PlanDate.Format("2006-01-02")
		if visit.EmployeeID == plan.EmployeeID && sameDay {
			return nil
		}
	}
	o.PlannedVisitID = nil
	o.PlannedDeliveryDate = nil
	return nil
}
