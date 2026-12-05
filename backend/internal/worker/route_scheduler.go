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

	var lastRunDate string
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("route scheduler stopping")
			return nil
		case now := <-ticker.C:
			dateKey := now.Format("2006-01-02")
			if now.Weekday() == targetWeekday && now.Hour() == s.cfg.Hour && now.Minute() == s.cfg.Minute && lastRunDate != dateKey {
				lastRunDate = dateKey
				s.logger.Info("running scheduled route generation")
				if err := s.visitsSvc.GenerateRoutes(ctx, domain.RouteStartNextWeek); err != nil {
					s.logger.Error("scheduled route generation failed", slog.Any("error", err))
				} else {
					s.logger.Info("scheduled route generation completed")
				}
			}
		}
	}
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
