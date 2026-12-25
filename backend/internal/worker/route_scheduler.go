package worker

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
)

const misfireGraceTime = time.Hour

type RouteScheduler struct {
	visitsSvc *visits.Service
	cfg       config.SchedulerConfig
	logger    *slog.Logger
}

func NewRouteScheduler(visitsSvc *visits.Service, cfg config.SchedulerConfig, logger *slog.Logger) *RouteScheduler {
	return &RouteScheduler{
		visitsSvc: visitsSvc,
		cfg:       cfg,
		logger:    logger,
	}
}

func (s *RouteScheduler) Run(ctx context.Context) error {
	targetWeekday := parseWeekday(s.cfg.DayOfWeek)
	s.logger.Info("route scheduler started",
		slog.String("day_of_week", targetWeekday.String()),
		slog.Int("hour", s.cfg.Hour),
		slog.Int("minute", s.cfg.Minute),
	)

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	var lastRun time.Time
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("route scheduler stopping")
			return nil
		case now := <-ticker.C:
			slot, due := s.dueSlot(now, targetWeekday)
			if !due || slot.Equal(lastRun) {
				continue
			}
			s.logger.Info("running scheduled route generation")
			if err := s.visitsSvc.GenerateRoutes(ctx, domain.RouteStartNextWeek); err != nil {
				s.logger.Error("scheduled route generation failed", slog.Any("error", err))
				continue
			}
			lastRun = slot
			s.logger.Info("scheduled route generation completed")
		}
	}
}

func (s *RouteScheduler) dueSlot(now time.Time, weekday time.Weekday) (time.Time, bool) {
	day := domain.BusinessDay(now)
	slot := day.Add(time.Duration(s.cfg.Hour)*time.Hour + time.Duration(s.cfg.Minute)*time.Minute)
	late := now.Sub(slot)
	return slot, day.Weekday() == weekday && late >= 0 && late < misfireGraceTime
}

func parseWeekday(s string) time.Weekday {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "mon", "monday":
		return time.Monday
	case "tue", "tuesday":
		return time.Tuesday
	case "wed", "wednesday":
		return time.Wednesday
	case "thu", "thursday":
		return time.Thursday
	case "fri", "friday":
		return time.Friday
	case "sat", "saturday":
		return time.Saturday
	default:
		return time.Sunday
	}
}
