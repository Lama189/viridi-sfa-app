package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/metrics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type Service struct {
	uowManager uow.Manager
	sec        *security.Utils
	botToken   string
	logger     *slog.Logger
}

func NewService(uowManager uow.Manager, sec *security.Utils, botToken string, logger *slog.Logger) *Service {
	return &Service{
		uowManager: uowManager,
		sec:        sec,
		botToken:   botToken,
		logger:     logger,
	}
}

// --- Employees ---

func (s *Service) CreateEmployee(ctx context.Context, dto CreateEmployeeDTO) (*EmployeeOutputDTO, error) {
	start := time.Now()
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Employees().ExistsByPhone(ctx, dto.Phone)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: employee with phone '%s' already exists", domain.ErrUserAlreadyExists, dto.Phone)
		}

		hash, err := s.sec.HashPassword(dto.Password)
		if err != nil {
			return err
		}
		emp := domain.NewEmployee(dto.Phone, hash, dto.FullName, dto.Role)
		emp.IsActive = false

		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		res = emp
		return nil
	})
	metrics.ObserveOperation("employee", "create", start, err)
	return toOutputEmployeeDTO(res), err
}

func (s *Service) GetEmployee(ctx context.Context, id uuid.UUID) (*EmployeeOutputDTO, error) {
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}
		res = emp
		return nil
	})
	return toOutputEmployeeDTO(res), err
}

func (s *Service) ListEmployees(ctx context.Context, role *domain.EmployeeRole, onlyActive *bool) ([]*EmployeeOutputDTO, error) {
	var res []*domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Employees().ListAll(ctx, role, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputEmployeeDTOs(res), nil
}

func (s *Service) UpdateEmployee(ctx context.Context, id uuid.UUID, dto UpdateEmployeeDTO) (*EmployeeOutputDTO, error) {
	start := time.Now()
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}

		if dto.Phone != nil {
			existing, err := u.Employees().GetByPhone(ctx, *dto.Phone)
			if err != nil {
				return err
			}
			if existing != nil && existing.ID != id {
				return fmt.Errorf("%w: phone '%s' is already in use", domain.ErrUserAlreadyExists, *dto.Phone)
			}
			emp.Phone = *dto.Phone
		}
		if dto.Password != nil {
			hash, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			emp.PasswordHash = hash
		}
		if dto.FullName != nil {
			emp.FullName = *dto.FullName
		}
		if dto.Role != nil {
			emp.Role = *dto.Role
		}
		if dto.IsActive != nil {
			emp.IsActive = *dto.IsActive
		}
		emp.UpdatedAt = time.Now().UTC()

		if err := u.Employees().Update(ctx, emp); err != nil {
			return err
		}
		res = emp
		return nil
	})
	metrics.ObserveOperation("employee", "update", start, err)
	return toOutputEmployeeDTO(res), err
}

func (s *Service) DeleteEmployee(ctx context.Context, id uuid.UUID) error {
	start := time.Now()
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}
		return u.Employees().Delete(ctx, id)
	})
	metrics.ObserveOperation("employee", "delete", start, err)
	return err
}

func (s *Service) LoginEmployee(ctx context.Context, phone, password string) (*EmployeeWithTokens, error) {
	var emp *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		e, err := u.Employees().GetByPhone(ctx, phone)
		if err != nil {
			return err
		}
		if e == nil {
			return domain.ErrUserNotFound
		}
		emp = e
		return nil
	})
	if err != nil {
		return nil, err
	}

	if !s.sec.VerifyPassword(password, emp.PasswordHash) {
		return nil, domain.ErrInvalidPassword
	}
	if !emp.IsActive {
		return nil, domain.ErrUserNotActive
	}

	tokens, err := s.issueEmployeeTokens(emp)
	if err != nil {
		return nil, err
	}
	return &EmployeeWithTokens{Employee: toOutputEmployeeDTO(emp), Tokens: tokens}, nil
}

func (s *Service) RefreshEmployeeToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.sec.VerifyToken(refreshToken, "refresh")
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	sub, _ := claims["sub"].(string)
	empID, err := uuid.Parse(sub)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	var emp *domain.Employee
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		e, err := u.Employees().GetByID(ctx, empID)
		if err != nil {
			return err
		}
		if e == nil {
			return domain.ErrEmployeeNotFound
		}
		emp = e
		return nil
	}); err != nil {
		return nil, err
	}
	if !emp.IsActive {
		return nil, domain.ErrUserNotActive
	}

	tokens, err := s.issueEmployeeTokens(emp)
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func (s *Service) issueEmployeeTokens(emp *domain.Employee) (TokenPair, error) {
	extra := map[string]any{
		"role":      string(emp.Role),
		"phone":     emp.Phone,
		"user_type": "employee",
	}
	access, err := s.sec.GenerateAccessToken(emp.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := s.sec.GenerateRefreshToken(emp.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "bearer",
	}, nil
}

// --- Employee Devices ---

func (s *Service) RegisterDevice(ctx context.Context, employeeID uuid.UUID, fcmToken, deviceType string) (*EmployeeDeviceOutputDTO, error) {
	var res *domain.EmployeeDevice
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		dev := domain.NewEmployeeDevice(employeeID, fcmToken, deviceType)
		if err := u.EmployeeDevices().AddOrUpdate(ctx, dev); err != nil {
			return err
		}
		res = dev
		return nil
	})
	return toOutputEmployeeDeviceDTO(res), err
}

func (s *Service) RemoveDevice(ctx context.Context, fcmToken string) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.EmployeeDevices().DeleteByToken(ctx, fcmToken)
	})
}

// --- Clients ---

func (s *Service) CreateClient(ctx context.Context, dto CreateClientDTO) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Clients().ExistsByPhone(ctx, dto.Phone)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: client with phone '%s' already exists", domain.ErrUserAlreadyExists, dto.Phone)
		}

		var passHash *string
		if dto.Password != nil && *dto.Password != "" {
			h, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			passHash = &h
		}

		c := domain.NewClient(dto.Phone, dto.FullName, passHash, dto.TelegramChatID)
		if err := u.Clients().Add(ctx, c); err != nil {
			return err
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) GetClient(ctx context.Context, id uuid.UUID) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) GetClientByTelegramChatID(ctx context.Context, chatID int64) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByTelegramChatID(ctx, chatID)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) ListClients(ctx context.Context, onlyActive bool) ([]*ClientOutputDTO, error) {
	var res []*domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Clients().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputClientDTOs(res), nil
}

func (s *Service) UpdateClient(ctx context.Context, id uuid.UUID, dto UpdateClientDTO) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		if dto.Phone != nil {
			c.Phone = *dto.Phone
		}
		if dto.FullName != nil {
			c.FullName = *dto.FullName
		}
		if dto.Password != nil && *dto.Password != "" {
			h, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			c.PasswordHash = &h
		}
		if dto.TelegramChatID != nil {
			c.TelegramChatID = dto.TelegramChatID
		}
		if dto.IsActive != nil {
			c.IsActive = *dto.IsActive
		}
		c.UpdatedAt = time.Now().UTC()
		if err := u.Clients().Update(ctx, c); err != nil {
			return err
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) DeleteClient(ctx context.Context, id uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		return u.Clients().Delete(ctx, id)
	})
}

func (s *Service) LoginClient(ctx context.Context, phone, password string) (*ClientWithTokens, error) {
	var c *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByPhone(ctx, phone)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	if c.PasswordHash == nil || !s.sec.VerifyPassword(password, *c.PasswordHash) {
		return nil, domain.ErrInvalidPassword
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(c)
	if err != nil {
		return nil, err
	}
	return &ClientWithTokens{Client: toOutputClientDTO(c), Tokens: tokens}, nil
}

func (s *Service) LoginClientByTelegramInitData(ctx context.Context, initData string) (*ClientWithTokens, error) {
	parsed, err := security.VerifyTelegramInitData(initData, s.botToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnauthorized, err)
	}
	if parsed.User == nil || parsed.User.ID == 0 {
		return nil, fmt.Errorf("%w: missing telegram user", domain.ErrUnauthorized)
	}

	var c *domain.Client
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByTelegramChatID(ctx, parsed.User.ID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(c)
	if err != nil {
		return nil, err
	}
	return &ClientWithTokens{Client: toOutputClientDTO(c), Tokens: tokens}, nil
}

func (s *Service) RefreshClientToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.sec.VerifyToken(refreshToken, "refresh")
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	sub, _ := claims["sub"].(string)
	clientID, err := uuid.Parse(sub)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	var c *domain.Client
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByID(ctx, clientID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(c)
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func (s *Service) issueClientTokens(c *domain.Client) (TokenPair, error) {
	extra := map[string]any{
		"phone":     c.Phone,
		"user_type": "client",
	}
	access, err := s.sec.GenerateAccessToken(c.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := s.sec.GenerateRefreshToken(c.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "bearer",
	}, nil
}
