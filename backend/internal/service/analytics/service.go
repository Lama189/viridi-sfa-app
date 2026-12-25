package analytics

import (
	"context"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	uowManager uow.Manager
	logger     *slog.Logger
}

func NewService(uowManager uow.Manager, logger *slog.Logger) *Service {
	return &Service{
		uowManager: uowManager,
		logger:     logger,
	}
}

// --- Notifications ---

func (s *Service) CreateNotification(
	ctx context.Context,
	employeeID uuid.UUID,
	title, body, notificationType string,
	payload map[string]any,
) (*NotificationOutputDTO, error) {
	var res *domain.Notification
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		n := domain.NewNotification(employeeID, title, body, notificationType, payload)
		if err := u.Notifications().Add(ctx, n); err != nil {
			return err
		}
		res = n
		return nil
	})
	return toOutputNotificationDTO(res), err
}

func (s *Service) ListNotifications(ctx context.Context, employeeID uuid.UUID, onlyUnread bool, limit, offset int) ([]*NotificationOutputDTO, error) {
	var res []*domain.Notification
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Notifications().ListByEmployee(ctx, employeeID, onlyUnread, limit, offset)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputNotificationDTOs(res), nil
}

func (s *Service) CountUnreadNotifications(ctx context.Context, employeeID uuid.UUID) (int, error) {
	var cnt int
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Notifications().CountUnreadByEmployee(ctx, employeeID)
		cnt = c
		return err
	})
	return cnt, err
}

func (s *Service) MarkNotificationAsRead(ctx context.Context, notificationID, employeeID uuid.UUID) (*NotificationOutputDTO, error) {
	var res *domain.Notification
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		n, err := u.Notifications().GetByID(ctx, notificationID)
		if err != nil {
			return err
		}
		if n == nil {
			return domain.ErrNotificationNotFound
		}
		if n.EmployeeID != employeeID {
			return domain.ErrForbidden
		}
		n.MarkAsRead()
		if err := u.Notifications().Update(ctx, n); err != nil {
			return err
		}
		res = n
		return nil
	})
	return toOutputNotificationDTO(res), err
}

func (s *Service) MarkAllNotificationsAsRead(ctx context.Context, employeeID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.Notifications().MarkAllAsRead(ctx, employeeID)
	})
}

func (s *Service) DeleteNotification(ctx context.Context, notificationID, employeeID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		n, err := u.Notifications().GetByID(ctx, notificationID)
		if err != nil {
			return err
		}
		if n == nil {
			return domain.ErrNotificationNotFound
		}
		if n.EmployeeID != employeeID {
			return domain.ErrForbidden
		}
		return u.Notifications().Delete(ctx, notificationID)
	})
}

// --- Dashboard & Reports ---

func (s *Service) GetEmployeeDashboard(ctx context.Context, employeeID uuid.UUID) (*EmployeeDashboardOutputDTO, error) {
	var res *domain.EmployeeDashboard
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		today := domain.BusinessDay(time.Now())
		plan, err := u.VisitPlans().GetByEmployeeAndDate(ctx, employeeID, today)
		if err != nil {
			return err
		}
		if plan == nil {
			return domain.ErrVisitPlanNotFound
		}

		totalPoints, err := u.VisitPlanItems().CountByPlanID(ctx, plan.ID)
		if err != nil {
			return err
		}
		completedPoints, err := u.Visits().CountCompletedByPlan(ctx, plan.ID, employeeID)
		if err != nil {
			return err
		}
		remainingPoints := totalPoints - completedPoints
		pct := decimal.Zero
		if totalPoints > 0 {
			pct = decimal.NewFromInt(int64(completedPoints)).Div(decimal.NewFromInt(int64(totalPoints))).Mul(decimal.NewFromInt(100))
		}

		ordersCount, ordersAmount, err := u.Orders().GetStatisticsByEmployeeAndDate(ctx, employeeID, today)
		if err != nil {
			return err
		}
		debtsCount, err := u.VisitDebts().CountByEmployeeAndDate(ctx, employeeID, today)
		if err != nil {
			return err
		}

		res = &domain.EmployeeDashboard{
			TotalPoints:          totalPoints,
			CompletedPoints:      completedPoints,
			RemainingPoints:      remainingPoints,
			CompletionPercentage: pct,
			OrdersCount:          ordersCount,
			OrdersAmount:         ordersAmount,
			DebtsCount:           debtsCount,
		}
		return nil
	})
	return toOutputEmployeeDashboardDTO(res), err
}

func (s *Service) GetAgentDailyReport(ctx context.Context, agentID *uuid.UUID, dateFrom, dateTo time.Time) (*DailyReportOutputDTO, error) {
	var res *domain.DailyReport
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		report, err := u.SalesReports().GetAgentDailyReport(ctx, agentID, dateFrom, dateTo)
		res = report
		return err
	})
	return toOutputDailyReportDTO(res), err
}
