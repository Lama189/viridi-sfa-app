package visits

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

const replanBatchSize = 500

func rebuildPlan(ctx context.Context, u uow.UnitOfWork, employeeID uuid.UUID, planDate time.Time) (*domain.VisitPlan, error) {
	plan, err := u.VisitPlans().GetByEmployeeAndDate(ctx, employeeID, planDate)
	if err != nil {
		return nil, err
	}
	if plan != nil {
		if err := u.VisitPlanItems().DeleteByPlan(ctx, plan.ID); err != nil {
			return nil, err
		}
	} else {
		plan = domain.NewVisitPlan(employeeID, planDate)
		if err := u.VisitPlans().Add(ctx, plan); err != nil {
			return nil, err
		}
	}

	points, err := u.RetailPoints().ListByEmployeeAndWeekday(ctx, employeeID, plan.Weekday(), true)
	if err != nil {
		return nil, err
	}
	items := make([]*domain.VisitPlanItem, 0, len(points))
	for idx, point := range orderPointsForVisit(points) {
		item, err := domain.NewVisitPlanItem(plan.ID, point.ID, idx+1)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if len(items) > 0 {
		if err := u.VisitPlanItems().AddMany(ctx, items); err != nil {
			return nil, err
		}
	}
	plan.Items = items
	return plan, nil
}

type locatedPoint struct {
	point    *domain.RetailPoint
	lat, lon float64
}

func orderPointsForVisit(points []*domain.RetailPoint) []*domain.RetailPoint {
	located := make([]locatedPoint, 0, len(points))
	var unlocated []*domain.RetailPoint
	for _, p := range points {
		if p.Latitude == nil || p.Longitude == nil {
			unlocated = append(unlocated, p)
			continue
		}
		located = append(located, locatedPoint{
			point: p,
			lat:   p.Latitude.InexactFloat64(),
			lon:   p.Longitude.InexactFloat64(),
		})
	}
	sort.SliceStable(located, func(i, j int) bool {
		if located[i].lat != located[j].lat {
			return located[i].lat > located[j].lat
		}
		return located[i].lon > located[j].lon
	})
	sort.SliceStable(unlocated, func(i, j int) bool {
		return unlocated[i].Address < unlocated[j].Address
	})

	route := make([]*domain.RetailPoint, 0, len(points))
	for i := range located {
		if i > 0 {
			nearest := i
			for j := i + 1; j < len(located); j++ {
				if squaredDistance(located[i-1], located[j]) < squaredDistance(located[i-1], located[nearest]) {
					nearest = j
				}
			}
			next := located[nearest]
			copy(located[i+1:nearest+1], located[i:nearest])
			located[i] = next
		}
		route = append(route, located[i].point)
	}
	return append(route, unlocated...)
}

func squaredDistance(a, b locatedPoint) float64 {
	dLat, dLon := a.lat-b.lat, a.lon-b.lon
	return dLat*dLat + dLon*dLon
}

func routeDates(start domain.RouteGenerationStart, now time.Time) []time.Time {
	first := resolveStartDate(start, now)
	days := 7
	if start == domain.RouteStartToday || start == domain.RouteStartTomorrow {
		today := resolveStartDate(domain.RouteStartToday, now)
		sunday := today.AddDate(0, 0, (7-int(today.Weekday()))%7)
		days = int(sunday.Sub(first).Hours()/24) + 1
	}
	dates := make([]time.Time, 0, days)
	for i := 0; i < days; i++ {
		dates = append(dates, first.AddDate(0, 0, i))
	}
	return dates
}

func (s *Service) replanUnloadedOrders(ctx context.Context, u uow.UnitOfWork) error {
	statuses := []domain.OrderStatus{
		domain.OrderStatusPending,
		domain.OrderStatusConfirmed,
		domain.OrderStatusAssemblyStarted,
		domain.OrderStatusAssembled,
	}
	fromDate := domain.BusinessDay(time.Now()).AddDate(0, 0, s.minDeliveryDaysOffs)
	for offset := 0; ; offset += replanBatchSize {
		orders, err := u.Orders().List(ctx, statuses, replanBatchSize, offset)
		if err != nil {
			return err
		}
		for _, o := range orders {
			if err := replanOrder(ctx, u, o, fromDate); err != nil {
				return fmt.Errorf("replan order %s: %w", o.ID, err)
			}
		}
		if len(orders) < replanBatchSize {
			return nil
		}
	}
}

func replanOrder(ctx context.Context, u uow.UnitOfWork, o *domain.Order, fromDate time.Time) error {
	assignment, err := u.RetailPointAssignments().GetByRetailPointID(ctx, o.RetailPointID)
	if err != nil {
		return err
	}
	var plan *domain.VisitPlan
	if assignment != nil && assignment.EmployeeID != nil {
		plan, err = u.VisitPlans().FindNextPlanForRetailPoint(ctx, *assignment.EmployeeID, o.RetailPointID, fromDate)
		if err != nil {
			return err
		}
	}
	switch {
	case plan == nil && o.PlannedVisitID == nil:
		return nil
	case plan == nil:
		o.PlannedVisitID = nil
	case o.PlannedVisitID != nil && *o.PlannedVisitID == plan.ID:
		return nil
	default:
		if err := o.PlanDelivery(plan.ID); err != nil {
			return err
		}
	}
	return u.Orders().Update(ctx, o)
}
