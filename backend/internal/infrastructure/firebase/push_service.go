package firebase

import (
	"context"
	"fmt"
	"log/slog"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"google.golang.org/api/option"
)

type PushService struct {
	client     *messaging.Client
	uowManager uow.Manager
	logger     *slog.Logger
}

func NewPushService(ctx context.Context, credentialsPath string, uowManager uow.Manager, logger *slog.Logger) (*PushService, error) {
	if credentialsPath == "" {
		logger.Info("firebase credentials not configured, push notifications running in mock mode")
		return &PushService{uowManager: uowManager, logger: logger}, nil
	}

	app, err := firebase.NewApp(ctx, nil, option.WithCredentialsFile(credentialsPath))
	if err != nil {
		return nil, fmt.Errorf("init firebase app: %w", err)
	}
	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("init firebase messaging: %w", err)
	}
	return &PushService{
		client:     client,
		uowManager: uowManager,
		logger:     logger,
	}, nil
}

func (s *PushService) SendToEmployee(ctx context.Context, employeeID uuid.UUID, title, body string, data map[string]string) (int, error) {
	var tokens []string
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		devices, err := u.EmployeeDevices().ListByEmployee(ctx, employeeID)
		if err != nil {
			return err
		}
		for _, d := range devices {
			if d.FCMToken != "" {
				tokens = append(tokens, d.FCMToken)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(tokens) == 0 {
		return 0, nil
	}

	if s.client == nil {
		s.logger.Info("push notification mock dispatch",
			slog.String("employee_id", employeeID.String()),
			slog.Int("device_count", len(tokens)),
			slog.String("title", title),
		)
		return len(tokens), nil
	}

	msg := &messaging.MulticastMessage{
		Notification: &messaging.Notification{
			Title: title,
			Body:  body,
		},
		Data:   data,
		Tokens: tokens,
	}

	resp, err := s.client.SendEachForMulticast(ctx, msg)
	if err != nil {
		s.logger.Error("failed to send multicast push", slog.String("employee_id", employeeID.String()), slog.Any("error", err))
		return 0, nil
	}

	if resp.FailureCount > 0 {
		var invalid []string
		for i, r := range resp.Responses {
			if !r.Success && r.Error != nil && (messaging.IsUnregistered(r.Error) || messaging.IsInvalidArgument(r.Error)) {
				invalid = append(invalid, tokens[i])
			}
		}
		if len(invalid) > 0 {
			_ = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
				return u.EmployeeDevices().DeleteByTokens(ctx, invalid)
			})
		}
	}

	return resp.SuccessCount, nil
}
