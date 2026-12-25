package visits

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	uowManager          uow.Manager
	clustering          ClusteringClient
	retailService       *retail.Service
	minDeliveryDaysOffs int
	logger              *slog.Logger
}

func NewService(
	uowManager uow.Manager,
	clustering ClusteringClient,
	retailService *retail.Service,
	minDeliveryDaysOffset int,
	logger *slog.Logger,
) *Service {
	if minDeliveryDaysOffset <= 0 {
		minDeliveryDaysOffset = 1
	}
	return &Service{
		uowManager:          uowManager,
		clustering:          clustering,
		retailService:       retailService,
		minDeliveryDaysOffs: minDeliveryDaysOffset,
		logger:              logger,
	}
}

// --- Visits ---

func (s *Service) StartVisit(ctx context.Context, employeeID, retailPointID uuid.UUID) (*VisitOutputDTO, error) {
	var res *domain.Visit
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := u.RetailPoints().GetByID(ctx, retailPointID)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		if !rp.IsActive {
			return domain.ErrRetailPointInactive
		}

		active, err := u.Visits().ListByEmployee(ctx, employeeID, true, 1)
		if err != nil {
			return err
		}
		if len(active) > 0 {
			return domain.ErrEmployeeHasActiveVisit
		}

		v := domain.NewVisit(employeeID, retailPointID)
		if err := v.Start(); err != nil {
			return err
		}
		if err := u.Visits().Add(ctx, v); err != nil {
			return err
		}
		res = v
		return nil
	})
	return toOutputVisitDTO(res), err
}

func (s *Service) FinishVisit(ctx context.Context, visitID uuid.UUID) (*VisitOutputDTO, error) {
	var res *domain.Visit
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		v, err := u.Visits().GetByID(ctx, visitID)
		if err != nil {
			return err
		}
		if v == nil {
			return domain.ErrVisitNotFound
		}
		if err := v.Finish(); err != nil {
			return err
		}
		if err := u.Visits().Update(ctx, v); err != nil {
			return err
		}
		res = v
		return nil
	})
	return toOutputVisitDTO(res), err
}

func (s *Service) CancelVisit(ctx context.Context, visitID uuid.UUID) (*VisitOutputDTO, error) {
	var res *domain.Visit
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		v, err := u.Visits().GetByID(ctx, visitID)
		if err != nil {
			return err
		}
		if v == nil {
			return domain.ErrVisitNotFound
		}
		if err := v.Cancel(); err != nil {
			return err
		}
		if err := u.Visits().Update(ctx, v); err != nil {
			return err
		}
		res = v
		return nil
	})
	return toOutputVisitDTO(res), err
}

func (s *Service) GetVisit(ctx context.Context, visitID uuid.UUID) (*VisitOutputDTO, error) {
	var res *domain.Visit
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		v, err := u.Visits().GetByID(ctx, visitID)
		if err != nil {
			return err
		}
		if v == nil {
			return domain.ErrVisitNotFound
		}
		res = v
		return nil
	})
	return toOutputVisitDTO(res), err
}

func (s *Service) GetVisitDetails(ctx context.Context, visitID uuid.UUID) (*VisitDetailsOutputDTO, error) {
	var res *domain.VisitDetails
	var orders visitOrders
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		d, err := u.Visits().GetDetailsByID(ctx, visitID)
		if err != nil {
			return err
		}
		if d == nil {
			return domain.ErrVisitNotFound
		}
		orders, err = loadVisitOrders(ctx, u, d.Visit)
		if err != nil {
			return err
		}
		res = d
		return nil
	})
	return toOutputVisitDetailsDTO(res, orders), err
}

type visitOrders struct {
	created     []*domain.Order
	delivery    []*domain.Order
	activePoint []*domain.Order
}

func loadVisitOrders(ctx context.Context, u uow.UnitOfWork, visit *domain.Visit) (visitOrders, error) {
	var res visitOrders

	created, err := u.Orders().ListBySourceVisit(ctx, visit.ID, nil)
	if err != nil {
		return res, err
	}
	res.created = created

	seenDelivery := make(map[uuid.UUID]struct{})
	addDelivery := func(o *domain.Order) {
		if _, ok := seenDelivery[o.ID]; ok {
			return
		}
		seenDelivery[o.ID] = struct{}{}
		res.delivery = append(res.delivery, o)
	}

	if visit.StartedAt != nil {
		planDate := visit.StartedAt.UTC().Truncate(24 * time.Hour)
		plan, err := u.VisitPlans().GetByEmployeeAndDate(ctx, visit.EmployeeID, planDate)
		if err != nil {
			return res, err
		}
		if plan != nil {
			planned, err := u.Orders().ListByPlannedVisit(ctx, plan.ID, nil)
			if err != nil {
				return res, err
			}
			for _, o := range planned {
				deliveredInVisit := o.ActualVisitID != nil && *o.ActualVisitID == visit.ID
				if o.RetailPointID == visit.RetailPointID && (o.Status != domain.OrderStatusDelivered || deliveredInVisit) {
					addDelivery(o)
				}
			}
		}
	}

	delivered, err := u.Orders().ListByActualVisit(ctx, visit.ID, nil)
	if err != nil {
		return res, err
	}
	for _, o := range delivered {
		addDelivery(o)
	}

	active, err := u.Orders().ListByRetailPoint(ctx, visit.RetailPointID, []domain.OrderStatus{
		domain.OrderStatusPending,
		domain.OrderStatusConfirmed,
		domain.OrderStatusAssemblyStarted,
		domain.OrderStatusAssembled,
		domain.OrderStatusLoaded,
		domain.OrderStatusShipped,
	})
	if err != nil {
		return res, err
	}
	excluded := make(map[uuid.UUID]struct{}, len(created)+len(seenDelivery))
	for _, o := range created {
		excluded[o.ID] = struct{}{}
	}
	for id := range seenDelivery {
		excluded[id] = struct{}{}
	}
	for _, o := range active {
		if _, ok := excluded[o.ID]; !ok {
			res.activePoint = append(res.activePoint, o)
		}
	}
	return res, nil
}

func (s *Service) ListVisits(ctx context.Context, employeeID, retailPointID *uuid.UUID, status *domain.VisitStatus) ([]*VisitOutputDTO, error) {
	var res []*domain.Visit
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Visits().List(ctx, employeeID, retailPointID, status)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputVisitDTOs(res), nil
}

// --- Visit Debts & Media ---

func (s *Service) AddVisitDebt(ctx context.Context, visitID uuid.UUID, amount decimal.Decimal, comment *string) (*VisitDebtOutputDTO, error) {
	var res *domain.VisitDebt
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		v, err := u.Visits().GetByID(ctx, visitID)
		if err != nil {
			return err
		}
		if v == nil {
			return domain.ErrVisitNotFound
		}
		if !v.CanAddDebt() {
			return domain.ErrVisitNotActive
		}
		d, err := domain.NewVisitDebt(visitID, amount, comment)
		if err != nil {
			return err
		}
		if err := u.VisitDebts().Add(ctx, d); err != nil {
			return err
		}
		res = d
		return nil
	})
	return toOutputVisitDebtDTO(res), err
}

func (s *Service) UpdateVisitDebt(ctx context.Context, debtID uuid.UUID, amount *decimal.Decimal, comment *string) (*VisitDebtOutputDTO, error) {
	var res *domain.VisitDebt
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		d, err := u.VisitDebts().GetByID(ctx, debtID)
		if err != nil {
			return err
		}
		if d == nil {
			return domain.ErrVisitDebtNotFound
		}
		if amount != nil {
			if err := d.ChangeAmount(*amount); err != nil {
				return err
			}
		}
		if comment != nil {
			d.ChangeComment(comment)
		}
		if err := u.VisitDebts().Update(ctx, d); err != nil {
			return err
		}
		res = d
		return nil
	})
	return toOutputVisitDebtDTO(res), err
}

func (s *Service) DeleteVisitDebt(ctx context.Context, debtID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		d, err := u.VisitDebts().GetByID(ctx, debtID)
		if err != nil {
			return err
		}
		if d == nil {
			return domain.ErrVisitDebtNotFound
		}
		return u.VisitDebts().Delete(ctx, debtID)
	})
}

func (s *Service) AttachVisitMedia(ctx context.Context, visitID, mediaID uuid.UUID) (*VisitMediaOutputDTO, error) {
	var res *domain.VisitMedia
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		v, err := u.Visits().GetByID(ctx, visitID)
		if err != nil {
			return err
		}
		if v == nil {
			return domain.ErrVisitNotFound
		}
		existsMedia, err := u.MediaObjects().Exists(ctx, mediaID)
		if err != nil {
			return err
		}
		if !existsMedia {
			return domain.ErrMediaNotFound
		}
		attached, err := u.VisitMedia().Exists(ctx, visitID, mediaID)
		if err != nil {
			return err
		}
		if attached {
			return domain.ErrVisitMediaAlreadyAttached
		}
		vm := domain.NewVisitMedia(visitID, mediaID)
		if err := u.VisitMedia().Add(ctx, vm); err != nil {
			return err
		}
		res = vm
		return nil
	})
	return toOutputVisitMediaDTO(res), err
}

func (s *Service) DetachVisitMedia(ctx context.Context, visitID, mediaID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		vm, err := u.VisitMedia().Get(ctx, visitID, mediaID)
		if err != nil {
			return err
		}
		if vm == nil {
			return domain.ErrVisitMediaNotFound
		}
		return u.VisitMedia().Delete(ctx, vm.ID)
	})
}

func (s *Service) ListVisitMedia(ctx context.Context, visitID uuid.UUID) ([]*VisitMediaOutputDTO, error) {
	var res []*VisitMediaOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.VisitMedia().ListByVisit(ctx, visitID)
		if err != nil {
			return err
		}
		res = make([]*VisitMediaOutputDTO, 0, len(list))
		for _, m := range list {
			res = append(res, toOutputVisitMediaDTO(m))
		}
		return nil
	})
	return res, err
}

func (s *Service) ListVisitDebtsByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*VisitDebtOutputDTO, error) {
	var res []*VisitDebtOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.VisitDebts().ListByRetailPoint(ctx, retailPointID)
		if err != nil {
			return err
		}
		res = make([]*VisitDebtOutputDTO, 0, len(list))
		for _, d := range list {
			res = append(res, toOutputVisitDebtDTO(d))
		}
		return nil
	})
	return res, err
}

func (s *Service) GenerateVisitPlanForEmployee(ctx context.Context, employeeID uuid.UUID, planDate time.Time) (*VisitPlanOutputDTO, error) {
	var res *domain.VisitPlan
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		dateOnly := planDate.UTC().Truncate(24 * time.Hour)
		existing, err := u.VisitPlans().GetByEmployeeAndDate(ctx, employeeID, dateOnly)
		if err != nil {
			return err
		}
		var plan *domain.VisitPlan
		if existing != nil {
			if err := u.VisitPlanItems().DeleteByPlan(ctx, existing.ID); err != nil {
				return err
			}
			plan = existing
			plan.Items = nil
		} else {
			plan = domain.NewVisitPlan(employeeID, dateOnly)
			if err := u.VisitPlans().Add(ctx, plan); err != nil {
				return err
			}
		}

		// Go Weekday: Sunday=0..Saturday=6; Python Weekday: Monday=0..Sunday=6
		pyWeekday := domain.Weekday((int(dateOnly.Weekday()) + 6) % 7)
		points, err := u.RetailPoints().ListByEmployeeAndWeekday(ctx, employeeID, pyWeekday, true)
		if err != nil {
			return err
		}
		sort.Slice(points, func(i, j int) bool {
			return points[i].Address < points[j].Address
		})
		items := make([]*domain.VisitPlanItem, 0, len(points))
		for idx, pt := range points {
			it, err := domain.NewVisitPlanItem(plan.ID, pt.ID, idx+1)
			if err != nil {
				return err
			}
			items = append(items, it)
		}
		if len(items) > 0 {
			if err := u.VisitPlanItems().AddMany(ctx, items); err != nil {
				return err
			}
		}
		plan.Items = items
		res = plan
		return nil
	})
	return toOutputVisitPlanDTO(res), err
}

// --- Visit Plans & Schedule Rules ---

func (s *Service) GetVisitPlanByID(ctx context.Context, id uuid.UUID) (*VisitPlanOutputDTO, error) {
	var res *domain.VisitPlan
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		p, err := u.VisitPlans().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if p == nil {
			return domain.ErrVisitPlanNotFound
		}
		res = p
		return nil
	})
	return toOutputVisitPlanDTO(res), err
}

func (s *Service) GetVisitPlanByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time) (*VisitPlanOutputDTO, error) {
	var res *domain.VisitPlan
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		p, err := u.VisitPlans().GetByEmployeeAndDate(ctx, employeeID, planDate)
		if err != nil {
			return err
		}
		if p == nil {
			return domain.ErrVisitPlanNotFound
		}
		res = p
		return nil
	})
	return toOutputVisitPlanDTO(res), err
}

func (s *Service) ListVisitPlansByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*VisitPlanOutputDTO, error) {
	var res []*domain.VisitPlan
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.VisitPlans().ListByEmployee(ctx, employeeID)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputVisitPlanDTOs(res), nil
}

// --- Route Generation (calls Python gRPC clustering worker) ---

func (s *Service) GenerateRoutes(ctx context.Context, start domain.RouteGenerationStart) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		roleAgent := domain.EmployeeRoleAgent
		isActive := true
		agents, err := u.Employees().ListAll(ctx, &roleAgent, &isActive)
		if err != nil {
			return err
		}
		if len(agents) == 0 {
			return domain.ErrNoActiveAgentsFound
		}

		retailPoints, err := u.RetailPoints().ListAll(ctx, true)
		if err != nil {
			return err
		}
		if len(retailPoints) == 0 {
			return domain.ErrNoActiveRetailPoints
		}

		clusters, err := s.clustering.BuildClusters(ctx, retailPoints, len(agents))
		if err != nil {
			return err
		}
		if len(clusters) == 0 {
			return domain.ErrTerritoryClustersNotBuilt
		}

		rpIDs := make([]uuid.UUID, 0, len(retailPoints))
		for _, rp := range retailPoints {
			rpIDs = append(rpIDs, rp.ID)
		}
		if err := u.RetailPointAssignments().ClearEmployeeAssignments(ctx, rpIDs); err != nil {
			return err
		}

		sort.Slice(clusters, func(i, j int) bool {
			if !clusters[i].CenterLatitude.Equal(clusters[j].CenterLatitude) {
				return clusters[i].CenterLatitude.LessThan(clusters[j].CenterLatitude)
			}
			return clusters[i].CenterLongitude.LessThan(clusters[j].CenterLongitude)
		})
		sort.Slice(agents, func(i, j int) bool {
			return agents[i].ID.String() < agents[j].ID.String()
		})

		limit := len(clusters)
		if len(agents) < limit {
			limit = len(agents)
		}
		assignedAgents := make([]*domain.Employee, 0, limit)
		for i := 0; i < limit; i++ {
			agent := agents[i]
			assignedAgents = append(assignedAgents, agent)
			for _, rp := range clusters[i].RetailPoints {
				if _, err := s.retailService.AssignEmployeeInTx(ctx, u, rp.ID, agent.ID); err != nil {
					return err
				}
			}
		}

		startDate := resolveStartDate(start, time.Now().UTC())
		for dayOffset := 0; dayOffset < 7; dayOffset++ {
			planDate := startDate.AddDate(0, 0, dayOffset)
			wd := domain.Weekday((int(planDate.Weekday()) + 6) % 7)
			for _, agent := range assignedAgents {
				existingPlan, err := u.VisitPlans().GetByEmployeeAndDate(ctx, agent.ID, planDate)
				if err != nil {
					return err
				}
				if existingPlan != nil {
					continue
				}
				pointsForDay, err := u.RetailPoints().ListByEmployeeAndWeekday(ctx, agent.ID, wd, true)
				if err != nil {
					return err
				}
				if len(pointsForDay) == 0 {
					continue
				}
				plan := domain.NewVisitPlan(agent.ID, planDate)
				if err := u.VisitPlans().Add(ctx, plan); err != nil {
					return err
				}
				items := make([]*domain.VisitPlanItem, 0, len(pointsForDay))
				for idx, rp := range pointsForDay {
					item, err := domain.NewVisitPlanItem(plan.ID, rp.ID, idx+1)
					if err != nil {
						return err
					}
					items = append(items, item)
				}
				if err := u.VisitPlanItems().AddMany(ctx, items); err != nil {
					return err
				}
			}
		}

		return s.replanUnloadedOrders(ctx, u)
	})
}

func (s *Service) ClearRoutes(ctx context.Context, fromDate *time.Time) error {
	if fromDate == nil {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		fromDate = &today
	}
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rps, err := u.RetailPoints().ListAll(ctx, true)
		if err != nil {
			return err
		}
		if len(rps) > 0 {
			rpIDs := make([]uuid.UUID, 0, len(rps))
			for _, rp := range rps {
				rpIDs = append(rpIDs, rp.ID)
			}
			if err := u.RetailPointAssignments().ClearEmployeeAssignments(ctx, rpIDs); err != nil {
				return err
			}
		}
		if err := u.VisitPlans().DeleteAll(ctx, fromDate); err != nil {
			return err
		}
		unloadedStatuses := []domain.OrderStatus{
			domain.OrderStatusPending,
			domain.OrderStatusConfirmed,
			domain.OrderStatusAssemblyStarted,
			domain.OrderStatusAssembled,
		}
		orders, err := u.Orders().List(ctx, unloadedStatuses, 1000, 0)
		if err != nil {
			return err
		}
		for _, o := range orders {
			if o.PlannedVisitID != nil {
				o.PlannedVisitID = nil
				if err := u.Orders().Update(ctx, o); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Service) replanUnloadedOrders(ctx context.Context, u uow.UnitOfWork) error {
	unloadedStatuses := []domain.OrderStatus{
		domain.OrderStatusPending,
		domain.OrderStatusConfirmed,
		domain.OrderStatusAssemblyStarted,
		domain.OrderStatusAssembled,
	}
	orders, err := u.Orders().List(ctx, unloadedStatuses, 1000, 0)
	if err != nil {
		return err
	}
	fromDate := time.Now().UTC().AddDate(0, 0, s.minDeliveryDaysOffs)
	for _, o := range orders {
		assignment, err := u.RetailPointAssignments().GetByRetailPointID(ctx, o.RetailPointID)
		if err != nil || assignment == nil || assignment.EmployeeID == nil {
			continue
		}
		plan, err := u.VisitPlans().FindNextPlanForRetailPoint(ctx, *assignment.EmployeeID, o.RetailPointID, fromDate)
		if err != nil || plan == nil {
			continue
		}
		if err := o.PlanDelivery(plan.ID); err != nil {
			continue
		}
		if err := u.Orders().Update(ctx, o); err != nil {
			return fmt.Errorf("update replanned order: %w", err)
		}
	}
	return nil
}

func resolveStartDate(start domain.RouteGenerationStart, now time.Time) time.Time {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch start {
	case domain.RouteStartToday:
		return today
	case domain.RouteStartTomorrow:
		return today.AddDate(0, 0, 1)
	default: // next_week -> next Monday
		wd := (int(today.Weekday()) + 6) % 7 // Monday=0..Sunday=6
		daysUntilMonday := (7 - wd) % 7
		if daysUntilMonday == 0 {
			daysUntilMonday = 7
		}
		return today.AddDate(0, 0, daysUntilMonday)
	}
}
